# Shared CER supervisor — experimental Linux deployment

This capability is separate from the ordinary TaskDeck daemon and existing project-wide terminal/SSH infrastructure. It is **not** a full filesystem sandbox or a container for mutually untrusted project files. Do not enable it on a production host until the actual deployment and acceptance tests have been verified.

## Trust boundary

- TaskDeck must run as a dedicated non-root daemon UID, different from all workload UIDs/GIDs. The supervisor binary, configuration, socket directory and intent directory must be outside every workload workspace/home and controlled by root. The daemon is trusted to authenticate the browser principal, check current project membership/RBAC, persist Begin and obtain exact human approval; the model and browser never supply UID/GID or arbitrary executor addresses.
- The supervisor independently verifies its Unix peer UID and resolves an exact tuple of immutable RBAC project ID, native project UUID, principal owner ID and execution workspace. Its response exposes only approved target labels, IDs and revisions. Each principal is provisioned a distinct non-root Linux UID/GID and private home, with no supplementary groups. Use one coherent provisioning registry across projects on a host; do not reuse workload UIDs/GIDs in another supervisor, daemon or unrelated service.
- The supervisor requires inherited NoNewPrivileges, no ambient capabilities and normal setuid capability dropping. The child receives an explicit credential drop and minimal environment. Neither daemon API keys, daemon SSH agent, nor daemon saved SSH secrets are inherited. The sample systemd unit additionally uses a bounded service cgroup, restricted capabilities, private tmp/devices and explicit writable paths.
- Local means shell execution as that provisioned principal. OS permissions/ACLs govern all accessible files. A deliberately shared project tree is still shared. Keep private daemon data, other principals' homes, service executables, control tokens and configuration outside writable project trees, inaccessible by workload UIDs. Do not place sensitive data in world-readable files. Audit permissions and local service/network exposure. The unit is not a per-user network namespace, per-user cgroup or mandatory-access-control sandbox.

## Provision

1. Build the dedicated executable from reviewed source:

   ```sh
   cd vscode_tasks_menu_go
   go build -trimpath -o taskdeck-cer-executor ./cmd/taskdeck_cer_executor
   ```

   Install the reviewed binary root-owned at `/usr/local/libexec/taskdeck-cer-executor`, outside all project/workload writable paths. Never run the TaskDeck daemon itself as root.

2. Provision dedicated OS accounts and groups, not privileged users, with homes mode 0700 owned by their assigned UID/GID. Use root-controlled parent directories, for example `/srv/taskdeck-cer-homes`. Give each principal only the intended workspace access via filesystem ACLs. The execution workspace path must be canonical and have root-owned, non-group/world-writable parents; its actual inode and home inode are bound to the review. A detached worktree needs a separately provisioned binding and the run permission `command.execute.review_required`. Do not reuse a daemon user's home.

3. Create root-owned mode-0600 `/etc/taskdeck/cer-executor.json` with your **actual** immutable project/user identifiers (not display names). Example only:

   ```json
   {
     "client_uid": 21000,
     "client_gid": 21000,
     "socket": "/run/taskdeck-cer/supervisor.sock",
     "state_dir": "/var/lib/taskdeck-cer",
     "accounts": [
       {
         "binding": {
           "owner": "user:EXAMPLE-USER-ID",
           "shared_project_id": "EXAMPLE-RBAC-PROJECT-ID",
           "project_id": "EXAMPLE-NATIVE-PROJECT-UUID",
           "workspace": "/srv/taskdeck-workspaces/project-a"
         },
         "uid": 22001,
         "gid": 22001,
         "home": "/srv/taskdeck-cer-homes/user-a",
         "ssh": [
           {
             "id": "approved-ssh-profile-id",
             "name": "Staging fixture",
             "host": "staging.example.invalid",
             "port": 22,
             "username": "reviewed-user",
             "identity_file": "/etc/taskdeck/cer-keys/user-a/staging.key",
             "known_hosts_file": "/etc/taskdeck/cer-keys/user-a/known_hosts"
           }
         ]
       }
     ]
   }
   ```

   The SSH catalog is explicit, per principal. Map a saved profile ID to the administrator-provisioned credential/host; no fallback to the global TaskDeck SSH store. Identity files must be root-owned, group-owned by the principal GID, mode 0440, with root-owned protected ancestors. Provision a verified known_hosts file separately; strict verification, explicit key and no SSH agent/forwarding/local config. This initial shared adapter supports provisioned noninteractive private-key authentication only; password, passphrase and daemon-agent forwarding are not supported. Existing single-user SSH profiles are unchanged. Local shell users may access their own authorized key under OS permissions; do not reuse the key across principals.

4. Review `vscode_tasks_menu_go/deploy/taskdeck-cer-executor.service`. Adapt the explicit writable roots and resource limits to your host. Ensure the root-owned state directory is mode 0700 and persists across restarts; the root-owned socket directory must be traversable by the daemon but not writable by workloads. The socket has root ownership, daemon group and 0660. Do not remove a socket that belongs to a live supervisor. Start the reviewed unit only after provisioning and validating the config.

5. In the **non-root TaskDeck daemon** environment, explicitly set:
   ```ini
   TASKDECK_SHARED_COMMAND_REQUEST=1
   TASKDECK_SHARED_CER_SOCKET=/run/taskdeck-cer/supervisor.sock
   ```

   The Shared supervisor deployment opt-in stays off by default. In Agent Chat, select the conversation and enable **Automation → Command execution request: ON**. The setting is saved per conversation and defaults OFF; the retired TASKDECK_COMMAND_REQUEST variable has no effect. Every Execute and Send still requires explicit approval. The client refuses root daemon UID, unsafe path/ownership, incorrect peer UID and missing binding. There is no local fallback. Shared owner reviews require a current authenticated browser binding and settings.read/files.read. Execution additionally needs terminal.create and terminal.control_own; SSH also needs ssh.use. Existing COLLECT/PATCH automatic grants do not confer CER approval. Send requires separate live provider admission and explicit confirmation.

## Lifecycle and limitations

- The daemon CAS journal and supervisor one-shot intent must both precede launch. A supervisor intent is keyed by principal/project/conversation/run/call/block rather than script hash or attempt/snapshot, so provider retry cannot replay it, so edits cannot replay the same admitted block. The supervisor keeps up to 10,000 durable intent records and fails closed at quota. Do not clear these records to recover an uncertain execution. Retention/administrative reclamation requires separate verification of retired canonical executions.
- If the broker reply is missing, malformed, refused after dispatch, or transport fails, the daemon records Unknown and does not retry. Cancel propagates through the request context to the shell/client process group; detached/remote descendants may continue. The owner must reconcile Unknown explicitly. Systemd service shutdown kills the service cgroup; this is not proof of remote SSH termination.
- Revocation is checked immediately before dispatch, periodically during transport and before accepting the receipt. This is best-effort cancellation, not an instantaneous distributed revocation lock. Raw console and unsubmitted notes remain in private owner-scoped journals. Only explicit Send creates provider feedback.
- This unit and actual deployment require independent acceptance. Do not enable public Unified Run creation as part of CER. No change to native UCE/UCC/UCR or compaction policy.

## Acceptance checklist

Verify the actual supervisor as deployed: two different principals, correct uid/gid, no supplementary groups or effective capabilities, no access to daemon/other principal private files, cross-project and wrong-peer rejection, strict known_hosts SSH login, scope/profile change denial, cancellation/restart no-replay, independent owner-scoped browser review and explicit Send. Do not test against production credentials. The CI privileged fixture exercises real UID drop and peer isolation on an ephemeral Linux runner; it does not constitute host deployment, real SSH or browser acceptance.
