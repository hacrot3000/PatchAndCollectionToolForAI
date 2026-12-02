# HANDOFF 24 — Conversation-scoped database permissions

Status: SOURCE_IMPLEMENTATION_COMPLETE — local Legacy and Run Manager database lanes activated; focused automated verification PASS. Installed browser/daemon smoke remains NOT_RUN (operator-only); broad final core CI pending at checkpoint.
Branch: main. Independent from HANDOFF 22/23. Read latest main and preserve other coders' changes.

## Accepted requirements

- Agent Chat only: exact saved DB profile + database + table + independent CREATE TABLE / INSERT / UPDATE / DELETE rights.
- Ask before granting, real owner checkbox approval, all unchecked by default, partial approval and denial supported. Creation of a named nonexisting table never grants DML.
- Rights live only in daemon RAM. Reload/browser reconnect/provider/model change retain them in the same conversation. Other conversations, owners, projects or workspaces never inherit. Restart/self-update clears all rights. Archived/deleted sessions revoke. Profile/credential/transport changes invalidate rights; reverting configuration must not resurrect grants.
- Owner can list/revoke individual or all rights. Persist bounded audit decisions/receipts, not authority. After restart a stale pending approval needs a new challenge; historical answer is not authorization.
- Manual PATCH/COLLECT schemas and behavior unchanged. Existing database SELECT and Workbench unchanged. Native write tools cannot accept raw SQL or widen database privileges.
- Existing general scripts may have DB side effects outside native SQL tools. This is not a script sandbox; do not claim it is. Use separate restricted DB credentials for hard isolation.

## Scope and implementation

First release local Agent Chat, MySQL and SQLite. Shared/remote mode, production-tagged profiles and SSH profiles remain disabled until their existing authority/transport approval can be enforced. Preserve profile read_only. Only base tables; reject views, temporary/system tables, triggers/cascades with unapproved indirect writes (fail closed if metadata cannot establish safety). For SQLite bind main catalog and canonical file identity; for MySQL use exact catalog/table case and adapter metadata. DML uses existing typed MutateRows with full primary/unique row identity, scalar values, bounded rows; no arbitrary WHERE or unbounded delete. CREATE compiler allows only named columns and safe types/PK, not raw SQL/expressions/foreign keys. No ALTER/DROP/TRUNCATE/GRANT/REVOKE, CREATE AS SELECT, inline SQL, replace/upsert or multi-statement execution. No changes to manual paths.

## Batch 1 — foundation

- [x] Added internal/agentdb permission request / execution contract, strict duplicate-key rejection, identifier/operation allowlists, scalar DML validation, safe CREATE TABLE compiler and existing adapter MutateRows payload.
- [x] In-memory Manager: owner/workspace/project/conversation scopes, exact profile/database/config fingerprint, one-time random pending challenge, partial selection, no grant replay, list/revoke/clear/profile invalidation, per-scope admission/revocation serialization.
- [x] Focused unit regression source: isolation, partial denial, restart, changed profile, stale approvals, injection/precision, CREATE vs DML.
- [x] Focused Go permission manager/contract regression PASS in run 46610557890 (including race detector).

## Remaining implementation (in order)

- [x] Batch 2a: daemon-owned manager, saved profile/adapter/secret/SQLite file fingerprint, direct non-production relational-only scope, profile mutation lock/invalidation hooks, conversation archive/delete revocation, owner-scoped GET/DELETE database-permissions endpoint (read/revoke only).
- [x] Batch 2b source: dedicated permission call record, exact current owner/call/arguments digest/revision/session checks, fresh process challenge, decision journal committed before RAM grant, denial even if profile unavailable, once-only native feedback. Tool remains gated OFF until executor and UI complete.
- [x] Batch 2c: real server lifecycle/restart-equivalent grant RAM clear tests PASS; actual daemon self-update/restart smoke test remains in Batch 6.
- [x] Batch 3 source: dedicated Agent Chat permission card, independent unchecked operations, explicit Review/Grant selected/Deny all; stale challenge clears selection; Automation Database Permissions dialog lists live backend grants and revokes selected/all.
- [x] Batch 3b: actual UI card code in minimal DOM + HTTP fixture and real server decision API regression PASS; real browser smoke test remains in Batch 6.
- [x] Batch 4a source: internal guarded adapter DML mode, blocked on browser Workbench API; MySQL exact InnoDB table, transaction-duration metadata lock, global metadata visibility proof, no trigger/FK participants, all-or-nothing row identity writes; SQLite BEGIN IMMEDIATE, ordinary base table, no trigger/FK participants, authorizer restricts writes to exact table/op, rollback failed batch. Preserve JSON numeric precision in adapter mutation decode. CREATE MySQL uses InnoDB.
- [x] Batch 4b source: private one-use adapter manager, current profile/credential revalidation, permission check held across write, bounded safe receipt, durable exact acknowledged tool checkpoint + receipt before provider egress, distinct database_write provider continuation kind, interrupted checkpoint closes UNKNOWN without replay. Unknown write stops the turn for explicit state reconciliation.
- [x] Batch 4c: isolated SQLite and disposable MariaDB 10.11 adapter execution PASS. Other MySQL/MariaDB versions not verified.
- [x] Batch 5a source: native permission/execute tool schemas, local legacy advertisement, system instructions, cache epoch and provider hot-switch propagation, HANDOFF 23 dispatcher integration. Native tool gate remains OFF pending targeted regression.
- [x] Batch 5b: Run Manager integration and lifecycle verification; targeted CI passed before enabling local-only Run Manager capability. Public Unified run creation remains independently suspended.
- [x] Batch 5c: local native tools activated after successful focused unit/adapter/server/UI fixture and profile lifecycle CI; activation commit focused CI PASS. Run Manager excluded.
- [x] Batch 6 (source and focused automated verification): focused end-to-end integration/regression: same conversation reuse, second conversation denial, reload, restart, replay of old approval, partial grants, user cancellation, revoke, profile edit/delete, cross-owner/workspace/project, read-only/production/shared restrictions, DML exact identity, CREATE isolation, injected identifiers/SQL, view/trigger/cascade rejection, ambiguous operation and provider feedback retry, manual schema unchanged. Real MySQL/SQLite verification if environment available.
- [ ] Batch 6 operator smoke: installed release daemon and real browser; no installed smoke claimed from CI. Run Manager new-run smoke depends on independent Unified creation policy.

## Continuation

Read this handoff and current main. Implement next unchecked batch directly, commit and push using expected parent/ref (no force/reverts). Update this file each batch with commit refs, evidence and explicit remaining blockers. Minimize CI to focused regressions, batch broader verification after integration; never claim production ready before full gates and dispatch work. No feature exposure until admission and execution are both complete.

Batch 1 commit: 182f3403805c009a8a7b8bfe7da58c08db64076b. Batch 2a changes do not advertise either native tool; no database write path is reachable yet. SQLite requires an absolute existing regular file; MySQL profile with pinned catalog cannot cross it. Profile config changes through the native profile API synchronize with future Agent SQL admission and invalidate old rights. Out-of-band DB admin schema/credential/transport changes require revalidation at execution; not a general OS/DB sandbox.

Batch 2a commit: 9c006faf8e1f002d54a82fd892c8b2bfb77207e8. Batch 2b uses dedicated decision route rather than reinterpreting generic questionnaire answers; history records decision, never live authority. Failed persistence cannot install a grant. The existing once-only feedback path delivers the decision; provider failure does not replay the grant. Run Manager intentionally disabled until its lifecycle is integrated.

Batch 2b commit: 978c34d8b063273ccb6d3088afb5912a2d4cfae5. Batch 4a is intentionally stricter than Workbench: MySQL DML requires direct global SELECT+TRIGGER metadata visibility (or ALL), not global write privilege, so hidden trigger/FK metadata cannot be mistaken for no indirect writes; SQL roles/partial revokes not inferred. Both adapters reject FK participants and triggers, even when they might be safe. No activation yet. SQLite transaction authorizer protects exact table writes; no arbitrary SQL. Runtime/DB tests pending.

Batch 4a commit: 409b62a763ccf8936962d7d488b286c06a60fe11. Batch 4b integrates the local native write lane with HANDOFF 23's existing Manifest/COLLECT continuation loop, without modifying UCC or PATCH formats. It does not advertise tools yet. Write errors after DB dispatch conservatively remain UNKNOWN; user must inspect database state before another mutation. Run Manager remains disabled until equivalent lifecycle and consent are implemented.

Batch 4b commit: 562f7d44aa00d26d8164837386a0b31bc00cee0f. Batch 3/5a adds local UI and tool schemas. The explicit Review button binds a fresh daemon challenge to the saved request and verified profile; reload obtains the same pending challenge while daemon remains alive, and after restart requires a new review. No generic questionnaire can grant permissions. AI is instructed to ask owner for saved profile ID when unknown; on-demand safe profile discovery remains a follow-up improvement. Do not activate until focused regression passes.

Batch 3/5a commit: 8c6e0beb9abdf062cd2b8b143f909fadac0fb08f. Batch 6a adds focused CI for process-local grants, journal-before-authority, tool record/schema, MySQL metadata proof, real isolated SQLite CRUD/atomic rollback/trigger/FK/shadow denial, server compile and JS syntax. Also fails closed on incomplete MySQL metadata and SQLite shadow tables; permits a fresh owner review to retire an obsolete pending challenge. Gate remains OFF. Prior broader Agent Chat CI run 46609253500 failed five protocol/UCE tests (not database permission tests); investigate separately, do not infer a pass. Live MySQL, browser/API end-to-end and Run Manager remain unverified/unimplemented.

Batch 6a commit: 9367537512b604e6f7ca2fb0d88ae621b5ada232. Focused run 46610557890: scope and approval tests PASS (observed before subsequent changes). SQLite hardening forces OR ABORT for guarded INSERT/UPDATE so existing ON CONFLICT REPLACE constraints cannot implicitly delete rows with only INSERT/UPDATE rights; adds real SQLite regression. Manual Workbench SQL unchanged. Final focused CI and end-to-end lifecycle remain pending; no activation or release-ready claim.

## Verification checkpoint

- 03b29644820ffd284d34888d689d8f1caa2548b6: SQLite conflict replacement hardening.
- Focused run [46610557890](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46610557890): SUCCESS. Permission manager race tests, permission record and tool advertisement, MySQL metadata unit tests, isolated real SQLite mutation tests, server compilation and JS syntax all passed. This is NOT live MySQL or end-to-end browser/API evidence; server filter currently has no dedicated integration fixture.
- Post-hardening run [46610794979](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46610794979): not fully verified at this checkpoint. 
- Next required: Batch 2c/3b/4c/5c, build real server/browser lifecycle regression with permission grant, partial deny, reload, restart and uncertain write. Verify MySQL transactional execution on disposable DB and check cross-profile, manual workbench and unsupported modes. Only then activate ToolsEnabled. Run Manager remains a separate Batch 5b. Do not enable this gate merely because core compiles.

## Batch 6b — server lifecycle integration

- Post-hardening run 46610794979 completed SUCCESS (all focused jobs).
- Native permission admission now takes the exact server availability decision rather than the global compile-time gate alone; unadvertised/unsupported modes cannot register a pending approval through that path. A private fixture-only field enables testing while production gate remains OFF.
- Added real server/provider-fixture + subprocess SQLite test: message → review → stale challenge/revision denial → partial approval → durable write receipt before continuation → CREATE isolation → revoke/restart. Also tests interrupted exact call receipt and manual Workbench internal-mode rejection. CI pending; no production activation.

## Batch 6c — uncertainty fence and MariaDB evidence

- Batch 6b commit 59965ea75ebd784b104f841b02712c13f5eb7c62, focused CI 46611783061: SUCCESS, including native server lifecycle fixture using actual subprocess SQLite adapter. Real owner API, provider stub, durable receipt, restart-equivalent RAM clear, partial approval, CREATE isolation, revocation and recovery tests passed.
- Unknown DB outcome or failure persisting its receipt now retires conversation grants before returning. Standalone and TaskPlan auto-continuation cannot start while the last owner turn contains an uncertain/unclosed DB write. An explicit new owner turn may reconcile, but writes require fresh grants. Lifecycle regression extended to prove this on duplicate CREATE.
- Disposable MariaDB 10.11 service CI added to test real guarded InnoDB INSERT/UPDATE/DELETE, bigint precision, batch rollback, trigger/FK denial. Does not use any saved profile or real user database. MySQL vendor/version coverage and real browser UI remain pending. Production gate stays OFF pending new evidence.

## Batch 6d — owner review binding and UI regression

- Batch 6c commit 55774ca251c05d95a2d59d1eaaf9a9572dc2e169. Dedicated CI 46612297004 pending at this edit.
- Grant challenge now binds exact canonical conversation revision in RAM as well as target/call/arguments. Review of a changed revision generates a fresh challenge; stale checkbox selections reset on new challenge or failed review. Profile name and exact ID remain visible.
- Added focused manager revision test and actual permission-card interaction test using existing minimal DOM/HTTP fixture: initially unchecked, explicit review, independent choices, retained same-challenge draft, cleared changed-challenge draft, partial grant and deny all. Included in dedicated CI. Not a real Firefox browser test.

Batch 6d checkpoint 909b1e468122114c44fec3267afac0cc16bfc55e. Run 46612297004: focused lifecycle including unknown-write fencing PASS; live MariaDB job FAILED before Go execution because the generated workflow shell command lost its closing regex quote. Fixed CI command; no real MariaDB result yet. Keep gate OFF.

## Verification checkpoint — Batch 6d

- 4fe3e255174cde6bba233acf8dd4bec985247977 fixed the quoted MariaDB CI invocation. Dedicated CI [46612899005](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46612899005): BOTH jobs SUCCESS. Scope/race, approval revision, native tool schema/record, real SQLite guarded CRUD and rollback, full native server lifecycle with actual SQLite subprocess, unknown-write fence, Agent Chat bootstrap and permission-card UI fixture, and real MariaDB 10.11 InnoDB transaction regression passed. MariaDB test actually executed (0.62s, not skipped). No saved user database used.
- The local lane is implemented and these targeted tests pass, but production gate remains OFF. Next batch: verify profile mutation/secret rotation invalidation through actual HTTP endpoints, archive/delete and denied/unsupported modes, actual process restart and browser smoke where available, provider wire/manifest/compact capability consistency and broad integration status; then activate only verified local legacy lane. Run Manager remains explicitly unadvertised until its durable approval/execution integration is complete. Do not infer actual browser or installed-daemon verification from the fixtures.

## Batch 6e — profile and conversation invalidation

- Added real profile HTTP create/update/credential rotation/read_only/delete regression across two permission scopes, stale challenge denial and no resurrection after restoring prior settings; archive/unarchive/delete API revocation test. SQLite fingerprint now tracks configured path and resolved inode, preventing resurrection after an observed symlink target switch and restoration. External filesystem changes that occur entirely between observations are not claimed detectable.
- Availability checks workspace ownership. Malformed permission calls now return repair guidance; model must not repeatedly ask for a denied grant. No changes to manual PATCH/COLLECT.
- Broad protocol core and failed-queue jobs 46612660301 and 46612297034 were SUCCESS. New focused CI pending; activation still OFF.

## Batch 6f — local activation and scoped grammar

- Batch 6e commit 93cd353a5229b6e682741c1db58e9f1c41fa2392, dedicated CI [46613956383](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46613956383): both jobs SUCCESS. Actual HTTP profile rotation/read-only/delete, archive/delete, observed SQLite identity and native write lifecycle tests ran and passed; real MariaDB and UI fixture also passed.
- Enabled verified local legacy lane (ToolsEnabled=true), removed fixture-only override so server lifecycle tests now exercise production availability. Added explicit unsupported owner/archive/workspace/shared/registry regression and scoped DATABASE grammar help through existing AI Manifest, available only in the enabled local lane. No manual schema/pack changes and no secret/profile listing in help. The Run Manager manifest call uses default unavailable, with no tool advertisement.
- Activation CI pending. Real installed browser/daemon restart smoke and Run Manager integration remain open. No claim of complete HANDOFF 24. Next: verify activation CI, implement Run Manager durable user decision, admission and receipt integration before advertising either native DB tool there. Keep all existing restrictions.

## Verification checkpoint — local lane activated

- Activation commit aeec2af4dc4c37e5e3cf225b1e28b7e5a400291e. Dedicated CI [46614397663](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46614397663): both jobs SUCCESS. TestAgentDatabaseProductionAvailabilityAndHelp and TestAgentDatabaseLocalLifecycle actually ran using production availability (no fixture override); permission-card DOM regression and real MariaDB regression also passed. Broader core run 46614397737 still in progress at checkpoint.
- Next Batch 5b: Run Manager requires a separate durable approval route for its canonical run/attempt/call/snapshot, not a reuse of the legacy ToolCallRecord without provenance. Its WaitingToolResolver currently handles COLLECT/Manifest reads and denies other unsupported calls; ContinueWithToolResults persists a new snapshot and queues a successor attempt. Implement exact waiting-attempt owner decision with no replay or stale challenge, journal-before-grant, no provider egress until RAM grant committed, dedicated pre-write intent and post-write receipt under worker epoch/fence and conversation lease; a stopped/interrupted or uncertain write must never re-enter native execution. Bind grants to canonical owner conversation/workspace/project, not worktree path or run ID; validate actual execution workspace and current scope. Only advertise DB tools in ToolSupport after these invariants and UI routes are proven. Add explicit Run Manager lifecycle tests including restart while waiting, concurrent stop/revoke, write receipt failure, provider feedback retry and another run in same conversation. Real installed browser/restart smoke remains pending.

## Batch 5b.1 — Run Manager database write journal

- Added dedicated write-once per-call intent/receipt sidecars, fsynced before native egress and provider continuation respectively, independent of run record rewrites. Exact live worker epoch, run/attempt/snapshot/call provenance, canonical disk record and same-host run fence checked before admission. Incomplete intent, receipt failure or UNKNOWN cannot authorize automatic replay. Generic Run Manager retry/continuation now refuse unclosed/unknown native write evidence or mismatched tool result; known exact receipt can be delivered without repeating execution.
- Added focused journal regression for stale attempt, one-time execution, durable pre-egress checkpoint, forged receipt, restart-equivalent reopen and UNKNOWN terminal handling. No production Run Manager tool exposure yet. Existing run manager process fencing is not generally wired to all lifecycle paths; this primitive uses its explicit per-run OS fence but does not claim general cross-process manager correctness. Caller must hold conversation lease and revalidate actual live grants; permission decision bridge, snapshot continuation, dispatch, UI and full recovery test remain next. Local Agent Chat activation unchanged.

## Batch 5b.2 — journal-before-grant Run Manager decision

- Added native Run Manager decision primitive, exact pending call provenance, argument digest, live attempt and input snapshot binding. Reuses process RAM grant registry challenge/revision checks and existing snapshot continuation, but holds the run manager mutex while the grant registry persists the new run journal before installing selected rights; worker wakes only after grant installation. Generic tool-result continuation cannot manufacture GRANTED/DENIED permission receipts. New regression covers stale snapshot/revision, partial approval, persisted decision before wake, replay and restart.
- Batch 5b.1 commit a7bcc130794574027646e99f3f5e93de1ef7dcca. Previous activation broad core 46614397737 both jobs SUCCESS. New run-specific primitives still NOT advertised or reachable through UI/API; next connect actual owner decision route, verify snapshot content and live profile/workspace binding, then worker execution/receipt recovery, and UI. No changes to local Agent Chat or manual SQL paths.

## Batch 5b.3 — challenge provenance hardening

- Batch 5b.2 commit 443013f30ab1b8e9b34cc59e6811f34812ca8931. Namespaced RAM challenge binding by run/attempt/input snapshot/call (SHA-256), so a reused provider call ID cannot transfer consent between runs in one conversation. Permission decision now holds the same-host run fence and cross-checks canonical on-disk waiting record before grant. Generic multi-call continuation cannot fabricate owner-decision results. Added regression for different run/attempt challenge keys. Still no Run Manager advertisement; actual server API must use DatabasePermissionChallengeKey when creating pending challenge.

Batch 5b.3 commit 26d23c7ae92b658ad7b7e9e02a93589eb4579577. CI 46616123868 failed compilation due to swapped selected/revision arguments to DecideAtRevision; corrected against actual signature. No feature activation; latest CI still required.

## Batch 5b.4 — staged Run Manager owner approval API and snapshot binding

- Parent d0bc668066912e1b9929c324511dedef9414fae4. CI 46616411376 observed: failed-queue SUCCESS, autonomous run lifecycle step SUCCESS, core job still running. Concurrent Coder changes retained.
- Added dedicated POST run/call database-permission prepare/decide bridge, exact attempt/input snapshot/call/digest/session revision, authenticated local owner and verified execution identity, immutable input history prefix and fresh call check, canonical owner profile lookup, explicit consent, persisted successor snapshot and manager journal-before-grant. Empty selection may durably deny without a live profile or RAM challenge. Obsolete run challenges can be retired on explicit review; live sibling review is preserved.
- Separate Run Manager gate remains OFF; public Unified run creation policy was independently suspended and is unchanged. No UI/worker dispatch or advertisement yet. Added focused denial and disabled-route regression source; no local build or new CI result claimed. Next: worker admission/receipt execution, continuation fencing, UI and full lifecycle regression. Legacy and manual PATCH/COLLECT unchanged.

## Batch 5b.5 — staged native database worker and conversation uncertainty fence

- Parent c390914fbfbe760c5d8c5e634a61627c2bb97466. Original checkpoint CI 46616411376 now both jobs SUCCESS. Batch 5b.4 code is committed; CI 46617621518 and 46617621445 were still running when checked.
- Added single-call worker dispatch using the exact immutable snapshot, execution project, owner-conversation lease and process grant checks. The worker calls the shared guarded adapter implementation only through the durable per-call intent/receipt primitive. Valid permission calls wait for owner review; invalid requests get a rejection. UNKNOWN or missing receipt retires grants and blocks automatic provider continuation; sibling runs cannot bypass an uncertain predecessor by changing call/run IDs. A fresh owner-originated turn after a terminal predecessor is required to resume permission admission.
- Generic continuation rejects fabricated PASS/UNKNOWN database write results without an intent. Added focused journal and sibling fence tests. No change to Legacy availability or manual PATCH/COLLECT. Gate remains OFF, no advertisement or UI; known receipt recovery, provider capability/schema, UI checkbox and end-to-end fixture still pending. New batch uncompiled/unverified here; rely on focused CI evidence before activation.

## Batch 5b.6 — staged Run Manager provider schema and capability wiring

- Parent 0effcdedd88ec71f97c03d50136d1e9d002c8890; Batch 5b.5 c9d8f70983d993e80eb2cd7f0f7100b2f05d0717. Dedicated database CI 46618134900 both jobs SUCCESS, real MariaDB and Legacy lifecycle regression passed. Core 46618134967 autonomous lifecycle step PASS; remainder pending. Concurrent HANDOFF 23 changes retained.
- Added a separate Run Manager database ToolSupport bit, canonical payload schema, matching scoped Manifest help and instructions, GET run UI availability projection. Same backend-only availability gate controls provider options and worker. Isolated fixtures can use the real executor with an internal override; production gate remains OFF. Existing Legacy and manual paths unchanged.
- Next: checkbox card, explicit recovery after restart or known receipt, Run Manager full provider/SQLite/API fixture and UI regression. Do not activate yet.

## Batch 5b.7 — Run Manager permission checkbox card

- Parent 85a299918804caea6bc73ce653aa7b9f389d8ed5; provider capability checkpoint 85a299918804caea6bc73ce653aa7b9f389d8ed5. Dedicated Run UI consumes the gated backend projection, renders independent unchecked table/operation boxes, explicitly reviews the canonical request, binds digest/attempt/snapshot/revision, preserves selection across same-challenge polling and clears on new challenge or rejection. Deny all is explicit. No permission state saved to browser storage.
- Added DOM/HTTP fixture for review, partial grant and challenge reset. Legacy Agent Chat card and manual PATCH/COLLECT untouched. Gate remains OFF. Next: interrupted approval fresh-challenge recovery, exact known-receipt recovery, full worker+API+SQLite end-to-end fixture and actual CI evidence.

## Batch 5b.8 — interrupted permission and receipt recovery

- Parent a5f95734065bddb062c3d3c5a32c7bf4721ec8e3. Interrupted pending permissions can be reviewed against a new RAM challenge; stopped permission cannot grant. Generic retry rejects pending database calls. Explicit `recover` action uses the exact durable PASS/REJECTED receipt, attempt, snapshot, epoch and digest; missing/UNKNOWN receipt remains blocked. No adapter invocation or grant reconstruction in recovery. UI provides fresh review or receipt recovery, with production gate still OFF.
- Next: targeted manager recovery tests, actual provider+API+SQLite integration and CI verification. No manual PATCH/COLLECT changes.

## Batch 5b.9 — end-to-end and recovery regression

- Parent d60a6cb5cd60d87b6d683956c11dd5447d65bade. Added real Run Manager/provider stub/API/SQLite lifecycle test (partial approval, actual insert, denied delete, durable result before provider continuation, stale decision, cross-conversation isolation). Added interrupted fresh-challenge and known/unknown receipt recovery tests. Dedicated CI now runs manager DB tests and Run UI DOM tests and watches native Run DB files.
- Previous core CI 46618898013 and dedicated database CI 46618897740 PASS at 85a29991; newer recovery and end-to-end evidence still pending. Gate remains OFF. No manual dispatch or Legacy change.

## Batch 5b.10 — stream finality and owner lease contention

- Parent a2ffd6c71c7536549ca3a2056331b55f79ffdfb5. Dedicated CI 46620079409 BOTH jobs SUCCESS at a2ffd6c7. Actual TestAgentDatabaseRunManagerLifecycle, manager DB regression, Run Manager checkbox DOM fixture and Legacy lifecycle tests executed successfully. MariaDB disposable service also PASS.
- Native database calls require exact unique final transport confirmation, not streamed fragments; existing UCE/PATCH/COLLECT behavior untouched. Added database-specific stream regression. Worker waits boundedly for brief owner conversation lease contention, then rechecks current attempt before native dispatch. Gate remains OFF pending final verification and outstanding stop/revoke and feedback tests.

## Batch 5b.11 — same-conversation reuse, failed feedback and stop/revoke regression

- Parent c740bf61f2d2781ea6d6603a83aa205a3996c6ee. Dedicated CI 46620438926 at c740bf61 SUCCESS (stream finality, Run Manager lifecycle, local and UI fixtures, manager recovery, MariaDB).
- Extended actual Run Manager/SQLite test to reuse exact grant in distinct run of same conversation, fail provider feedback after durable write, reopen manager with RAM grants cleared and explicitly deliver existing feedback without another mutation. Added receipt persistence failure, stopped permission rejection and concurrent revoke linearization tests; hide misleading generic retry/resume for a pending native database call. Gate remains OFF until final targeted CI. No manual PATCH/COLLECT changes.

## Batch 5b.12 — local Run Manager activation

- Parent cc40c57cc24e4d830a9e133c6d7d28e90ce43d8c. Dedicated CI 46620840999 BOTH jobs SUCCESS (extended Run Manager/SQLite reuse and failed-feedback recovery, receipt persistence, stopped permission, concurrent revoke and stream finality regressions). Enabled only the local native Run Manager database capability after passing focused regression; the public Unified run creation policy stays suspended and untouched. Production route and executor now exercised by the existing lifecycle fixture, with explicit unsupported owner/shared/missing-adapter checks. Legacy Agent Chat and manual PATCH/COLLECT paths unchanged.
- Activation CI pending; Batch 6 real installed browser/daemon restart smoke remains open. Test fixtures and disposable MariaDB/SQLite are not an installed daemon/browser test. No claim of full HANDOFF 24 completion.

## Batch 6g — activation verification and review digest compatibility

- Parent 0441edfbcd8418c3d00c0ce0fbe7859a2d37e3b5. Activation CI 46621116323 and core CI 46621116118 BOTH jobs in each SUCCESS. Run Manager production lane verified; public Unified creation suspension preserved.
- Run UI no longer relies on Web Crypto secure-context availability to hash canonical provider arguments. GET /runs supplies a read-only review digest bound to exact run/attempt/snapshot/call; prepare echoes the verified digest. UI resets stale drafts and rejects missing/mismatched binding. Backend still independently verifies all consent/identity/digest/revision/challenge checks. No remote/shared availability or transport policy changed; no Legacy card or manual tool changes.
- Added server projection and DOM stale-binding regression. New CI pending. Installed browser/daemon smoke remains open; next add actual process boundary regression and operator smoke checklist.

## Batch 6h — actual process boundary regression and installed smoke checklist

- Parent 9462d336ec16f1f92f7757c5004a44208c699ded. Added separate server test-binary subprocesses sharing the durable profile, conversation and SQLite files. Process 1 grants INSERT and performs one real write, verifies HTTP reload exposes the grant and creates a pending challenge. Process 2 starts with fresh globals; old challenge rejected, write denied without permission, actual DB unchanged; fresh grant permits the second write. No installed release daemon/browser claim. This uses the shared production grant registry/adapter, not the Run Manager provider API (covered by 5b lifecycle).
- Operator smoke checklist (only disposable DB; never a production profile): install a passing revision, open Legacy Agent Chat, ask to create a test table and insert a row; approve CREATE only, verify INSERT needs another approval; approve INSERT, reload the page and confirm same conversation can insert again; open a second conversation and verify it must ask. Restart TaskDeck (not just refresh), confirm grants empty and previous pending review needs a fresh challenge. Revoke and verify future mutation is denied. Repeat UPDATE/DELETE with independent choices and verify actual rows via Workbench read-only query. Check manual PATCH/COLLECT still reject unsupported direct DB write actions. Run Manager browser smoke only when the independent Unified creation policy allows new runs, or with an existing eligible run. Record OS/browser/version, daemon revision, test profile, outcomes, no secrets. Real installed smoke remains NOT_RUN in this session.

## Batch 6i — observed SQLite target loss invalidation

- Parent 6c1922e480011b077b775cc2b3414c795074ac0e. Dedicated CI 46622971831 at 9462d336 both jobs SUCCESS. Found a shared identity edge case: observed missing/non-regular SQLite path previously returned an error without retiring its cached inode nonce; restoring the old path could revive authorization. Retire the nonce on an observed invalid target and serialize observations; restored paths always get a new fingerprint. Regression tests both missing and directory targets, old grant and pending challenge denial. This is a fail-closed correction to the common DB identity helper, not a Legacy chat workflow change. Changes entirely between observations remain undetectable; no manual PATCH/COLLECT changes. CI for process restart and this correction pending.

## Batch 6j — final automated verification checkpoint

- Source checkpoint f582c873d51965dafa0ac819311d34db32c4d5fb. Activation CI 46621116323 (database focused and MariaDB) and 46621116118 (Agent Chat core and failed queue) all SUCCESS at 9aca17d8. Review digest compatibility CI 46622971831 both jobs SUCCESS. Actual two-process restart regression CI 46623166688 both jobs SUCCESS. Final focused CI [46623347891](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46623347891) both jobs SUCCESS, including executed TestAgentDatabaseObservedUnavailableSQLiteIdentityCannotRevive, TestAgentDatabaseProcessRestart (grant and restart child processes), TestAgentDatabaseLocalLifecycle, TestAgentDatabaseRunManagerLifecycle, checkbox DOM regression, and disposable MariaDB.
- Broad final core CI [46623347877](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46623347877) was in progress at checkpoint. Do not claim its outcome until verified. No additional manual CI dispatch.
- Source implementation and focused automated verification complete for HANDOFF 24 scope. Remaining operator-only installed release/browser smoke uses Batch 6h checklist. Actual installed daemon/self-update, physical browser and database-server versions other than verified MariaDB/SQLite fixtures are not claimed tested. No manual PATCH/COLLECT schema or workflow change; normal Legacy behavior retained, with fail-closed SQLite target-loss fix shared by both lanes. No change to separate Unified run creation suspension or concurrent coder work.

## Follow-up — owner reason and review diagnostics (2026-12-01)

- Parent 218ea0f26fb4a60e52bbd00d35de9722764f7b42. User reported Legacy permission checkboxes stay disabled even after Review. The actual HTTP failure is not available; exact ID vs name and revision drift are possible. Retain exact ID, profile safety and challenge checks; report actionable missing-profile diagnostics rather than silently granting by name. Add optional bounded owner_reason to both native decision APIs, durable canonical results and provider feedback; free text never grants rights. Older reason-less receipts remain byte-compatible. Clarify SELECT uses existing COLLECT database_select without a write permission request. UI follow-up must preserve reason across redraws and keep Grant gated on current review. No manual tool schema changes.

- Legacy UI follow-up: automatic read-only preparation, selectable draft checkboxes even on review failure, grant stays gated by exact current challenge and revision; retained card updated via current draft view, revision included in card render version; distinguish requested from verified profile and persist inline errors. Optional reason textbox on both lanes; typed reason retained on in-page redraw, transmitted only by explicit decision. Added DOM regression for review completing after redraw, stale revision, failed review with denial and reason. No permission scope widening. Actual operator HTTP log not provided yet.

## Follow-up — fresh permission request after denial

- Parent 47f63f4b78340488549839069e5045f051a3aac2. Owner clarified denial is specific to the current request, not a permanent prohibition. Shared Legacy/Run Manager tool instructions now permit a fresh request on a genuine new need or owner reconsideration, with changed circumstances explained and prior owner_reason respected. No immediate unchanged repeat or consent bypass. Backend already permits new requests and never installs a deny blacklist; no authority logic or manual PATCH/COLLECT changes. Added regression for deny -> unauthorized write blocked -> fresh challenge -> stale challenge rejected -> new explicit grant succeeds. Automated verification pending.


## 2026-12-02 — Native write profile name resolution
Both native permission and execute accept an exact saved display name or ID in the existing profile_id field (e.g. HaiTacLocal). Resolve in one saved catalog snapshot; ambiguous names and cross-profile name/ID collisions fail closed. Keep original model arguments and review digest, bind the challenge and RAM grant to the canonical ID, catalog, configuration/credential fingerprint, owner conversation and revision. Resolve again before positive decision and execution. Unified drain-only review verifies the exact original pending request plus canonical target. Never ask the owner for an internal ID when the saved name is known; ask only for genuinely missing/ambiguous target or unresolved transaction evidence. Read-only/production/non-direct restrictions, owner checkboxes, scoped grants, no raw SQL, no UNKNOWN replay and manual PATCH/COLLECT policy are unchanged. SQLite lifecycle tests exercise name permission and execution plus canonical-ID grants; selector and challenge tests cover collision and drift. Runtime acceptance pending.


## 2026-12-02 — Preflight rejection must not retire conversation grants
Incident 8308e815/rev834: permission acknowledged, native INSERT ep00_buffs returned UNKNOWN within 278 ms, no next provider request, generic collection_continuation failure. The old receipt erased adapter error codes; actual DB failure remains unverified. Built-in MySQL guarded DML preflight codes are now explicitly classified REJECTED before any mutation statement; fixed diagnostic messages and exact safe adapter code are returned to the model through existing continuation, with grants retained. Transport/commit/after-dispatch uncertainty and unrecognized adapters/codes still fail closed; no mutation replay, no relaxation of metadata/trigger/FK guards. AI Debug records receipt status/code and UI labels DB outputs as recorded rather than falsely sent as Patch results. True UNKNOWN retains manual owner reconciliation requirement. Regression source added; live acceptance pending.


## 2026-12-02 — Preserve structured adapter errors across the process boundary
Incident 8308e815/rev854 repeated after 8e3aaa4e. Root cause of ineffective classification: Process.readStdout flattened validated adapter error envelopes into fmt.Errorf; dbsession.Manager.Request returned non-nil err before the server could read response.Error. Preserve typed ResponseError (same existing error text and non-nil semantics), correlate operation/session in Request, classify via errors.As; no string matching or raw adapter text egress. Persist safe database_write_diagnostic journal event before terminal handling, including transport/timeout/unknown adapter distinctions, so daemon restart or empty provider trace window no longer erases the safe classification. Existing true-UNKNOWN write fence and metadata/trigger/FK protection retained. Process-level regression verifies typed error and rejects wrong response identity. Exact live MySQL refusal code is still unknown until a fresh diagnostic. Do not replay historical uncertain writes.


## 2026-12-02 — Operation-aware MySQL write guard (P1–P3)
User incident: plain INSERT into config_tool.ep00_buffs was rejected due to BEFORE UPDATE timestamp trigger. Built-in MySQL adapter now filters triggers by actual batch operations; accepts only a strictly anchored single BEFORE INSERT/UPDATE assignment to existing timestamp/datetime created_at or updated_at using CURRENT_TIMESTAMP/NOW, no arbitrary routine/compound statements. Ordinary INSERT does not cascade and outgoing FK integrity checks remain enforced by DB. UPDATE/DELETE inspect incoming FK rules, block unknown/unsafe effects; allow RESTRICT/NO ACTION; allow unrelated-column update only when referenced columns have no explicit/trigger/implicit generated or ON UPDATE changes. All checks inside the existing transaction with metadata lock; global visibility requirement unchanged. New safe receipt codes AGENT_DATABASE_TRIGGER_UNSAFE and AGENT_DATABASE_FK_CASCADE are definite preflight rejection, not UNKNOWN. SQLite guard unchanged. Added focused unit/live disposable MariaDB regressions. P4 indirect-effect authorization and P5 multi-table atomic transaction remain separate work; do not weaken guard or enable raw SQL fallback. Live acceptance on HaiTacLocal not run.


## 2026-12-02 — P5 MySQL atomic multi-table write batch
Exclusive execute shape {profile_id,database,batch:[{table,mutations}]} uses existing native tool, exact conversation grants for every direct table/operation, and one adapter transaction. Bound 32 ordered groups, 100 rows/group, 256 total, existing 64 KiB request cap; no DDL, raw SQL, cross-catalog or third-party/SQLite batch. Acquire all target metadata locks before preflight and before first mutation, then preserve requested order; each row must affect exactly one row, commit once. Exact table/action/index result verification; ambiguous failure remains UNKNOWN and cannot replay. Browser internal batch fields explicitly denied, other adapters reject. Added contract and disposable MariaDB parent/child success and rollback tests. P4 still open: indirect writes require a separately reviewed backend-derived impact graph, not merely existing direct grants. Runtime/CI acceptance pending.
