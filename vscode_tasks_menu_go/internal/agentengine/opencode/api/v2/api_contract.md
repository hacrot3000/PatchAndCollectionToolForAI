# V2 contract inventory (unverified host)
Reviewed official experimental API reference https://opencode.ai/docs/build/api and CLI https://opencode.ai/docs/cli/ on 2026-12-17. Expected version 2.5.1 is not installed in this environment. No binary hash, OpenAPI digest, live schema or authenticated transport has been verified. All below are candidates, not enabled capabilities.

| Operation | Reference route | Pending validation |
|---|---|---|
| Probe | GET /api/info | version, pid, paths, auth and private runtime identity |
| Create | POST /api/session | location and response shape |
| Read | GET /api/session/{sessionID}, GET .../message | pagination, projection, execution state |
| Submit | POST .../prompt | new input only; returns queued, not completion; schema and correlation |
| SSE | GET /api/event | stream envelope, session filtering, no assumed replay |
| Stop | POST .../interrupt?resume=false | reconcile child/tool terminal state |
| Forms | GET .../form; POST .../form/{formID}/reply | request ownership, answer shape |
| Permission | GET /api/permission/request | decision route, approve once |
| Fork/delete/switch | POST .../fork; DELETE ...; POST .../agent or .../model | capability gated |
| Compact | POST .../compact | native, never reconstruct context |

Synthetic transport fixtures: sse_test.go. Need real sanitized schema fixtures before enabling dialect. CLI defaults may attach to shared background service: private launch flags and resolved data paths must be verified. Do not attach to an existing personal daemon.
