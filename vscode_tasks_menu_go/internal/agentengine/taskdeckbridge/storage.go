package taskdeckbridge

import (
 "context"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// StorageObservation reports bounded, read-only logical sizes, not
// filesystem blocks or quota. Nil means unavailable/incomplete. Runtime
// bytes cover the exact immutable runtime scope (not just this session).
// Attachment bytes/count cover published payloads of the exact session.
type StorageObservation struct{
 RuntimeFileBytes *uint64 `json:"runtime_file_bytes"`
 SessionAttachmentBytes *uint64 `json:"session_attachment_bytes"`
 SessionAttachmentCount *uint64 `json:"session_attachment_count"`
}

// StorageObserver is an optional host observation port, never a capability
// to read content, delete records, start a runtime, or change its quota.
type StorageObserver interface{
 ObserveStorage(context.Context,agentengine.SessionRef)(StorageObservation,error)
}
