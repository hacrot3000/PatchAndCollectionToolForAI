# Multi Workspace — Code-first execution directive (2026-12-09)

**Read this first when resuming the small-context coder.** This directive supersedes the dispatch/checkpoint cadence in [MULTI_WORKSPACE_CODER_EXECUTION.md](MULTI_WORKSPACE_CODER_EXECUTION.md) §0, §1, §4–5 where it required all 27 audit cards before source implementation. [MULTI_WORKSPACE_MASTER_PLAN.md](MULTI_WORKSPACE_MASTER_PLAN.md) remains the canonical requirements and release acceptance. No new feature scope, no permission grant, no reduced safety gate.

## 1. Resume immediately with source

The owner showed a local uncommitted handbook diff reporting AUD-01–04 INVENTORIED (4/27), current/next AUD-05 and zero source cards. Preserve those entries and any newer local work. This is a reported checkpoint, not independently verified audit completion. Do not replace the handbook from origin, reset, stash, or discard its changes.

If still in B00, stop the sequential audit-only loop. Perform a minimal SET-01 contract slice and proceed to B01 / WS-01.01–08. If already writing source, continue the actual current dependency-ready source card; do not rewind to B00.

First source slice:
1. Read local Git status/HEAD and only the WS-01 group and relevant Master Plan §15 identity/resolver contract. Inspect existing `vscode_tasks_menu_go/internal/agentrun/workspace.go` (WorkspaceBinding, WorkspaceRegistry, ResolveRun/Resolve) and `internal/server/workspace_roots.go` (workspaceRootRecord, primaryWorkspaceRoot, resolveWorkspaceRoot) plus actual authenticated owner/project identity definitions. Paths relative to Go module where abbreviated. Search current code if anchors changed.
2. Choose minimal compatible schema/type/interface additions for persistent project/owner/repository/workspace IDs, revision/generation and resolver contract. Reuse existing store and auth primitives; no second competing authoritative registry. Distinguish logical ID from path-derived legacy ID. A type-only foundation is an interim slice, not an implemented end-to-end resolver.
3. Write actual Go code for the first dependency-ready slice (WS-01.02/03), then durable storage and live resolution/CAS (WS-01.04/05), local compatibility and API consumers (WS-01.06/07). WS-01.01 discovery may be combined with the first source diff; focused negatives WS-01.08. Keep existing shared mode fail-closed and feature OFF. Do not route new writes until authority/executor/lease dependencies are ready.
4. Read back changed code/diff. Add focused regression where applicable. Commit a coherent source batch with a short checkpoint using authorized Git lane; if unavailable record local pending. Proceed to next dependency-ready source work. Do not repeatedly edit the plan while gathering evidence.

## 2. Audit just in time

AUD-05–27 remain required inventory, but are no longer sequential prerequisites for B01. Read only the relevant audit card when preparing its implementation adapter. This table maps initial audit work to its consumer batch; if a lane has multiple consumers record remaining paths and complete before release.

| Audit | Source consumer |
|---|---|
| AUD-01–04 | Preserve existing records; verify relevant findings at B06/B07 |
| AUD-05–09 | B02/B03/B06 — Git mutation/worktree, terminal, remote terminal, task start |
| AUD-10–12 | B07/B08 — task variables/DAG, schedule, remote task |
| AUD-13 | B05/B11 — manual/native Patch/Collect |
| AUD-14 | B10 — AI provider admission |
| AUD-15–17 | B11 — AI native collection/edit/receipts |
| AUD-18 | B12 — AI continuation/feedback |
| AUD-19–20 | B13 — TaskPlan/Run/permissions |
| AUD-21 | B12 — context/cache |
| AUD-22 | B13 — sharing |
| AUD-23 | B04 — broker/recovery |
| AUD-24 | B05/B11/B13 — debug/audit/export |
| AUD-25–26 | B04/B14 — deployment/upgrade |
| AUD-27 | B14 — housekeeping |

Check exact AUD headings in the existing handbook; if a mapping is ambiguous use its actual lane and dependency, not numeric guesswork. Complete all inventory and mandatory route classifications before B15 production acceptance. Denied routes do not count as delivered promised features.

## 3. Effort and checkpoint policy

- Development target: about 85% source implementation, 5% targeted discovery, 5–7% focused tests, remainder checkpoint/commit. Not a hard limit on necessary safety investigation or final acceptance. Consolidate integration verification at B15; no repeated full CI merely for documentation edits.
- One coherent code slice at a time. Read existing symbol/range and relevant contracts only; native COLLECT first, UCE Search & Replace. Do not reread 3,541 lines or repeat already valid evidence. No premature context compaction; only actual hard limit.
- No new plan/architecture document unless required to resolve a concrete contract. A short checkpoint after a meaningful source slice or before context handoff is sufficient. Group audit observations with the source batch; do not spend a separate PATCH after every COLLECT. Preserve exact IDs and honest evidence.
- Keep separate counters: AUDIT_DONE, SOURCE_READY, VERIFIED_SUBTASKS, VERIFICATION_PASS. A docs-only diff never increments SOURCE_READY. No fake commit/test/receipt. If two consecutive cycles only change docs, select a dependency-ready source card or state the exact technical/authority blocker. Do not force unsafe changes to satisfy this heuristic.
- If an individual test cannot run, record NOT_RUN and continue unrelated feasible source. If authority, scope, or UNKNOWN side effect blocks execution, retain that fence and work on an independent safe slice.

Checkpoint minimum:
```text
CURRENT_BATCH=...
CURRENT_CARD=...
SOURCE_CHANGE=file:function or NONE
LAST_SOURCE_COMMIT=actual SHA or prior SHA
LOCAL_COMMIT_PENDING=YES/NO
LAST_VERIFICATION=PASS/FAIL/NOT_RUN + evidence
NEXT_CARD=...
OPEN_BLOCKER=NONE or exact reason
```
Update corresponding existing handbook fields and card evidence; do not invent a new parallel state store. Keep existing counters consistent with actual work.

## 4. Non-negotiable release gates

All 276 source requirements, 27 audits, 37 acceptance cases and 41 parent DoDs remain. Keep owner/project/workspace identity, native receipt, CAS/generation, lease, permission and UNKNOWN protections. Preserve tasks.json compatibility, Legacy/Unified AI, AF/AC/CMD/CLP, full history/cache and UCE/UCC/UCR. Never enable shared multi-source production before required executor isolation and integration/live gates. No restart/self-update of running local TaskDeck, no destructive Git commands, no migration or real deployment without owner authority. Do not create Python PATCH or bypass command restrictions.

## 5. Short resume prompt

> Tiếp tục MULTI_WORKSPACE_CODER_EXECUTION.md theo MULTI_WORKSPACE_CODE_FIRST.md. Giữ checkpoint local. Bỏ yêu cầu audit toàn bộ trước khi code; SET-01 tối thiểu rồi B01/WS-01.02–03 nếu chưa có source, audit đúng module khi triển khai. Ưu tiên code thật, chỉ cập nhật checkpoint sau slice có ý nghĩa. Không compact trừ hard limit, không bỏ guard, không giả PASS. Tự tiếp tục các source card khả thi; nghiệm thu tích hợp cuối.

This file changes execution order only. No source implementation/test or local checkpoint mutation was performed when creating it.
