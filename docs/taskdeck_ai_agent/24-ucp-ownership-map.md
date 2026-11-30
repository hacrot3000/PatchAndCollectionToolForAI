# UCP file ownership map (UCP-00.1.1)

Baseline SHA: `83a9e93af` at authoring; always reconcile to current `main` HEAD before edits.

| Path / call-site | Owner | Lane | Notes |
|---|---|---|---|
| `vscode_tasks_menu_go/internal/agentchat/ucc/*` | HANDOFF 24 | A | New UCC parser/compiler |
| `vscode_tasks_menu_go/internal/agentchat/collection_compact_contract.go` | HANDOFF 24 | A | Compact COLLECT tool schema |
| `vscode_tasks_menu_go/internal/server/agent_ucp_collect.go` | HANDOFF 24 | B | Compact arg expansion bridge |
| `vscode_tasks_menu_go/internal/agentchat/uce/*` | HANDOFF 22/23 | B | Reuse only; no duplicate engine |
| `vscode_tasks_menu_go/internal/server/agent_uce_*.go` | HANDOFF 22/23 | B | UCE integration surfaces |
| `vscode_tasks_menu_go/internal/server/agent_chat_native_collection.go` | Shared | B | Identity + queue; UCP hooks via `agent_ucp_collect.go` |
| `vscode_tasks_menu_go/internal/agentchat/responses.go` | Shared | B | Tool schemas; UCP compact branch isolated |
| `vscode_tasks_menu_go/internal/agentchat/provider_payload.go` | Shared | B | `CompactCollection` flag |
| `_patch_lib/python_patch_ai_sync.py` / `patch_ai_pack.go` | Other coder | B | Urgent DB doc full-sync; adopt, do not duplicate |
| `docs/taskdeck_ai_agent/24-ultra-compact-protocol-bidirectional-token-optimization.md` | HANDOFF 24 | A | Living dashboard |

Independent Lane A may proceed on `ucc/*`, capability catalog, benchmark harness scaffolding, and HANDOFF 24 without blocking on OMP shared runtime edits.

| `vscode_tasks_menu_go/internal/agentchat/ucp/*` | HANDOFF 24 | A | Request binding |
| `vscode_tasks_menu_go/internal/agentchat/ucr/*` | HANDOFF 24 | A | Compact receipt projection |
| `vscode_tasks_menu_go/internal/server/agent_ucp_binding.go` | HANDOFF 24 | B | Bind injection |
| `vscode_tasks_menu_go/internal/server/agent_ucr_collect.go` | HANDOFF 24 | B | Observation augment |
