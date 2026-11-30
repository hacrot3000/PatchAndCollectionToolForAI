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
