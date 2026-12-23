package agentengine

import "context"

// Host ports are implemented by TaskDeck composition, not by engine adapters.
// Authorization is live and must be checked before each dispatch, not merely
// at session creation. Scope must originate from the authenticated host.
type Action string

const (
 ActionCreate Action = "session.create"
 ActionSubmit Action = "session.submit"
 ActionObserve Action = "session.observe"
 ActionInterrupt Action = "session.interrupt"
 ActionPermission Action = "session.permission"
 ActionForm Action = "session.form"
 ActionMCP Action = "mcp.execute"
 ActionSelection Action = "session.selection"
 ActionPreference Action = "engine.preference"
)

type Authz interface { Authorize(context.Context, Scope, Action, string) error }
type WorkspaceLease struct { ID, Root string; Writable bool }
type WorkspaceResolver interface { ResolveWorkspace(context.Context, Scope) (WorkspaceLease, error) }
type RuntimeAdmission struct { RuntimeID string; Generation uint64; IsolationVerified, EgressVerified bool }
type RuntimePolicy interface { AdmitRuntime(context.Context, Scope, WorkspaceLease) (RuntimeAdmission, error) }
// CredentialBroker provisions engine-native configuration behind the execution
// boundary. It must never return a provider secret to a caller or projection.
type CredentialBroker interface { Provision(context.Context, Scope, RuntimeAdmission) error }
type ResolvedAttachment struct { Ref AttachmentRef; NativePath, Name, SHA256 string; Size int64 }
type AttachmentResolver interface { ResolveAttachment(context.Context, Scope, AttachmentRef) (ResolvedAttachment, error) }
type AuditRecord struct { Scope Scope; Engine EngineID; Action Action; ResourceID, Outcome string }
type AuditSink interface { Record(context.Context, AuditRecord) error }
type RunLease interface { Acquire(context.Context, Scope, string) (func(), error) }
type MCPRequest struct { OperationID, Tool string; Arguments []byte }
type MCPReceipt struct { OperationID string; Certainty Certainty; Result []byte }
type MCPExecutor interface { Execute(context.Context, SessionRef, MCPRequest) (MCPReceipt, error) }

// Router resolves only an explicit engine binding, never inference from a
// failed external lookup. Native callers keep their existing dispatch path.
type Router struct { Registry *Registry; Authz Authz }
func (r Router) Resolve(ctx context.Context, scope Scope, binding Binding, action Action) (Engine, error) {
 if r.Registry == nil || r.Authz == nil || scope.Validate()!=nil || binding.SchemaVersion!=1 || binding.ConversationID=="" || binding.Ref.Engine=="" || binding.Ref.ConversationID!=binding.ConversationID { return nil, ErrScope }
 if binding.Ref.Engine!=NativeEngine && binding.Ref.Validate(scope,binding.Ref.Engine)!=nil { return nil, ErrScope }
 if binding.Ref.Engine==NativeEngine && binding.Ref.Scope!=scope { return nil, ErrScope }
 if err:=r.Authz.Authorize(ctx,scope,action,binding.ConversationID);err!=nil{return nil,err}
 return r.Registry.Resolve(binding.Ref.Engine)
}

// RunDispatcher is the trusted host primary-run admission path. It must
// retain the global slot and workspace lease beyond the HTTP request, until
// positive terminal evidence (or proven non-admission). It never owns agent
// context or continuation. Reconcile queries evidence, never replays a turn.
type RunDispatcher interface {
 Submit(context.Context,Engine,SessionRef,SubmitRequest)(SubmitReceipt,error)
 Reconcile(context.Context,Engine,SessionRef,string)(SubmitReceipt,error)
}

// PrimaryRunView exposes only TaskDeck's own correlation ID and admission
// state. No provider/native session ID, prompt, credential or workflow result.
type PrimaryRunView struct {
 MessageID string `json:"message_id"`
 Certainty Certainty `json:"certainty"`
 Submitting bool `json:"submitting"`
 // Wall-clock reservation duration, not native compute time. nil is unknown.
 ReservationSeconds *int64 `json:"reservation_seconds"`
 UnresolvedProviderAttempts int `json:"unresolved_provider_attempts"`
 // A timeout is only an inactivity observation; it never releases a lease.
 ProgressState string `json:"progress_state,omitempty"`
 InactivityDetectedAt int64 `json:"inactivity_detected_at,omitempty"`
 InactivityTimeoutSeconds int64 `json:"inactivity_timeout_seconds,omitempty"`
}
type PrimaryRunInspector interface {
 ActiveRun(context.Context,SessionRef)(*PrimaryRunView,error)
}

// RunHistory contains only TaskDeck's host-owned reservation metadata. It
// intentionally does not report workflow outcomes, native compute/usage,
// content, result evidence, credentials or external session identifiers.
type RunTimingView struct {
 MessageID string `json:"message_id"`
 Certainty Certainty `json:"certainty"`
 Settled bool `json:"settled"`
 Queued bool `json:"queued"`
 WaitSeconds *int64 `json:"wait_seconds"`
 ReservationSeconds *int64 `json:"reservation_seconds"`
}
type RunHistoryView struct {
 Records int `json:"records"`
 Accepted int `json:"accepted"`
 NotAccepted int `json:"not_accepted"`
 Unknown int `json:"unknown"`
 Settled int `json:"settled"`
 Active int `json:"active"`
 Truncated bool `json:"truncated"`
 Recent []RunTimingView `json:"recent"`
}
type RunHistoryInspector interface {
 RunHistory(context.Context,SessionRef)(RunHistoryView,error)
}

// RunControlAdmission fences native control operations against terminal proof.
// Permission/form/interrupt must belong to the exact active reservation;
// model/agent selection is a separate idle-only operation. The release
// function ends the control admission, never the primary run itself.
type RunControlAdmission interface {
 BeginControl(context.Context, Engine, SessionRef, Action) (func(), error)
}

// MCPReviewView is a bounded owner-only projection. No private profile
// fingerprint, credentials, native session or runtime identity is exposed.
type MCPReviewView struct{
 ID string `json:"id"`
 Tool string `json:"tool"`
 Target string `json:"target"`
 Arguments string `json:"arguments"`
 Fingerprint string `json:"fingerprint"`
 State string `json:"state"`
 ExpiresAt int64 `json:"expires_at"`
}
type MCPReviewDecision struct{
 ID string `json:"id"`
 Fingerprint string `json:"fingerprint"`
 Allow *bool `json:"allow"`
 ConfirmResult bool `json:"confirm_result"`
}
type MCPReviewController interface{
 ListReviews(context.Context,SessionRef)([]MCPReviewView,error)
 DecideReview(context.Context,SessionRef,MCPReviewDecision)error
}

// QueuedMessageView contains only host-owned user-message queue metadata.
// "accepted" is admission, not native completion; "settled" is terminal
// lease proof, not workflow success. No canonical transcript is kept here.
type QueuedMessageView struct {
 MessageID string `json:"message_id"`
 Sequence uint64 `json:"sequence"`
 State string `json:"state"`
 RetryAvailable bool `json:"retry_available,omitempty"`
 RetriedAs string `json:"retried_as,omitempty"`
 WaitSeconds *int64 `json:"wait_seconds"`
 ReservationSeconds *int64 `json:"reservation_seconds"`
}
// RejectedQueueRetry moves a positively non-admitted fresh input into a new
// explicit host queue entry. An unknown admission is never retryable.
type RejectedQueueRetry interface {
 RetryRejected(context.Context,Engine,SessionRef,string,string)(QueuedMessageView,error)
 DiscardRejected(context.Context,SessionRef,string)(QueuedMessageView,error)
}
type MessageQueue interface {
 Enqueue(context.Context,Engine,SessionRef,SubmitRequest)(QueuedMessageView,error)
 QueuedMessages(context.Context,SessionRef)([]QueuedMessageView,error)
 CancelQueued(context.Context,SessionRef,string)(QueuedMessageView,error)
}

// QueueControl fences TaskDeck admissions; unpausing does not resume a
// native tool or bypass an unsettled primary reservation.
type QueueControl interface {
 QueuePaused(context.Context,SessionRef)(bool,error)
 SetQueuePaused(context.Context,SessionRef,bool)error
}

// SelectionOptions is an owner-scoped live allowlist, not secret provider
// configuration or a claim about the native session's current selection.
type SelectionOptions struct {
 Models []ModelRef `json:"models"`
 Agents []string `json:"agents"`
 PendingSelection bool `json:"pending_selection"`
 PendingOperationID string `json:"pending_operation_id,omitempty"`
 ReceiptSupported bool `json:"receipt_supported,omitempty"`
}
type SelectionOptionsReader interface {
 SelectionOptions(context.Context,SessionRef)(SelectionOptions,error)
}

// SelectionReceiptReader observes a durable exact control receipt without
// calling the native mutation endpoint or inferring acceptance from state.
type SelectionReceiptReader interface {
 ReadSelectionReceipt(context.Context,SessionRef,string)(Certainty,error)
}

// FreshMessageReadiness optionally performs a read-only check before a host
// consumes a durable waiting message. Denial leaves the original input queued;
// the engine and primary run gate still authorize actual submission separately.
type FreshMessageReadiness interface {
 CheckFreshMessage(context.Context,SessionRef)error
}

// SettledTextRow is inert historical display text, not native context or a
// sequence of executable tool calls. No native IDs, attachments or grants.
type SettledTextRow struct { Role string `json:"role"`; Text string `json:"text"` }
type SettledText struct {
 Coverage string `json:"coverage"`
 Fingerprint string `json:"fingerprint"`
 Rows []SettledTextRow `json:"rows"`
}
const SettledRootTextCoverage = "settled_root_text_only"
const MaxSettledTextBytes = 256 << 10
// Native reader receives private, positively settled native user message IDs
// from the host reservation ledger. It must reject partial/unknown history.
type SettledTextReader interface {
 ReadSettledText(context.Context,SessionRef,[]string)([]SettledTextRow,error)
}
// Host controls the reservation fence, redaction, and fingerprint. An
// ordinary Snapshot or idle status cannot satisfy this port.
type SettledTextAdmission interface {
 ReadSettledHistory(context.Context,Engine,SessionRef)(SettledText,error)
}
