#!/usr/bin/env python3
"""Manage per-project TaskDeck containers on a local, rootful Linux Docker host."""
if True:  # Keep the CLI definitions together; no work runs on import.
 import argparse
 import base64
 import fcntl
 import hashlib
 import ipaddress
 import json
 import os
 from pathlib import Path
 import re
 import stat
 import subprocess
 import sys
 import secrets
 import shutil
 import sqlite3
 import tempfile
 import time
 from urllib.parse import urlsplit

 ROOT = Path('/data/projects')
 STATE = Path('/var/lib/taskdeck-projects')
 HERE = Path(__file__).resolve().parent
 REPO = 'https://github.com/hacrot3000/PatchAndCollectionToolForAI.git'
 IMAGE = 'taskdeck-projects:current'
 MANAGED = 'io.taskdeck.projects.managed'
 SPEC = 'io.taskdeck.projects.spec'
 UID = GID = 1000
 NAME = re.compile(r'[A-Za-z0-9][A-Za-z0-9._-]{0,62}\Z')
 REV = re.compile(r'[0-9a-f]{40}\Z')
 DNS = re.compile(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\Z')


 def run(*args, capture=False):
     return subprocess.run(args, check=True, text=True, stdout=subprocess.PIPE if capture else None).stdout


 def docker(*args, capture=False):
     return run('docker', '--host=unix:///var/run/docker.sock', *args, capture=capture)


 def trusted_dir(path, private=False):
     st = path.lstat()
     mask = 0o077 if private else 0o022
     if not stat.S_ISDIR(st.st_mode) or st.st_uid != 0 or st.st_mode & mask:
         raise ValueError(f'{path}: must be a real root-owned directory without unsafe write/access permissions')


 def atomic(path, content, mode=0o600, uid=0, gid=0):
     fd, tmp = tempfile.mkstemp(dir=path.parent, prefix='.fleet-')
     try:
         with os.fdopen(fd, 'wb') as out:
             out.write(content if isinstance(content, bytes) else content.encode())
             out.flush()
             os.fchown(out.fileno(), uid, gid)
             os.fchmod(out.fileno(), mode)
             os.fsync(out.fileno())
         os.replace(tmp, path)
     finally:
         Path(tmp).unlink(missing_ok=True)


 def projects():
     trusted_dir(ROOT.parent)
     trusted_dir(ROOT)
     for p in sorted(ROOT.iterdir()):
         if p.is_symlink() or not p.is_dir() or not NAME.fullmatch(p.name):
             continue
         yield p.name


 def advertised_host(value):
     try:
         return str(ipaddress.IPv4Address(value))
     except ValueError:
         if len(value) > 253 or not all(DNS.fullmatch(label) for label in value.split('.')):
             raise ValueError('host must be a DNS hostname or an IPv4 address (no scheme or port)')
         return value.lower()


 def https_origin(value):
     if any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in value) or '?' in value or '#' in value:
         raise ValueError('invalid HTTPS origin')
     u = urlsplit(value)
     if u.scheme != 'https' or not u.hostname or u.username is not None or u.path not in ('', '/'):
         raise ValueError('expected HTTPS origin without credentials, query or path')
     advertised_host(u.hostname)
     if u.port is not None and not 1 <= u.port <= 65535:
         raise ValueError('invalid HTTPS origin port')
     return value.rstrip('/')


 def registry():
     path = STATE / 'ports.json'
     data = json.loads(path.read_text()) if path.exists() else {}
     if not isinstance(data, dict) or any(not NAME.fullmatch(k) or type(v) is not int or not 1024 <= v <= 65535 for k, v in data.items()) or len(set(data.values())) != len(data):
         raise ValueError('invalid port registry; refusing to reassign ports')
     return data


 def reserve(names, first, last):
     if not 1024 <= first <= last <= 65535:
         raise ValueError('port range must be within 1024..65535')
     data = registry()
     free = iter(p for p in range(first, last + 1) if p not in data.values())
     for name in names:
         if name not in data:
             port = next(free, None)
             if port is None:
                 raise ValueError('no remaining ports; widen the pool without changing existing assignments')
             data[name] = port
     atomic(STATE / 'ports.json', json.dumps(data, indent=2, sort_keys=True) + '\n')
     return data


 def layout(name):
     base = STATE / ('project-' + name)
     base.mkdir(mode=0o700, exist_ok=True)
     trusted_dir(base, private=True)
     conf = base / 'config'
     conf.mkdir(mode=0o755, exist_ok=True)
     trusted_dir(conf)
     os.chmod(conf, 0o755)
     data = base / 'state'
     if not data.exists():
         data.mkdir(mode=0o700)
         os.chown(data, UID, GID)
     if not stat.S_ISDIR(data.lstat().st_mode) or data.stat().st_uid != UID or data.stat().st_mode & 0o077:
         raise ValueError(f'{data}: expected private state directory owned by UID {UID}')
     return base, conf, data


 def configure(name, port, args):
     host = advertised_host(args.host)
     if args.relay or args.portal_key:
         if not args.portal:
             raise ValueError('--relay/--portal-key require --portal')
     if args.portal and not args.portal_key:
         raise ValueError('--portal requires the trusted Portal Ed25519 public key')
     if args.portal_key and len(base64.b64decode(args.portal_key, validate=True)) != 32:
         raise ValueError('Portal Ed25519 public key must encode exactly 32 bytes')
     portal = https_origin(args.portal) if args.portal else ''
     relay = https_origin(args.relay) if args.relay else ''
     if bool(args.cert) != bool(args.key):
         raise ValueError('--cert and --key must be supplied together')
     _, conf, _ = layout(name)
     tls = ''
     if args.cert:
         cert, key = Path(args.cert).read_bytes(), Path(args.key).read_bytes()
         cert_public = run('openssl', 'x509', '-in', args.cert, '-noout', '-pubkey', capture=True)
         key_public = run('openssl', 'pkey', '-in', args.key, '-passin', 'pass:', '-pubout', capture=True)
         if cert_public != key_public:
             raise ValueError('TLS certificate and key do not match')
         digest = hashlib.sha256(cert + b'\0' + key).hexdigest()[:24]
         certname, keyname = f'cert-{digest}.pem', f'key-{digest}.pem'
         atomic(conf / certname, cert, uid=UID, gid=GID)
         atomic(conf / keyname, key, uid=UID, gid=GID)
         tls = f'tls_cert = /etc/taskdeck/{certname}\ntls_key = /etc/taskdeck/{keyname}\n'
     elif not args.allow_self_signed:
         raise ValueError('supply --cert/--key, or explicitly use --allow-self-signed for a private deployment')
     text = (f'[server]\nprotocol = https\nbind = 0.0.0.0\nport = {port}\n'
             f'advertise_host = {host}\nopen_browser = false\n{tls}\n'
             f'[shared_server]\nenabled = true\nproject_id = {name}\n'
             'identity_db = /var/lib/taskdeck/identity/identity.db\n\n'
             f'[remote_access]\nenabled = {str(bool(portal)).lower()}\n'
             f'portal_url = {portal}\nrelay_url = {relay}\nportal_public_key = {args.portal_key or ""}\n')
     atomic(conf / 'server.ini', text, uid=UID, gid=GID)


 def image_id():
     return docker('image', 'inspect', '--format={{.Id}}', IMAGE, capture=True).strip()


 def build(revision):
     if revision == 'main':
         output = run('git', 'ls-remote', '--exit-code', REPO, 'refs/heads/main', capture=True)
         revision, ref = output.strip().split('\t')
         if ref != 'refs/heads/main':
             raise ValueError('failed to resolve upstream main')
     if not REV.fullmatch(revision):
         raise ValueError('--revision must be main or a full lowercase Git commit SHA')
     docker('build', '--pull', '--build-arg', f'TASKDECK_REV={revision}',
            '-f', str(HERE / 'Dockerfile.projects'), '-t', IMAGE, str(HERE))


 def bindings(name):
     project = ROOT / name
     if not NAME.fullmatch(name) or project.is_symlink() or not project.is_dir():
         raise ValueError(f'{project}: not a real project directory')
     _, conf, data = layout(name)
     if not (conf / 'server.ini').is_file():
         raise ValueError(f'{name}: run config first')
     return conf, [
         '--init', '--read-only', '--cap-drop=ALL', '--security-opt=no-new-privileges:true',
         '--pids-limit=256', '--memory=1g', '--cpus=2',
         '--log-driver=local', '--tmpfs=/tmp:rw,noexec,nosuid,nodev,mode=1777,size=128m',
         '--mount', f'type=bind,src={project},dst=/workspace,bind-recursive=disabled',
         '--mount', f'type=bind,src={conf},dst=/etc/taskdeck,readonly,bind-recursive=disabled',
         '--mount', f'type=bind,src={data},dst=/var/lib/taskdeck,bind-recursive=disabled',
     ]


 def container_name(name):
     return 'taskdeck-project-' + name


 def current_container(name):
     cn = container_name(name)
     names = docker('container', 'ls', '-a', '--filter', f'name=^/{cn.replace(".", "[.]")}$', '--format={{.Names}}', capture=True).splitlines()
     if cn not in names:
         return None
     obj, = json.loads(docker('container', 'inspect', cn, capture=True))
     if (obj['Config']['Labels'] or {}).get(MANAGED) != name:
         raise ValueError(f'{cn}: name occupied by a container not managed by this script')
     return obj


 def bootstrap(name, username, image):
     base, _, _ = layout(name)
     if (base / 'bootstrapped').exists():
         raise ValueError(f'{name}: already bootstrapped; use Users & Access or TaskDeck password reset')
     if not sys.stdin.isatty():
         raise ValueError('bootstrap requires a terminal; no password in command arguments')
     _, options = bindings(name)
     docker('run', '--rm', '-it', '--network=none', *options, image, '--shared-admin-bootstrap', username)
     atomic(base / 'bootstrapped', 'yes\n')


 def sync_one(name, port, image):
     base = STATE / ('project-' + name)
     if not (base / 'bootstrapped').is_file():
         print(f'{name}: planned port {port}; configure and bootstrap before publishing', flush=True)
         return
     conf, options = bindings(name)
     cmd = 'curl -fkSs --max-time 2 https://127.0.0.1:%d/api/health >/dev/null' % port
     options += ['--restart=unless-stopped', '--publish', f'0.0.0.0:{port}:{port}/tcp',
                 '--health-cmd', cmd, '--health-start-period=10s', '--health-interval=5s',
                 '--health-timeout=3s', '--health-retries=5']
     spec = hashlib.sha256((json.dumps([image, options]) + (conf / 'server.ini').read_text()).encode()).hexdigest()
     cn = container_name(name)
     old = current_container(name)
     if old and (old['Config']['Labels'] or {}).get(SPEC) == spec:
         if not old['State']['Running']:
             docker('container', 'start', cn)
     else:
         if old:
             if old['State']['Running']:
                 docker('container', 'stop', cn)
             docker('container', 'rm', cn)
         docker('run', '-d', '--name', cn, '--label', f'{MANAGED}={name}', '--label', f'{SPEC}={spec}', *options, image)
     for _ in range(20):
         st = current_container(name)['State']
         health = st.get('Health', {}).get('Status')
         if st['Running'] and health == 'healthy':
             print(f'{name}: HTTPS on 0.0.0.0:{port}', flush=True)
             return
         if health == 'unhealthy' or st['Status'] in ('exited', 'dead'):
             break
         time.sleep(2)
     raise ValueError(f'{cn}: not healthy; run logs {name}. Data/port preserved; no automatic SQLite rollback.')


 MIRROR_ROOT = Path('/var/cache/taskdeck-repos')
 MIRROR_TIMEOUT = 300
 MIRROR_MIN_FREE_BYTES = 512 * 1024 * 1024
 MIRROR_MAX_FREE_BYTES = 64 * 1024 * 1024 * 1024
 SCP_REMOTE = re.compile(r'^[A-Za-z0-9_.-]+@[A-Za-z0-9_.-]+:[A-Za-z0-9_./-]+$')

 WORKSPACE_ROOT = Path('/data/taskdeck-workspaces')
 OWNER_ID = re.compile(r'^(?:local|user:[0-9a-fA-F-]{36})$')
 REPO_ID = re.compile(r'^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$')

 def canonical_remote_url(value):
     """Accept only an allowlisted Git transport for a canonical remote.

     A local path, an arbitrary URL scheme, a Git transport helper and a
     credential-bearing URL are all refused, so the host mirror can never
     clone from a directory or run a user-supplied helper.
     """
     url = value.strip()
     if not url or len(url) > 512 or any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in url):
         raise ValueError('invalid canonical remote URL')
     if '::' in url:
         raise ValueError('Git transport helpers are not allowed for a canonical remote')
     if SCP_REMOTE.fullmatch(url):
         tail = url.split(':', 1)[1]
         if tail.startswith('/'):
             raise ValueError('canonical remote URL must not be an absolute local path')
         for part in tail.split('/'):
             if part in ('', '.', '..'):
                 raise ValueError('canonical remote URL path must not traverse')
         return url
     u = urlsplit(url)
     if not u.scheme:
         raise ValueError('canonical remote URL must not be a local file path')
     if u.fragment or u.query:
         raise ValueError('canonical remote URL must not carry query or fragment parts')
     if u.scheme == 'https':
         if u.username is not None or u.password is not None:
             raise ValueError('canonical remote URL must not embed credentials')
     elif u.scheme == 'ssh':
         if u.username is None or u.password is not None:
             raise ValueError('canonical SSH remote URL must not embed credentials')
     else:
         raise ValueError('canonical remote transport is not allowlisted')
     if not u.hostname:
         raise ValueError('canonical remote URL requires a host')
     lowered = u.path.lower()
     if '%2f' in lowered or '%5c' in lowered:
         raise ValueError('canonical remote URL path is malformed')
     path = u.path.lstrip('/')
     if not path or path.startswith('/'):
         raise ValueError('canonical remote URL path is malformed')
     for segment in path.split('/'):
         if segment in ('', '.', '..'):
             raise ValueError('canonical remote URL path must not traverse')
     return url


 def project_identity_db(project):
     """Return the read-only identity database path of one hosted project."""
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     path = STATE / ('project-' + project) / 'state' / 'identity' / 'identity.db'
     if not path.is_file():
         raise ValueError(f'{project}: identity database is missing; bootstrap the project first')
     return path
 
 
 def registered_canonical_remote_url(project, remote_id):
     """Resolve one administrator-registered canonical remote URL from the identity store."""
     remote_id = remote_id.strip()
     if not remote_id or len(remote_id) > 128 or any(c in remote_id for c in '\r\n\x00'):
         raise ValueError('Git remote name is invalid')
     db_path = project_identity_db(project)
     try:
         conn = sqlite3.connect(f'file:{db_path}?mode=ro', uri=True)
     except sqlite3.Error as exc:
         raise ValueError('canonical remote registry unavailable') from exc
     try:
         row = conn.execute(
             'SELECT remote_url FROM project_canonical_remotes WHERE project_id = ? AND remote_id = ?',
             (project, remote_id),
         ).fetchone()
     except sqlite3.Error as exc:
         raise ValueError('canonical remote registry unavailable') from exc
     finally:
         conn.close()
     if row is None:
         raise ValueError(f'Git remote {remote_id!r} is not a registered canonical remote of this project')
     return canonical_remote_url(row[0])
 
 
 def mirror_sync_registered(project, remote_id):
     """Create or fetch a host mirror using the identity-registered canonical remote."""
     mirror_sync(project, registered_canonical_remote_url(project, remote_id))
 
 def mirror_root(project):
     """Return the host mirror directory of one project.

     The path is built from the validated project name, never from a raw
     caller-supplied path, and the directory must be a real root-owned
     directory without unsafe write permissions.
     """
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     root = MIRROR_ROOT / project
     root.mkdir(mode=0o700, parents=True, exist_ok=True)
     trusted_dir(root, private=True)
     return root


 def mirror_disk_headroom(path):
     """Refuse to fetch when the mirror filesystem has no free space left.

     The check runs before the fetch so a full disk never leaves a half
     written mirror behind.
     """
     free = os.statvfs(path).f_bavail * os.statvfs(path).f_frsize
     if free < MIRROR_MIN_FREE_BYTES:
         raise ValueError(f'{path}: insufficient free space for a mirror fetch ({free} bytes)')
     return free

 def mirror_run(*args):
     """Run one bounded Git command for a mirror operation.

     Every mirror Git command is bounded by a timeout, so a stalled network
     or a stuck server cannot hold the mirror lock forever.
     """
     try:
         return subprocess.run(args, check=True, text=True,
                               stdout=subprocess.PIPE,
                               timeout=MIRROR_TIMEOUT).stdout
     except subprocess.TimeoutExpired:
         raise ValueError(f'mirror Git command timed out after {MIRROR_TIMEOUT}s')



 def mirror_lock(path):
     """Take the exclusive host lock of one mirror.

     The lock is held for the whole fetch so two hosts cannot write the same
     mirror at once. A contended mirror fails closed instead of waiting.
     """
     lock_path = path / '.mirror.lock'
     handle = open(lock_path, 'a')
     try:
         fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
     except OSError:
         handle.close()
         raise ValueError(f'{path}: mirror is owned by another sync')
     return handle


 def mirror_remote_identity(mirror, remote):
     """Verify that the mirror still points at the canonical remote.

     A mirror whose origin was repointed must not be fetched into, so the
     configured origin is compared with the canonical remote before any
     network access happens.
     """
     current = run('git', '-C', str(mirror), 'remote', 'get-url', 'origin', capture=True).strip()
     if current != remote:
         raise ValueError(f'{mirror}: mirror origin does not match the canonical remote')
     return current


 def mirror_sync(project, remote):
     """Create or fetch the host mirror of one project.

     The mirror is a clone source only: it never receives user write
     authority, no remote ref of the user is reset or deleted, and a fetch
     never prunes. The fetch is bounded by a timeout, and the free space of
     the mirror filesystem is checked before it starts.
     """
     remote = canonical_remote_url(remote)
     root = mirror_root(project)
     mirror = root / 'mirror.git'
     lock = mirror_lock(root)
     try:
         if not mirror.exists():
             mirror_disk_headroom(root)
             # A bare mirror is created with an explicit canonical remote and
             # without any shared object directory, so owners never share
             # writable objects or refs.
             mirror_run('git', 'clone', '--bare', '--no-local', '--', remote, str(mirror))
             mirror_run('git', '-C', str(mirror), 'remote', 'set-url', 'origin', remote)
             mirror_verify_complete(mirror)
             print(f'{project}: mirror created from the canonical remote', flush=True)
             return
         mirror_remote_identity(mirror, remote)
         mirror_disk_headroom(root)
         # The fetch never prunes and never resets a ref, so a remote ref the
         # user depends on is never deleted by a host mirror sync.
         mirror_run('git', '-C', str(mirror), *owner_mirror_fetch_argv())
         mirror_verify_complete(mirror)
         print(f'{project}: mirror fetched', flush=True)
     finally:
         fcntl.flock(lock, fcntl.LOCK_UN)
         lock.close()


 def mirror_verify_complete(mirror):
     """Refuse a mirror that is shallow, partial or not a bare repository.

     A shallow or partial mirror cannot serve an independent clone, so the
     host refuses it instead of publishing a mirror that silently lacks
     history.
     """
     if (mirror / 'shallow').exists():
         raise ValueError(f'{mirror}: mirror is shallow and cannot serve a clone')
     if (mirror / 'objects' / 'info' / 'alternates').exists():
         raise ValueError(f'{mirror}: mirror borrows objects from another repository')
     bare = mirror_run('git', '-C', str(mirror), 'rev-parse', '--is-bare-repository').strip()
     if bare != 'true':
         raise ValueError(f'{mirror}: mirror is not a bare repository')
     # A partial clone leaves an incomplete pack; the connectivity check
     # proves every advertised ref still resolves to a present object.
     mirror_run('git', '-C', str(mirror), 'fsck', '--connectivity-only', '--no-progress')

 def owner_repository_git_dir(project, owner_id, repo_id):
     """Return the published bare Git directory for one owner repository."""
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     if not OWNER_ID.fullmatch(owner_id):
         raise ValueError('invalid owner id')
     if not REPO_ID.fullmatch(repo_id):
         raise ValueError('invalid repository id')
     return WORKSPACE_ROOT / project / 'repos' / owner_id / repo_id / 'repo.git'


 def owner_git_state_dir(project, owner_id, repo_id):
     """Per-owner Git metadata directory (config, refs, index, stash)."""
     return owner_repository_git_dir(project, owner_id, repo_id).parent / 'gitstate'


 def owner_worktree_dir(project, owner_id, repo_id):
     """Checkout root paired with owner_git_state_dir."""
     return owner_repository_git_dir(project, owner_id, repo_id).parent / 'tree'


 def scoped_broker_credential_helper(executable, scope):
     """Build credential.helper scoped to project/owner/repo; no admin globals."""
     import shlex
     if not executable or not scope or any(c.isspace() for c in scope):
         raise ValueError('invalid broker credential scope')
     return '!{} --broker-git-credential --scope={}'.format(
         shlex.quote(executable), shlex.quote(scope))


 def owner_git_exec_env(project, owner_id, repo_id, author_name, author_email, broker_executable):
     """Environment for Git commands with per-owner metadata and broker credentials."""
     if not author_name or not author_email:
         raise ValueError('owner author identity is required')
     if not broker_executable:
         raise ValueError('scoped broker credential executable is required')
     scope = '{}/{}/{}'.format(project, owner_id, repo_id)
     git_dir = owner_git_state_dir(project, owner_id, repo_id)
     work_tree = owner_worktree_dir(project, owner_id, repo_id)
     helper = scoped_broker_credential_helper(broker_executable, scope)
     base = {
         'GIT_CONFIG_NOSYSTEM': '1',
         'GIT_CONFIG_GLOBAL': '/dev/null',
         'GIT_DIR': str(git_dir),
         'GIT_WORK_TREE': str(work_tree),
         'TASKDECK_GIT_CREDENTIAL_SCOPE': scope,
     }
     count = len(base)
     pairs = [
         ('user.name', author_name),
         ('user.email', author_email),
         ('credential.helper', ''),
         ('credential.helper', helper),
     ]
     env = dict(os.environ)
     env.update(base)
     env['GIT_CONFIG_COUNT'] = str(count + len(pairs))
     for i, (key, value) in enumerate(pairs):
         env['GIT_CONFIG_KEY_{}'.format(count + i)] = key
         env['GIT_CONFIG_VALUE_{}'.format(count + i)] = value
     return env


 def parse_ahead_behind_counts(output):
     """Parse git rev-list --left-right --count tab-separated output."""
     text = (output or '').strip()
     if not text:
         raise ValueError('ahead/behind counts are required')
     parts = text.split()
     if len(parts) != 2:
         raise ValueError('unexpected ahead/behind payload')
     ahead, behind = (int(parts[0]), int(parts[1]))
     if ahead < 0 or behind < 0:
         raise ValueError('ahead/behind counts cannot be negative')
     return ahead, behind


 def build_owner_integration_preflight(branch, upstream, local_sha, remote_sha, ahead, behind):
     """Summarize upstream state before merge, rebase, or push."""
     if not branch or not upstream:
         raise ValueError('branch and upstream tracking are required')
     local_sha = (local_sha or '').strip()
     remote_sha = (remote_sha or '').strip()
     if len(local_sha) != 40 or len(remote_sha) != 40:
         raise ValueError('local and remote commit SHAs are required')
     return {
         'branch': branch, 'upstream': upstream,
         'local_sha': local_sha, 'remote_sha': remote_sha,
         'ahead': int(ahead), 'behind': int(behind),
     }


 def default_owner_push_policy(protected_branches=()):
     """Per-owner push policy: no force push unless explicitly enabled."""
     protected = {name.strip() for name in protected_branches if name and name.strip()}
     return {'allow_force_push': False, 'protected_branches': protected}


 def decide_owner_push(policy, branch, local_head, remote_head, force_requested, is_ancestor):
     """Deny non-fast-forward and default force pushes; protect configured branches."""
     branch = (branch or '').strip()
     if not branch:
         raise ValueError('branch is required')
     if force_requested:
         if not policy.get('allow_force_push'):
             raise ValueError('force push is not allowed by default')
         if branch in policy.get('protected_branches', ()):
             raise ValueError('force push to protected branch is denied')
         return
     if not local_head or not remote_head:
         raise ValueError('local and remote heads are required')
     if local_head == remote_head:
         return
     if not is_ancestor(local_head, remote_head):
         raise ValueError('non-fast-forward push denied')

 def owner_git_config_argv_neutralizers(dev_null='/dev/null'):
     """Git -c overrides that disable repo hooks, monitors, filters and external tools."""
     dev_null = (dev_null or '').strip() or '/dev/null'
     return [
         '-c', 'core.hooksPath=' + dev_null,
         '-c', 'core.fsmonitor=false',
         '-c', 'core.untrackedCache=false',
         '-c', 'diff.external=',
         '-c', 'core.pager=cat',
         '-c', 'sequence.editor=',
         '-c', 'filter.lfs.process=',
         '-c', 'filter.lfs.smudge=',
         '-c', 'filter.lfs.clean=',
     ]


 def _owner_git_capability_for_key(key):
     key = (key or '').strip().lower()
     if key == 'core.hookspath' or key.startswith('hooks.'):
         return 'hooks'
     if key == 'core.fsmonitor' or key.startswith('fsmonitor.'):
         return 'fsmonitor'
     if key.startswith('filter.'):
         return 'filter'
     if key.startswith('alias.'):
         return 'alias'
     if key in ('diff.external', 'diff.tool') or key.startswith('difftool.'):
         return 'diff_external'
     if key == 'core.pager' or key.startswith('pager.'):
         return 'pager'
     if key in ('core.editor', 'sequence.editor'):
         return 'editor'
     if key.startswith('submodule.') and 'url' in key:
         return 'submodule_url'
     if key.startswith('lfs.'):
         return 'lfs_endpoint'
     if key.endswith('.command') or key.endswith('.helper'):
         return 'executable_config'
     return ''


 def _owner_git_capability_active(value):
     value = (value or '').strip()
     if not value:
         return False
     return value.lower() != 'false'


 OWNER_GIT_SURFACE_DENY = 'deny'
 OWNER_GIT_SURFACE_EXECUTOR = 'executor'


 def audit_owner_git_config_entry(surface, key, value):
     """Classify one config entry for owner isolation policy."""
     cap = _owner_git_capability_for_key(key)
     audit = {
         'capability': cap,
         'config_key': (key or '').strip().lower(),
         'config_value': (value or '').strip(),
         'surface': surface,
         'denied': False,
         'reason': '',
     }
     if not cap or surface == OWNER_GIT_SURFACE_EXECUTOR:
         return audit
     if not _owner_git_capability_active(value):
         return audit
     if cap == 'pager' and (value or '').strip().lower() == 'cat':
         return audit
     audit['denied'] = True
     audit['reason'] = 'capability must run in executor or remain disabled'
     return audit


 def validate_owner_git_config_for_surface(surface, entries):
     """Refuse active risky capabilities outside an isolated executor."""
     for key, value in entries.items():
         audit = audit_owner_git_config_entry(surface, key, value)
         if audit['denied']:
             raise ValueError('{} ({}): {}'.format(
                 audit['capability'], audit['config_key'], audit['reason']))

 def decide_owner_extended_git_capability(surface, capability, enabled):
     """Refuse LFS/submodule/sparse/large-binary work outside an isolated executor."""
     if not enabled:
         return
     if surface == OWNER_GIT_SURFACE_EXECUTOR:
         return
     raise ValueError(
         '{} requires an isolated executor or must remain disabled'.format(capability))


 def owner_mirror_disk_headroom_bytes(free_bytes):
     """Refuse mirror operations when free bytes fall below the fleet minimum."""
     if int(free_bytes) < MIRROR_MIN_FREE_BYTES:
         raise ValueError(
             'insufficient free space for mirror operation ({} bytes)'.format(free_bytes))


 def owner_mirror_fetch_argv():
     """Fetch argv that disables auto-gc and never prunes remote refs."""
     return ['-c', 'gc.auto=0', 'fetch', '--no-prune', '--tags', 'origin']


 def owner_mirror_gc_argv():
     """Offline mirror GC argv (no remote prune)."""
     return ['-c', 'gc.auto=1', 'gc', '--quiet']


 def mirror_gc(mirror):
     """Run offline GC on a verified host mirror."""
     mirror = Path(mirror)
     mirror_verify_complete(mirror)
     mirror_run('git', '-C', str(mirror), *owner_mirror_gc_argv())


 OWNER_GIT_FIXTURE_PROFILES = frozenset((
     'lfs_pointer', 'submodule_commit', 'sparse_checkout', 'large_binary_blob',
 ))


 def validate_owner_git_fixture_profile(profile):
     profile = (profile or '').strip()
     if profile not in OWNER_GIT_FIXTURE_PROFILES:
         raise ValueError('unknown git fixture profile: {}'.format(profile))


 def independent_bare_clone_argv(remote, dest, mirror=None):
     """Build a git clone --bare argv; --reference/--dissociate only for a verified mirror."""
     remote = canonical_remote_url(remote)
     argv = ['git', 'clone', '--bare', '--no-local']
     if mirror is not None:
         mirror = Path(mirror)
         mirror_verify_complete(mirror)
         argv.extend(['--reference', str(mirror), '--dissociate'])
     argv.extend(['--', remote, str(dest)])
     if '--shared' in argv:
         raise ValueError('clone must not share writable objects across owners')
     return argv


 def verify_independent_bare_repository(git_dir, remote):
     """Refuse a published owner repository with the wrong origin or unsafe object graph."""
     mirror_remote_identity(Path(git_dir), canonical_remote_url(remote))
     mirror_verify_complete(Path(git_dir))


 def provision_owner_repository_registered(project, owner_id, repo_id, remote_id):
     """Provision one owner repository via staging, verification, and atomic publish."""
     remote = registered_canonical_remote_url(project, remote_id)
     published = owner_repository_git_dir(project, owner_id, repo_id)
     if published.exists():
         raise ValueError(f'{published}: owner repository already provisioned')
     parent = published.parent
     parent.mkdir(mode=0o700, parents=True, exist_ok=True)
     trusted_dir(WORKSPACE_ROOT / project, private=True)
     mirror_disk_headroom(parent)
     mirror_path = mirror_root(project) / 'mirror.git'
     reference = mirror_path if mirror_path.is_dir() and (mirror_path / 'HEAD').exists() else None
     staging = parent / ('.provision-' + secrets.token_hex(8))
     try:
         mirror_run(*independent_bare_clone_argv(remote, staging, reference))
         mirror_run('git', '-C', str(staging), 'remote', 'set-url', 'origin', remote)
         verify_independent_bare_repository(staging, remote)
         os.replace(staging, published)
         trusted_dir(published, private=True)
         print(f'{project}: independent repository published for {owner_id}/{repo_id}', flush=True)
     except Exception:
         shutil.rmtree(staging, ignore_errors=True)
         raise

 OWNER_REPOSITORY_LIFECYCLE_ACTIVE = 'active'
 OWNER_REPOSITORY_LIFECYCLE_QUARANTINED = 'quarantined'
 OWNER_REPOSITORY_LIFECYCLE_ORPHAN = 'orphan'
 OWNER_REPOSITORY_REPAIR_REFRESH = 'refresh'
 OWNER_REPOSITORY_REPAIR_QUARANTINE = 'quarantine'


 def parse_owner_repository_lifecycle(value):
     text = (value or '').strip().lower()
     allowed = (OWNER_REPOSITORY_LIFECYCLE_ACTIVE, OWNER_REPOSITORY_LIFECYCLE_QUARANTINED,
                OWNER_REPOSITORY_LIFECYCLE_ORPHAN)
     if text not in allowed:
         raise ValueError('unknown owner repository lifecycle: {}'.format(value))
     return text


 def refuse_owner_repository_auto_purge(operation):
     op = (operation or '').strip().lower()
     if op in ('local_commits', 'stash', 'reflog', 'gc_prune_unreachable'):
         raise ValueError('auto purge of {} is not allowed'.format(op))


 def decide_owner_repository_repair(lifecycle, verify_ok):
     lifecycle = parse_owner_repository_lifecycle(lifecycle)
     if lifecycle == OWNER_REPOSITORY_LIFECYCLE_ORPHAN:
         return OWNER_REPOSITORY_REPAIR_QUARANTINE
     if lifecycle == OWNER_REPOSITORY_LIFECYCLE_QUARANTINED:
         raise ValueError('repository is quarantined; manual review required')
     if not verify_ok:
         return OWNER_REPOSITORY_REPAIR_QUARANTINE
     return OWNER_REPOSITORY_REPAIR_REFRESH


 def validate_owner_repository_backup_paths(source_dir, dest_dir):
     source_dir = (source_dir or '').strip()
     dest_dir = (dest_dir or '').strip()
     if not source_dir or not dest_dir:
         raise ValueError('backup source and destination are required')
     if os.path.abspath(source_dir) == os.path.abspath(dest_dir):
         raise ValueError('backup destination must differ from source')


 def owner_repository_root(project, owner_id, repo_id):
     return owner_repository_git_dir(project, owner_id, repo_id).parent


 def owner_repository_quarantine_dir(project):
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     root = WORKSPACE_ROOT / project / 'repos-quarantine'
     root.mkdir(mode=0o700, parents=True, exist_ok=True)
     trusted_dir(WORKSPACE_ROOT / project, private=True)
     return root


 def detect_owner_repository_lifecycle(repo_root):
     repo_root = Path(repo_root)
     if (repo_root / '.quarantined').exists():
         return OWNER_REPOSITORY_LIFECYCLE_QUARANTINED
     git_dir = repo_root / 'repo.git'
     if not git_dir.is_dir() or not (git_dir / 'HEAD').exists():
         return OWNER_REPOSITORY_LIFECYCLE_ORPHAN
     return OWNER_REPOSITORY_LIFECYCLE_ACTIVE


 def list_owner_repositories(project):
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     repos_root = WORKSPACE_ROOT / project / 'repos'
     if not repos_root.is_dir():
         return []
     rows = []
     for owner_dir in sorted(repos_root.iterdir()):
         if not owner_dir.is_dir() or not OWNER_ID.fullmatch(owner_dir.name):
             continue
         for repo_dir in sorted(owner_dir.iterdir()):
             if not repo_dir.is_dir() or not REPO_ID.fullmatch(repo_dir.name):
                 continue
             lifecycle = detect_owner_repository_lifecycle(repo_dir)
             rows.append({
                 'owner_id': owner_dir.name,
                 'repo_id': repo_dir.name,
                 'lifecycle': lifecycle,
                 'git_dir': str(repo_dir / 'repo.git'),
             })
     return rows


 def refresh_owner_repository_registered(project, owner_id, repo_id, remote_id):
     remote = registered_canonical_remote_url(project, remote_id)
     published = owner_repository_git_dir(project, owner_id, repo_id)
     if not published.is_dir():
         raise ValueError('{}: owner repository is not provisioned'.format(published))
     verify_independent_bare_repository(published, remote)
     mirror_disk_headroom(published.parent)
     mirror_run('git', '-C', str(published), 'remote', 'set-url', 'origin', remote)
     mirror_run('git', '-C', str(published), *owner_mirror_fetch_argv())
     verify_independent_bare_repository(published, remote)
     print('{}: repository refreshed for {}/{}'.format(project, owner_id, repo_id), flush=True)


 def quarantine_owner_repository(project, owner_id, repo_id, reason):
     reason = (reason or '').strip() or 'repair required'
     root = owner_repository_root(project, owner_id, repo_id)
     if not root.exists():
         raise ValueError('{}: owner repository path is missing'.format(root))
     dest_parent = owner_repository_quarantine_dir(project)
     token = secrets.token_hex(8)
     safe_owner = owner_id.replace(':', '_')
     dest = dest_parent / ('{}__{}__{}'.format(safe_owner, repo_id, token))
     shutil.move(str(root), str(dest))
     (dest / '.quarantined').write_text(reason + '\n', encoding='utf-8')
     print('{}: quarantined {}/{} at {}'.format(project, owner_id, repo_id, dest), flush=True)
     return dest


 def repair_owner_repository(project, owner_id, repo_id):
     root = owner_repository_root(project, owner_id, repo_id)
     lifecycle = detect_owner_repository_lifecycle(root)
     verify_ok = True
     if lifecycle == OWNER_REPOSITORY_LIFECYCLE_ORPHAN:
         verify_ok = False
     else:
         try:
             mirror_verify_complete(root / 'repo.git')
         except ValueError:
             verify_ok = False
     action = decide_owner_repository_repair(lifecycle, verify_ok)
     if action == OWNER_REPOSITORY_REPAIR_QUARANTINE:
         quarantine_owner_repository(project, owner_id, repo_id, 'integrity verification failed')
         return action
     print('{}: repository {}/{} verified'.format(project, owner_id, repo_id), flush=True)
     return action


 def backup_owner_repository(project, owner_id, repo_id, dest):
     dest = Path(dest)
     if dest.exists():
         raise ValueError('{}: backup destination already exists'.format(dest))
     root = owner_repository_root(project, owner_id, repo_id)
     validate_owner_repository_backup_paths(str(root), str(dest))
     if detect_owner_repository_lifecycle(root) == OWNER_REPOSITORY_LIFECYCLE_ORPHAN:
         raise ValueError('{}: cannot backup an orphan repository layout'.format(root))
     shutil.copytree(root, dest, symlinks=False)
     print('{}: backed up {}/{} to {}'.format(project, owner_id, repo_id, dest), flush=True)


 def restore_owner_repository(project, owner_id, repo_id, src, force=False):
     src = Path(src)
     if not src.is_dir():
         raise ValueError('{}: backup source is missing'.format(src))
     published = owner_repository_root(project, owner_id, repo_id)
     if published.exists() and not force:
         raise ValueError('{}: owner repository already exists; pass force to quarantine first'.format(published))
     validate_owner_repository_backup_paths(str(src), str(published))
     if published.exists():
         quarantine_owner_repository(project, owner_id, repo_id, 'replaced by restore')
         published = owner_repository_root(project, owner_id, repo_id)
     parent = published.parent
     parent.mkdir(mode=0o700, parents=True, exist_ok=True)
     shutil.copytree(src, published, symlinks=False)
     trusted_dir(published, private=True)
     print('{}: restored {}/{} from {}'.format(project, owner_id, repo_id, src), flush=True)


 def main():
     ap = argparse.ArgumentParser(description=__doc__)
     ap.add_argument('--first-port', type=int, default=42881)
     ap.add_argument('--last-port', type=int, default=43880)
     sub = ap.add_subparsers(dest='op', required=True)
     sub.add_parser('build').add_argument('--revision', default='main')
     u = sub.add_parser('update')
     u.add_argument('--revision', default='main')
     s = sub.add_parser('sync')
     s.add_argument('project', nargs='?')
     for command in (s, u):
         command.add_argument('--trusted-execution', action='store_true',
                              help='only for trusted executors; not an isolation mechanism')
     sub.add_parser('list')
     c = sub.add_parser('config')
     c.add_argument('project', nargs='?')
     c.add_argument('--all', action='store_true', help='apply the same host/TLS/Portal settings to every discovered project')
     c.add_argument('--host', required=True)
     c.add_argument('--cert')
     c.add_argument('--relay')
     c.add_argument('--portal-key')
     b = sub.add_parser('bootstrap')
     b.add_argument('project')
     b.add_argument('--user', default='admin')
     for op in ('stop', 'logs'):
         sub.add_parser(op).add_argument('project')
     m = sub.add_parser('mirror')
     m.add_argument('project')
     m.add_argument('--remote', required=True,
                      help='registered Git remote id from the project identity database (not a raw URL)')
     pr = sub.add_parser('provision-repo')
     pr.add_argument('project')
     pr.add_argument('--owner', required=True)
     pr.add_argument('--repo', default='default')
     pr.add_argument('--remote', required=True,
                      help='registered Git remote id from the project identity database (not a raw URL)')
     lor = sub.add_parser('list-repos')
     lor.add_argument('project')
     rfr = sub.add_parser('refresh-repo')
     rfr.add_argument('project')
     rfr.add_argument('--owner', required=True)
     rfr.add_argument('--repo', default='default')
     rfr.add_argument('--remote', required=True,
                      help='registered Git remote id from the project identity database (not a raw URL)')
     rpr = sub.add_parser('repair-repo')
     rpr.add_argument('project')
     rpr.add_argument('--owner', required=True)
     rpr.add_argument('--repo', default='default')
     bkr = sub.add_parser('backup-repo')
     bkr.add_argument('project')
     bkr.add_argument('--owner', required=True)
     bkr.add_argument('--repo', default='default')
     bkr.add_argument('--dest', required=True,
                      help='backup destination directory on the host')
     rsr = sub.add_parser('restore-repo')
     rsr.add_argument('project')
     rsr.add_argument('--owner', required=True)
     rsr.add_argument('--repo', default='default')
     rsr.add_argument('--src', required=True,
                      help='backup source directory on the host')
     rsr.add_argument('--force', action='store_true',
                      help='quarantine an existing repository before restore')
     args = ap.parse_args()
     if args.op in ('sync', 'update') and not args.trusted_execution:
         ap.error('deployment refused: this image has no isolated executor; do not expose it to users with untrusted terminal/task/Patch access')
     if args.op == 'config' and (bool(args.project) == args.all):
         ap.error('config requires exactly one of PROJECT or --all')
     if os.geteuid() != 0:
         raise ValueError('run as root on the Linux Docker server')
     os.umask(0o077)
     STATE.mkdir(mode=0o700, exist_ok=True)
     trusted_dir(STATE, private=True)
     with (STATE / 'lock').open('a') as lock:
         fcntl.flock(lock, fcntl.LOCK_EX)
         if args.op == 'build':
             build(args.revision)
             return
         name = getattr(args, 'project', None)
         if name is not None and not NAME.fullmatch(name):
             raise ValueError('invalid project name')
         if args.op in ('stop', 'logs'):
             if not current_container(name):
                 raise ValueError(f'{name}: no managed container')
             docker('container', *(['stop'] if args.op == 'stop' else ['logs', '--tail=100']), container_name(name))
         if args.op == 'mirror':
             mirror_sync_registered(name, args.remote)
             return
         if args.op == 'provision-repo':
             provision_owner_repository_registered(name, args.owner, args.repo, args.remote)
             return
         if args.op == 'list-repos':
             for row in list_owner_repositories(name):
                 print('{owner_id}\t{repo_id}\t{lifecycle}'.format(**row), flush=True)
             return
         if args.op == 'refresh-repo':
             refresh_owner_repository_registered(name, args.owner, args.repo, args.remote)
             return
         if args.op == 'repair-repo':
             repair_owner_repository(name, args.owner, args.repo)
             return
         if args.op == 'backup-repo':
             backup_owner_repository(name, args.owner, args.repo, args.dest)
             return
         if args.op == 'restore-repo':
             restore_owner_repository(name, args.owner, args.repo, args.src, force=args.force)
             return
         names = list(projects())
         if name is not None and name not in names:
             raise ValueError(f'{name}: missing or unsafe project directory')
         if args.op == 'list':
             ports = registry()
             for p in sorted(set(ports) | set(names)):
                 status = ('ready' if (STATE / ('project-' + p) / 'bootstrapped').exists() else 'needs bootstrap') if p in names else 'directory missing; port retained'
                 print(f'{p}\t{ports.get(p, "unassigned")}\t{status}')
             return
         selected = [name] if name else names
         ports = reserve(selected, args.first_port, args.last_port)
         if args.op == 'config':
             for p in selected:
                 configure(p, ports[p], args)
         elif args.op == 'bootstrap':
             bootstrap(name, args.user, image_id())
         else:
             if args.op == 'update':
                 build(args.revision)
             if selected:
                 image = image_id()
                 failed = False
                 for p in selected:
                     try:
                         sync_one(p, ports[p], image)
                     except (OSError, ValueError, subprocess.SubprocessError) as exc:
                         print(f'{p}: {exc}', file=sys.stderr)
                         failed = True
                 return int(failed)


 if __name__ == '__main__':
     try:
         sys.exit(main())
     except (OSError, ValueError, subprocess.SubprocessError) as exc:
         print(f'taskdeck-projects: {exc}', file=sys.stderr)
         sys.exit(1)
