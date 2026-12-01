# Compatibility contract

| Topic | Required TaskDeck behavior | Upstream difference |
|---|---|---|
| Identity | Scoped immutable F handle and raw SHA-256 | Short normalized hash |
| Coverage | Fail closed on unknown or truncated coverage | Some fallback modes |
| Stale edit | Candidate only, new native COLLECT and approval | Recovery may remap |
| Move | No implicit overwrite | Some overwrite support |
| Text | Exact untouched bytes including mixed EOL and BOM | Normalization |
| Parser | Only negotiated semantics-preserving fixes | More permissive normalization |
| State | Durable scoped registers, native receipt before publication | Session-local state |
| Mutation | Native package, fence, approval, rollback, truthful partial | Host writer |
| Preview | Provisional, read-only, no admission before complete call | Upstream session preview |
| Paths | Native authorization only | Additional URL/notebook modes |
| AI | No auxiliary model by default | Magic edit available |

These are requirements, not claims of implemented or verified parity. Lane B must reconcile actual UCE before assigning local targets. Developer-only tools cannot act as production editor or execution engine.

## OMP-06 native boundary decisions (construction)

- Virtual original coordinates remain fixed; no upstream automatic echo removal, relocation, indentation rewrite, formatting, or implicit overwrite. Native approval binds the exact deterministic package, not a suggested range.
- Unchanged original byte segments are copied directly; authored DSL rows are logical LF, serialized with the selected local EOL; reuse/cut bytes retain original EOL. Original BOM is excluded from line edits; whole write retains BOM; explicit whole-file remove deletes the file. Final newline of a replaced span is inherited from its last original row. Mixed endings in untouched regions are never normalized. Whole-file replacement is an explicit rewrite, not preservation of removed internal rows.
- For fully delivered, bounded, originally parseable Go files, a newly invalid virtual parse is rejected before package creation; pre-existing invalid, unsupported or partially seen source retains numeric edit semantics. No parser error text containing source is exposed. No inferred relocation.
- Compiler rejects duplicate/missing target records, mismatched path/raw old/new digests and false no-op classifications. This is a pure consistency gate; native live-byte preflight, scope/fence, approval and exact mutation/rollback targets remain authoritative. Native rollback may fail or be partial; FAIL/UNKNOWN are not proof of unchanged source. No automatic replay.
- Source reviewed; milestone verification pending. Boundary echo and landing classification are still open.

### B34 conservative echo, landing and text semantics

- Single authored line edit with full delivered proof: reject exact adjacent echoes of at least two distinct substantive rows (bounded eight-row scan). Explicit reuse, single-row coincidences and compound edits are not classified. Intentional repetition can be expressed with cp or a replacement whose selected range includes the repeated context. No auto trimming. This is deliberately narrower than upstream replacement-group classification.
- A newly invalid bounded Go parse may include one indentation-compatible, nearby standalone closer candidate for a single authored insert; max four probes, only unique parseable alternative, no application and no semantic guarantee.
- Equal-row-count replacement/whole rewrite preserves each original LF/CRLF delimiter; changed row count uses local EOL and retains original terminal delimiter. Compose rejects accidental unterminated fragment joins rather than silently adding/removing bytes. Exact reuse is otherwise retained.

### B35 normalization allowlist

Pinned parser.rs upstream repairs bare body/ranges, snapshot rows, minus bullets/diff old rows, read metadata, empty PUT-to-CUT, CUT colon and coalesced overlaps. TaskDeck rejects those because intent or deletion authority is ambiguous; no foreign diff/Markdown repair. Existing repository malformed fixtures cover unknown op, missing +, unterminated quote, trailing tokens, orphan body and overlapping ranges; these are regression examples, not measured production incident frequencies. Only initial single transport BOM is newly normalized; existing CRLF framing retained. Exact original e and outer call arguments remain bound; framing warnings derived without migrating old proposal digests. No-op compiler returns typed denial, not native execution or a progress-loop policy yet.

B38 stale mapping: upstream diff remap/application is replaced by a bounded exact-row unique-window matcher (KMP); require full delivered proof for both versions, same path and BOM, distinct ref/hash, unique target and neighboring context. Support only single-file numeric r/d/s batches; reject overlap, changed rows, duplicate targets, unsupported operations, incomplete proof and Go parse failures. No live reader, mutation, automatic rebase, or approval. Other languages have no syntax guarantee. Server scope/lifecycle bridge pending.

B41 MAP-08: pinned diff_string.rs LineDiff references Myers and numbered contextual diffs. TaskDeck chooses exact raw-row insertion/deletion counts (bounded LCS after common prefix/suffix) instead of source text; unavailable counts explicit, no approximation. Native verified post-state and exact approved archive prerequisite, modify/delete base from scoped full historical delivery. Provider projection omits full proof array, preserves native/test/receipt fields and binds final catalog bytes once. No mutation or context authority. Streaming preview and measured token benchmark remain pending.

B43 MAP-08 preview.rs: adapt streaming preview as pure bounded UCE prefix parse + optional immutable virtual resolution; do not use upstream live-file recovery, streaming partial clipboard or unresolved edit dropping. Exact JSON e prefix, closed operation boundary, numeric local F only, no revision/guard/command/block preview, no source body exposed. Context cancellation checks and fixed budgets. Legacy/Unified UI integration pending.

B53 MAP-03: retain standard Go AST and conservative root ATX Markdown adapter; no additional Tree-sitter runtime/dependency required for the supported scope. Shared lowerVerifiedBlock for resolver and staged register, physical //line positions, bounded row scan, capability advertisement tied to existing dispatch. Nim and other languages use numeric ranges. B52 automatic UCE package race PASS; new adapter parity fixtures not yet executed.

B54 MAP-06 slip inventory: upstream bare range/snapshot auto-PUT, empty PUT-to-CUT, minus-row resolution, uniform hashline prefix stripping, overlap normalization and streaming-tolerant finish are intentionally not authoritative UCE repairs. Existing repository fixtures are regression evidence, not measured production incidence. UCE accepts BOM/CRLF framing only; reject ambiguous CR, quoted control coordinates and invalid nested/empty blocks. Fixed source-free slip classes are retained in existing denial feedback for future actual incident review. Production slip sample unavailable; 07.1.1 remains open.

B57 source integration: all 29 port rows classified (10 existing implementation/compare rows, 19 reference-only rows). Local commit records the inspected main snapshot, not necessarily first introduction. Keep upstream lock/blobs, MIT attribution and original strategy; no claim of completed dependency/license audit. Remove obsolete server stale-verifier path superseded by exact native predecessor reconciliation; remove unused unbound proposal wrapper. Resolver and registry share explicit IR reference enumeration; new proposal pins also cover check X and F/H/Q guards, leaving C guard ownership with UCM. Existing metadata is not bulk rewritten; previously evicted evidence still requires targeted COLLECT. Native approval/queue/executor remain unchanged.
