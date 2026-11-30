# UCE reconciliation checkpoint

Baseline TaskDeck main: 2d57353662bf395975779696a9edabbcf4f58e6e. HANDOFF 22 TECHNICALLY_COMPLETE, owner acceptance pending; no coder task remains. Source-only OMP integration does not assert the inherited technical gates are complete.

| Mapping | Actual UCE implementation (relative to vscode_tasks_menu_go/internal/) | Decision |
|---|---|---|
| MAP-01 | agentchat/uce/registry.go, resolve.go, server/agent_uce_collect.go | reuse CAS/registry; add exact historical/active coverage, retention and receipt-gated carry |
| MAP-02 | agentchat/uce/parser.go, resolve.go, resolve_original.go | fix cp/mv/compose and immutable ranges; batch register only if additional reuse; no persistent state before receipt |
| MAP-03 | agentchat/uce/symbol_go.go, server/agent_uce.go | reuse Go AST/H; add verified opener resolver and Markdown; unsupported language explicit fallback |
| MAP-04 | agentchat/uce/revision.go | advisory exact candidate; never automatically change original F/approval |
| MAP-05 | agentchat/uce/resolve.go, resolve_original.go, compile.go | adapt upstream bounds/replacement grouping, preserve original bytes and native write lane |
| MAP-06 | agentchat/uce/parser.go, contract.go, server/agent_uce_feedback.go | retain compact grammar, strict body and revision framing; stable diagnostics |
| MAP-07 | server/agent_uce_collect.go, agent_chat_native_full_file_evidence.go | native COLLECT only; ZIP existence alone not proof of delivered coverage |
| MAP-08 | agentchat/uce/compile.go, server/agent_uce_feedback.go | reuse preview and compact feedback; add actual line counts, receipt-gated result |
| MAP-09 | agentchat/uce/resolve_original.go | raw byte spans; no normalization of untouched BOM/mixed EOL |
| MAP-10 | dev/upstream/omp-reference | optional stage oracle, not runtime |
| MAP-11 | _patch_lib/docs/UCE_AI_CONTRACT.md, agentchat/uce/capabilities.go | retain uce-1; advertise only supported capabilities |

Adapter contract: immutable F exact digest, H constrained to backing F and authorized span, Q pinned native search provenance, P revision lineage, X native command only; Resolver computes virtual plan, Compile generates native OPS; approval/queue/preflight remains unchanged. Existing server process registry shared per root to avoid stale in-process copies; multi-process locking and CAS retention require follow-up. Keep source-only status distinct from verification. No new parser/execution lane; the original-coordinate helper replaces previous sequential virtual edit implementation.

Known baseline defects identified during source review: parser content pointer referenced transient value; revision nested block duplicated; range coordinates shifted sequentially; cp/mv omitted destination direction, quoted create path and source binding inconsistent; H subranges could escape; native compile could omit deletion target and always set create=true; registry could recycle numeric IDs after expiration. These are correctness findings, not test results. No assumption that existing HANDOFF 22 tests exercised them.

B2 design: native line read may retain bounded exact raw bytes in a local-only ZIP member under reserved uce_snapshots/. Companion prints hash metadata, never raw member body; model only gets original numbered read rows. This is a native evidence artifact, not a second source reader. F coverage requires raw digest and exact displayed report/pack bytes; active-context ACK/compaction tracking is still pending. Q records bind same-receipt F references. Both pipelines keep native observation JSON valid. Existing symbol projection is deferred until exact symbol coverage can be proven.
