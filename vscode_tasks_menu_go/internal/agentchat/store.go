package agentchat

import (
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxSessionBytes = 4 << 20

const (
	maxSessionEvents = 128
	maxEventDetail   = 120
)

// SessionEvent is one durable transition marker. Detail is a short machine
// code (never prompt text, tool arguments or provider output).
type SessionEvent struct {
	Seq          uint64    `json:"seq"`
	At           time.Time `json:"at"`
	Kind         string    `json:"kind"`
	Status       string    `json:"status,omitempty"`
	CallID       string    `json:"call_id,omitempty"`
	Detail       string    `json:"detail,omitempty"`
	HistoryIndex int       `json:"history_index,omitempty"` // insertion point for durable activity in conversation transcript
}

// AppendEvent records a bounded transition. The journal is trimmed
// oldest-first so it cannot grow without limit.
func (x *Session) AppendEvent(kind, status, callID, detail string) {
	if kind == "" || len(kind) > 32 {
		return
	}
	if len(detail) > maxEventDetail {
		detail = detail[:maxEventDetail]
	}
	x.EventSeq++
	x.Events = append(x.Events, SessionEvent{
		Seq: x.EventSeq, At: time.Now().UTC(), Kind: kind,
		Status: status, CallID: callID, Detail: detail,
		HistoryIndex: len(x.History),
	})
	if len(x.Events) > maxSessionEvents {
		x.Events = append([]SessionEvent(nil), x.Events[len(x.Events)-maxSessionEvents:]...)
	}
}

// SessionSchemaVersion identifies the persisted session layout. Records
// written before this field existed decode as version 0 and are accepted as
// local sessions; mutating them upgrades the version explicitly.
const SessionSchemaVersion = 1

var (
	ErrNotFound       = errors.New("agent session not found")
	ErrStaleRevision  = errors.New("agent session revision mismatch")
	ErrInvalidSession = errors.New("invalid agent session")
	// A canonical journal name was atomically renamed but directory fsync
	// failed. It may already be committed. NEVER interpret this as proof the
	// transaction did not occur, or as permission to retry external egress.
	ErrJournalDurabilityUnknown = errors.New("agent journal commit durability is unconfirmed")
	// A deletion/garbage-collection unlink already happened, but its directory
	// metadata could not be synced. This never invalidates an already committed
	// canonical journal, nor proves that provider egress has not occurred.
	ErrCleanupDurabilityUnknown = errors.New("agent cleanup unlink durability is unconfirmed")
	// All Store instances in this daemon serialize journal mutation.
	// Multi-process writers must use a shared database/lock before deployment.
	agentJournalMu sync.Mutex
)

// ToolCallRecord is a durable, owner-bound execution intent. An absent or
// ambiguous run is never retried automatically. A call is identified by its
// provider call_id and the canonical transcript contains its exact arguments.
//
// The approval snapshot (arguments digest, Git HEAD/branch, worktree status
// digest and expiry) is authoritative server-side state. A model must never
// be able to supply or refresh it. PromptID/SelectedIndex/RunID bind the
// final native result to the exact queue item this call approved.
type ToolCallRecord struct {
	AgentRunID            string     `json:"agent_run_id,omitempty"` // provider-bound run, distinct from native Patch RunID
	CallID                string     `json:"call_id"`
	ModelTurnID           string     `json:"model_turn_id,omitempty"`
	Name                  string     `json:"name"`
	TextFallback          bool       `json:"text_fallback,omitempty"` // locally synthesized review item, not a provider tool call
	Status                string     `json:"status"`
	ArgumentsSHA256       string     `json:"arguments_sha256,omitempty"`
	QueuePath             string     `json:"queue_path,omitempty"`
	PackageSHA256         string     `json:"package_sha256,omitempty"`
	PackageSize           int64      `json:"package_size,omitempty"`
	PatchSessionID        string     `json:"patch_session_id,omitempty"`
	NativeStartedAt       *time.Time `json:"native_started_at,omitempty"`
	AutoRunOnce           bool       `json:"auto_run_once,omitempty"`
	SendAfterRetry        bool       `json:"send_after_retry,omitempty"`
	PromptID              string     `json:"prompt_id,omitempty"`
	SelectedIndex         int        `json:"selected_index,omitempty"`
	RunID                 string     `json:"run_id,omitempty"`
	ExpectedHead          string     `json:"expected_head,omitempty"`
	ExpectedBranch        string     `json:"expected_branch,omitempty"`
	WorkspaceStatusSHA256 string     `json:"workspace_status_sha256,omitempty"`
	GitIsRepo             bool       `json:"git_is_repo,omitempty"`
	ApprovalExpiresAt     *time.Time `json:"approval_expires_at,omitempty"`
	Result                string     `json:"result,omitempty"`
	// FeedbackSent records that an outgoing tool-result attempt was persisted
	// before egress. It is at-most-once intent, NOT proof the provider stored the
	// result (see FeedbackStatus).
	FeedbackSent bool `json:"feedback_sent,omitempty"`
	// FeedbackStatus distinguishes delivery evidence:
	// "" | "prepared" | "sending" | "acknowledged" | "failed" | "unknown".
	FeedbackStatus string `json:"feedback_status,omitempty"`
	// Previous manual executions are preserved when a user explicitly chooses
	// a fresh Patch retry. Never discard the old native run/receipt evidence.
	Attempts              []ToolAttemptRecord    `json:"attempts,omitempty"`
	ManualRetryOnly       bool                   `json:"manual_retry_only,omitempty"`
	FailedQueueRetirement *FailedQueueRetirement `json:"failed_queue_retirement,omitempty"`
}

// ToolAttemptRecord retains earlier execution attempts for audit. This is
// separate from the active, exact SHA-256 native Patch receipt.
type ToolAttemptRecord struct {
	Status                string                 `json:"status"`
	Result                string                 `json:"result,omitempty"`
	QueuePath             string                 `json:"queue_path,omitempty"`
	PackageSHA256         string                 `json:"package_sha256,omitempty"`
	PackageSize           int64                  `json:"package_size,omitempty"`
	PatchSessionID        string                 `json:"patch_session_id,omitempty"`
	NativeStartedAt       *time.Time             `json:"native_started_at,omitempty"`
	PromptID              string                 `json:"prompt_id,omitempty"`
	SelectedIndex         int                    `json:"selected_index,omitempty"`
	RunID                 string                 `json:"run_id,omitempty"`
	FailedQueueRetirement *FailedQueueRetirement `json:"failed_queue_retirement,omitempty"`
}

// FailedQueueRetirement is independent lifecycle metadata, never a change to
// an acknowledged tool result or evidence that source was restored.
type FailedQueueRetirement struct {
	Status        string    `json:"status"`
	RunID         string    `json:"run_id"`
	PackageSHA256 string    `json:"package_sha256"`
	Archive       string    `json:"archive,omitempty"`
	ObservedAt    time.Time `json:"observed_at"`
}

func validFailedQueueRetirement(r *FailedQueueRetirement, status, runID, sha string) bool {
	if r == nil {
		return true
	}
	digest, err := hex.DecodeString(sha)
	if status != "error" || runID == "" || err != nil || len(digest) != 32 || r.RunID != runID || r.PackageSHA256 != sha || r.ObservedAt.IsZero() {
		return false
	}
	switch r.Status {
	case "retired":
		return r.Archive == "patchs/ignore/agent-failed-"+sha+".zip"
	case "not_queued", "retained", "retirement_refused", "unknown":
		return r.Archive == ""
	default:
		return false
	}
}

// RetryMode is an explicit user preference: off, limited (five retries),
// or unlimited (until Stop/cancellation). No retry is implicit.
type RetryMode string

const (
	RetryOff       RetryMode = "off"
	RetryLimited   RetryMode = "limited"
	RetryUnlimited RetryMode = "unlimited"
)

// TokenUsage tracks confirmed model replies, not the size of retained chat
// history. Stateless replay therefore counts input on EACH request. Usage is
// provider-reported where available; otherwise it is an approximate fallback.
// Older sessions start tracking only after upgrading; no old usage is invented.
type TokenUsage struct {
	InputTokens       uint64 `json:"input_tokens"`
	OutputTokens      uint64 `json:"output_tokens"`
	Requests          uint64 `json:"requests"`
	EstimatedRequests uint64 `json:"estimated_requests,omitempty"`
}

// Session is persisted locally even when the provider offers server-side
// context. It never contains API keys. All mutations require owner/identity
// matching and revision compare-and-swap.
type Session struct {
	ID                 string      `json:"id"`
	Owner              string      `json:"owner"`
	Workspace          string      `json:"workspace"`
	ProjectID          string      `json:"project_id"`
	ProviderID         string      `json:"provider_id"`
	ModelID            string      `json:"model_id"`
	Mode               ContextMode `json:"mode"`
	AIPackFingerprint  string      `json:"ai_pack_fingerprint,omitempty"`
	PreviousResponseID string      `json:"previous_response_id,omitempty"`
	ConversationID     string      `json:"conversation_id,omitempty"`
	// ReasoningEffort is the per-session selection. Empty means "use the model
	// default". It must be one of the model's advertised efforts.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	// Owner-selected configuration for the next request, independent of active binding.
	NextSelection            *ProviderSelection            `json:"next_selection,omitempty"`
	ProviderSelectionHistory []ProviderSelectionCheckpoint `json:"provider_selection_history,omitempty"`
	RetryMode                RetryMode                     `json:"retry_mode,omitempty"`
	Title                    string                        `json:"title,omitempty"`
	Sharing *ConversationSharing `json:"sharing,omitempty"`
	SharedOrigin *ConversationShareOrigin `json:"shared_origin,omitempty"`
	Archived                 bool                          `json:"archived,omitempty"`
	Target                   string                        `json:"target,omitempty"` // "" or "local"; remote targets are not enabled
	SchemaVersion            int                           `json:"schema_version,omitempty"`
	// Durable idempotency for the last model turn: a retried browser request
	// with the same key replays the recorded outcome instead of contacting the
	// provider (or executing a tool) twice.
	LastRequestKey      string `json:"last_request_key,omitempty"`
	LastRequestSHA      string `json:"last_request_sha,omitempty"`
	LastRequestCode     int    `json:"last_request_code,omitempty"`
	LastRequestResponse string `json:"last_request_response,omitempty"`
	// AutoFeedback is an explicit per-session opt-in to deliver each verified
	// native result to the provider without a click, valid until
	// AutoFeedbackUntil. It never implies tool execution or patch approval.
	// Events is a bounded, append-only journal used to resync a reconnected
	// browser. It records state transitions, not prompt or result content.
	Events   []SessionEvent `json:"events,omitempty"`
	EventSeq uint64         `json:"event_seq,omitempty"`
	// CollectionGuard is additive, bounded advisory metadata in the same CAS
	// journal. Keep unknown versions opaque so legacy history remains readable.
	CollectionGuard json.RawMessage `json:"collection_guard,omitempty"`
	AutoFeedback    bool            `json:"auto_feedback,omitempty"`
	// Long-lived per-conversation provider-sharing opt-in via Automation.
	// Legacy 30-minute grants still use AutoFeedbackUntil.
	AutoFeedbackPersistent bool `json:"auto_feedback_persistent,omitempty"`
	AutoPatch              bool `json:"auto_patch,omitempty"`
	// Explicit independent local command consent. Old sessions default false.
	AutoExecuteCollection bool `json:"auto_execute_collection,omitempty"`
	// Owner-only permission to propose manually reviewed commands, never auto-execution.
	CommandRequestEnabled bool `json:"command_request_enabled,omitempty"`
	CollectApprovalRevision uint64 `json:"collect_approval_revision,omitempty"`
	StandingCollectAll bool `json:"standing_collect_all,omitempty"`
	CollectCommandApprovals []CollectCommandRule `json:"collect_command_approvals,omitempty"`
	// Nil preserves automatic read-only Collection for existing sessions.
	AutoCollection *bool `json:"auto_collection,omitempty"`
	// Owner-only opt-out for native source masking. Nil is safe default ON.
	MaskSensitiveData *bool `json:"mask_sensitive_data,omitempty"`
	// Local-owner opt-in for unfinished conversations without a Task plan.
	AutoContinueText bool `json:"auto_continue_text,omitempty"`
	// Independent owner preferences generation; does not invalidate an admitted turn CAS.
	AutomationRevision uint64 `json:"automation_revision,omitempty"`
	// Only explicit owner preference writes may change feedback after opt-in.
	FeedbackPreferenceRevision uint64 `json:"feedback_preference_revision,omitempty"`
	// Only an explicit owner Automation write changes this preference.
	ContinuePreferenceRevision uint64                       `json:"continue_preference_revision,omitempty"`
	ContinueResetRevision      uint64                       `json:"continue_reset_revision,omitempty"`
	AutoFeedbackUntil          *time.Time                   `json:"auto_feedback_until,omitempty"`
	Status                     string                       `json:"status"`
	TokenUsage                 TokenUsage                   `json:"token_usage,omitempty"`
	ProviderRun                *ProviderRun                 `json:"provider_run,omitempty"`
	CollectionResumeHistory    []CollectionResumeCheckpoint `json:"collection_resume_history,omitempty"`
	// TurnBinding pins the active turn's provider admission; nil when idle.
	TurnBinding *TurnBinding `json:"turn_binding,omitempty"`
	// PendingUserTurn holds the next user message while a turn is still active.
	PendingUserTurn       *PendingUserTurn     `json:"pending_user_turn,omitempty"`
	TaskPlan              *TaskPlan            `json:"task_plan,omitempty"`
	Continuation          *TurnContinuation    `json:"continuation,omitempty"`
	TaskPlanSegments      []TaskPlanSegmentRef `json:"task_plan_segments,omitempty"`
	History               []HistoryItem        `json:"history"`
	HistoryArchiveParts   uint64               `json:"history_archive_parts,omitempty"`
	ArchivedHistoryItems  uint64               `json:"archived_history_items,omitempty"`
	ToolCalls             []ToolCallRecord     `json:"tool_calls,omitempty"`
	PatchArchiveParts     uint64               `json:"patch_archive_parts,omitempty"`
	ArchivedPatchCalls    uint64               `json:"archived_patch_calls,omitempty"`
	PatchArchiveSummaries []string             `json:"patch_archive_summaries,omitempty"`
	Revision              uint64               `json:"revision"`
	CreatedAt             time.Time            `json:"created_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
}

func NewSession(owner, workspace, projectID, providerID, modelID string, mode ContextMode) (Session, error) {
	if owner == "" || len(owner) > 256 || workspace == "" || len(workspace) > 4096 || projectID == "" || len(projectID) > 128 || providerID == "" || len(providerID) > 128 || modelID == "" || len(modelID) > 128 {
		return Session{}, ErrInvalidSession
	}
	if mode != Stateless && mode != PreviousResponse && mode != Conversation {
		return Session{}, ErrInvalidSession
	}
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return Session{}, err
	}
	now := time.Now().UTC()
	return Session{
		ID: hex.EncodeToString(bytes[:]), Owner: owner, Workspace: filepath.Clean(workspace),
		ProjectID: projectID, ProviderID: providerID, ModelID: modelID, Mode: mode,
		Target: "local", SchemaVersion: SessionSchemaVersion,
		Status: "created", History: []HistoryItem{}, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// Store keeps canonical session history outside the project source tree.
type Store struct {
	dir       string
	scoped    bool
	workspace string
	projectID string
	// Test-only fault injection. Production stores always leave this nil.
	// It runs after an immutable-page status edit commits the authoritative
	// journal but before post-commit cleanup, while withLock is still held.
	afterSegmentStatusJournalCommit func()
	// Test-only failure injection for the directory-fsync boundaries. Clients
	// and provider requests never select the sync implementation.
	syncDirectoryOverride func() error
	// Test-only filesystem admission probe. Production uses kernel statfs.
	// Never configurable by client, provider or workspace files.
	filesystemCheckOverride func(dir string) error
}

func NewStore(dir string) (*Store, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil, errors.New("absolute private state directory required")
	}
	return &Store{dir: filepath.Clean(dir)}, nil
}

// NewProjectStore restricts reads and writes to one authoritative workspace and project.
// An empty project ID represents an as-yet uninitialised project and matches no sessions.
func NewProjectStore(dir, workspace, projectID string) (*Store, error) {
	if workspace == "" || !filepath.IsAbs(workspace) {
		return nil, errors.New("absolute workspace required")
	}
	store, err := NewStore(dir)
	if err != nil {
		return nil, err
	}
	store.scoped = true
	store.workspace = filepath.Clean(workspace)
	store.projectID = projectID
	return store, nil
}

func (s *Store) matchesProject(x Session) bool {
	return !s.scoped || (s.projectID != "" && x.ProjectID == s.projectID && filepath.Clean(x.Workspace) == s.workspace)
}
func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
func (s *Store) ensureDir() error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(s.dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return errors.New("unsafe agent session storage directory")
	}
	// This runs BEFORE every Store.withLock read or write, including egress
	// admission, immutable segment mutation and startup orphan recovery.
	// Local flock alone is NOT a distributed filesystem protocol.
	if s.filesystemCheckOverride != nil {
		return s.filesystemCheckOverride(s.dir)
	}
	return validateAgentStateFilesystem(s.dir)
}
func (s *Store) file(id string) string { return filepath.Join(s.dir, id+".json") }

// syncDirectory is needed for POSIX persistence of atomic rename directory
// entries. It is distinct from the fsync of file contents and MUST run
// before the first network byte whenever the journal marks SENDING.
func (s *Store) syncDirectory() error {
	if s.syncDirectoryOverride != nil {
		return s.syncDirectoryOverride()
	}
	return syncAgentDirectory(s.dir)
}

// withLock serializes journal mutation both inside this daemon (Go mutex) and
// across TaskDeck processes sharing the same private state directory (OS
// advisory lock). The process mutex is always taken first to keep a single
// lock order and avoid self-deadlock.
func (s *Store) withLock(fn func() error) error {
	if err := s.ensureDir(); err != nil {
		return err
	}
	agentJournalMu.Lock()
	defer agentJournalMu.Unlock()
	unlock, err := lockStoreDir(s.dir)
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// Static field labels only; never include the provider's text or identifiers.
type sessionFieldError struct{ field string }

func (e sessionFieldError) Error() string    { return "invalid agent session: " + e.field }
func (e sessionFieldError) Unwrap() error    { return ErrInvalidSession }
func invalidSessionField(field string) error { return sessionFieldError{field: field} }

func validateSession(x Session) error {
 if x.CollectApprovalRevision>x.AutomationRevision||!ValidCollectCommandRules(x.CollectCommandApprovals)||x.StandingCollectAll&&!x.AutoExecuteCollection||
  x.StandingCollectAll&&len(x.CollectCommandApprovals)>0||
  (x.StandingCollectAll||len(x.CollectCommandApprovals)>0)&&x.Owner!="local"{return invalidSessionField("collect_command_approvals")}
	if !validProviderRun(x.ProviderRun) {
		return invalidSessionField("provider_run")
	}
	if !ValidTurnBinding(x.TurnBinding) || !ValidPendingUserTurn(x.PendingUserTurn) || !validProviderSelection(x.NextSelection) || len(x.ProviderSelectionHistory) > maxProviderSelectionCheckpoints {
		return ErrInvalidSession
	}
	if x.TokenUsage.EstimatedRequests > x.TokenUsage.Requests ||
		x.TokenUsage.Requests > 1000000000 ||
		x.TokenUsage.InputTokens > 100000000000000 ||
		x.TokenUsage.OutputTokens > 100000000000000 {
		return ErrInvalidSession
	}
	if err := ValidateTaskPlan(x.TaskPlan); err != nil {
		return err
	}
	if !ValidTurnContinuation(x.Continuation) {
		return invalidSessionField("turn_continuation")
	}
	if x.RetryMode != "" && x.RetryMode != RetryOff &&
		x.RetryMode != RetryLimited && x.RetryMode != RetryUnlimited {
		return ErrInvalidSession
	}
	for _, call := range x.ToolCalls {
		if len(call.Attempts) > 8 || !validFailedQueueRetirement(call.FailedQueueRetirement, call.Status, call.RunID, call.PackageSHA256) {
			return ErrInvalidSession
		}
		for _, attempt := range call.Attempts {
			if !validFailedQueueRetirement(attempt.FailedQueueRetirement, attempt.Status, attempt.RunID, attempt.PackageSHA256) {
				return ErrInvalidSession
			}
		}
	}

	if !validID(x.ID) || x.Owner == "" || len(x.Owner) > 256 || x.Workspace == "" || x.ProjectID == "" || x.ProviderID == "" || x.ModelID == "" {
		return ErrInvalidSession
	}
	if x.Mode != Stateless && x.Mode != PreviousResponse && x.Mode != Conversation {
		return ErrInvalidSession
	}
	if x.Status == "" || len(x.Status) > 64 {
		return invalidSessionField("status")
	}
	if len(x.History) > maxItems {
		return invalidSessionField("history_item_limit")
	}
	// Canonical replay integrity: no orphan tool output, no duplicate call ID.
	seenCallIDs := make(map[string]bool, len(x.History))
	completed := make(map[string]bool, len(x.History))
	for _, item := range x.History {
		if err := validHistoryItem(item); err != nil {
			return err
		}
		switch item.Type {
		case "function_call":
			if seenCallIDs[item.CallID] {
				return invalidSessionField("duplicate_history_call_id")
			}
			seenCallIDs[item.CallID] = true
		case "function_call_output":
			if !seenCallIDs[item.CallID] || completed[item.CallID] {
				return invalidSessionField("orphan_or_duplicate_tool_output")
			}
			completed[item.CallID] = true
		}
	}
	if !validCollectionResumeHistory(x.CollectionResumeHistory) {
		return invalidSessionField("collection_resume_history")
	}
	if len(x.ToolCalls) > 32 {
		return invalidSessionField("tool_record_limit")
	}
	if len(x.PatchArchiveSummaries) > 24 {
		return ErrInvalidSession
	}
	for _, summary := range x.PatchArchiveSummaries {
		if len(summary) > 220 {
			return ErrInvalidSession
		}
	}
	seenCalls := make(map[string]bool, len(x.ToolCalls))
	for _, call := range x.ToolCalls {
		resultLimit := 4096
		// Only canonical completed owner questionnaires may carry long results.
		if call.Name == AskUserToolName && call.Status == "done" { resultLimit = MaxAskUserResultBytes }
		if call.Name == commandrequest.ToolName && call.Status == "done" { resultLimit = commandrequest.MaxSubmissionBytes }
		if call.CallID == "" || len(call.CallID) > 256 || call.Name == "" || len(call.Name) > 128 || seenCalls[call.CallID] || len(call.QueuePath) > 512 || len(call.PackageSHA256) > 64 || call.PackageSize < 0 || call.PackageSize > 2<<20 || len(call.PatchSessionID) > 256 || len(call.Result) > resultLimit {
			return ErrInvalidSession
		}
		// Non-Patch functions are NEVER executable: only a permanently
		// rejected protocol feedback record can be persisted. Any native
		// queue, approval, execution or retry fields invalidate the session.
		if call.Name == AskUserToolName && call.Status != "rejected" {
			if !ValidAskUserRecord(call, x.History) {
				return invalidSessionField("ask_user_record")
			}
		} else if call.Name == commandrequest.ToolName && call.Status != "rejected" {
			if !ValidCommandRequestRecord(call,x.History){return invalidSessionField("command_request_record")}
		} else if call.Name == AutomationPermissionToolName && call.Status != "rejected" {
			if !ValidAutomationPermissionRecord(call,x.History){return invalidSessionField("automation_permission_record")}
		} else if call.Name == agentdb.PermissionTool && call.Status != "rejected" {
			if !ValidDatabasePermissionRecord(call,x.History){return invalidSessionField("database_permission_record")}
		} else if call.Name != "taskdeck_submit_patch" && !(call.Name==uce.ToolName&&call.Status!="rejected") {
			var feedback struct {
				Status        string `json:"status"`
				ReasonCode    string `json:"reason_code"`
				PatchQueued   bool   `json:"patch_queued"`
				PatchExecuted bool   `json:"patch_executed"`
			}
			uceCall := call.Name == uce.ToolName
			if json.Unmarshal([]byte(call.Result), &feedback)!=nil{return invalidSessionField("rejected_tool_feedback")}
			reasonOK := feedback.ReasonCode == "UNSUPPORTED_TOOL" || feedback.ReasonCode == "MULTIPLE_TOOL_CALLS" ||
				(uceCall && (feedback.ReasonCode == "UCE_INVALID" || feedback.ReasonCode == "INVALID_PATCH_ARGUMENTS"))
			if call.Status != "rejected" || call.TextFallback ||
				call.QueuePath != "" || call.PackageSHA256 != "" || call.PackageSize != 0 ||
				call.PatchSessionID != "" || call.NativeStartedAt != nil || call.AutoRunOnce ||
				call.SendAfterRetry || call.PromptID != "" || call.SelectedIndex != 0 || call.RunID != "" ||
				call.ExpectedHead != "" || call.ExpectedBranch != "" ||
				call.WorkspaceStatusSHA256 != "" || call.GitIsRepo ||
				call.ApprovalExpiresAt != nil || call.ManualRetryOnly || len(call.Attempts) != 0 || call.FailedQueueRetirement != nil ||
				feedback.Status != "REJECTED" || feedback.PatchQueued || feedback.PatchExecuted || !reasonOK {
				return ErrInvalidSession
			}
		}
		seenCalls[call.CallID] = true
		switch call.Status {
		case "pending", "rejected", "queuing", "queued", "dispatching", "running", "done", "error", "unknown":
		default:
			return ErrInvalidSession
		}
		if call.Status == "queued" && call.QueuePath == "" {
			return ErrInvalidSession
		}
		if len(call.AgentRunID) > 256 || len(call.ModelTurnID) > 256 || len(call.ArgumentsSHA256) > 64 || len(call.ExpectedHead) > 64 ||
			len(call.ExpectedBranch) > 256 || len(call.WorkspaceStatusSHA256) > 64 || len(call.PromptID) > 256 ||
			len(call.RunID) > 256 || call.SelectedIndex < 0 || call.SelectedIndex > maxItems {
			return ErrInvalidSession
		}
		if call.PackageSHA256 != "" && len(call.PackageSHA256) != 64 {
			return ErrInvalidSession
		}
		if call.PackageSHA256 != "" && call.PackageSize == 0 {
			return ErrInvalidSession
		}
		if call.ArgumentsSHA256 != "" && len(call.ArgumentsSHA256) != 64 {
			return ErrInvalidSession
		}
		if call.FeedbackSent && call.Result == "" {
			return ErrInvalidSession
		}
		switch call.FeedbackStatus {
		case "", "prepared", "sending", "acknowledged", "failed", "unknown":
		default:
			return ErrInvalidSession
		}
		if call.FeedbackStatus == "acknowledged" && !call.FeedbackSent {
			return ErrInvalidSession
		}
		found := false
		for _, item := range x.History {
			if item.Type!="function_call"||item.CallID!=call.CallID{continue}
			if item.Name==uce.ToolName&&(call.Name=="taskdeck_submit_patch"||(call.Name==uce.ToolName&&call.Status!="rejected")){
				if !toolRecordHistorySourceMatches(call,item){return invalidSessionField("uce_tool_argument_binding")}
				found=true;break
			}
			if item.Name == call.Name {
				found = true
				break
			}
		}
		if !found {
			return invalidSessionField("tool_record_source_missing")
		}
	}
	if len(x.PreviousResponseID) > 256 || len(x.ConversationID) > 256 || len(x.AIPackFingerprint) > 128 {
		return ErrInvalidSession
	}
	if len(x.Title) > 120 {
		return ErrInvalidSession
	}
	if len(x.Events) > maxSessionEvents {
		return ErrInvalidSession
	}
	var lastSeq uint64
	for _, ev := range x.Events {
		if ev.Seq <= lastSeq || len(ev.Kind) == 0 || len(ev.Kind) > 32 || len(ev.Detail) > maxEventDetail {
			return ErrInvalidSession
		}
		lastSeq = ev.Seq
	}
	if x.EventSeq < lastSeq {
		return ErrInvalidSession
	}
	if len(x.LastRequestKey) > 128 || len(x.LastRequestResponse) > 32<<10 {
		return ErrInvalidSession
	}
	if x.LastRequestSHA != "" && len(x.LastRequestSHA) != 64 {
		return ErrInvalidSession
	}
	if x.LastRequestKey == "" && (x.LastRequestSHA != "" || x.LastRequestResponse != "" || x.LastRequestCode != 0) {
		return ErrInvalidSession
	}
	if x.LastRequestCode != 0 && (x.LastRequestCode < 200 || x.LastRequestCode > 599) {
		return ErrInvalidSession
	}
	if len(x.ReasoningEffort) > 16 {
		return ErrInvalidSession
	}
	switch x.ReasoningEffort {
	case "", "none", "minimal", "low", "medium", "high", "xhigh", "max":
	default:
		return ErrInvalidSession
	}
	if x.Target != "" && x.Target != "local" {
		return ErrInvalidSession
	}
	if x.SchemaVersion < 0 || x.SchemaVersion > SessionSchemaVersion {
		return ErrInvalidSession
	}
	return nil
}
func (s *Store) readSessionManifestLocked(id string) (Session, error) {
	if !validID(id) {
		return Session{}, ErrNotFound
	}
	info, err := os.Lstat(s.file(id))
	if os.IsNotExist(err) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > maxSessionBytes {
		return Session{}, errors.New("unsafe agent session file")
	}
	raw, err := os.ReadFile(s.file(id))
	if err != nil {
		return Session{}, err
	}
	var x Session
	if err = json.Unmarshal(raw, &x); err != nil {
		return Session{}, err
	}
	if x.ID != id {
		return Session{}, ErrInvalidSession
	}
	// Pre-versioned records are local-only; do not invent a remote or
	// differently-scoped target for them.
	if x.SchemaVersion == 0 {
		x.SchemaVersion = SessionSchemaVersion
		if x.Target == "" {
			x.Target = "local"
		}
	}
	return x, nil
}
func (s *Store) readLocked(id string) (Session, error) {
	x, err := s.readSessionManifestLocked(id)
	if err != nil {
		return Session{}, err
	}
	if err = s.loadTaskPlanSegments(&x); err != nil {
		return Session{}, err
	}
	if err = validateSession(x); err != nil {
		return Session{}, err
	}
	return x, nil
}

func (s *Store) Get(id, owner string) (Session, error) {
	var out Session
	err := s.withLock(func() error {
		x, e := s.readLocked(id)
		if e != nil {
			return e
		}
		if x.Owner != owner || !s.matchesProject(x) {
			return ErrNotFound
		}
		out = x
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	return out, nil
}

// Save creates a new session when expectedRevision == 0; otherwise it requires
// an exact match to prevent stale model responses overwriting another turn.
func (s *Store) Save(x Session, expectedRevision uint64) (Session, error) {
	return s.saveSession(x, expectedRevision)
}

// saveSession retains the common journal CAS and durability path for admission.
func (s *Store) saveSession(x Session, expectedRevision uint64) (Session, error) {
	var saved Session
	err := s.withLock(func() error {
		var err error
		saved, err = s.saveSessionLocked(x, expectedRevision)
		return err
	})
	return saved, err
}

// preservesPendingUserTurn applies the generic journal save invariant.
// A future atomic admission path must not bypass this without its own checks.
func preservesPendingUserTurn(existing, candidate *PendingUserTurn) bool {
	return existing == nil || (candidate != nil && *existing == *candidate)
}

// saveSessionLocked requires the store lock; callers must preserve all CAS and
// owner checks below when composing a larger atomic admission transaction.
func (s *Store) saveSessionLocked(x Session, expectedRevision uint64) (Session, error) {
	return s.saveSessionWithAdmissionLocked(x, expectedRevision, "", nil, "")
}

// admitPendingUserTurn commits a staged payload and pending removal under the
// same store lock. The caller must independently authorize provider egress;
// this primitive does not initiate dispatch.
// AdmitPendingUserTurn atomically stages an authorized payload and commits its
// pending-to-PREPARED journal transition. The caller must independently check
// provider configuration, credentials, and authorization before egress. This
// operation does not send a provider request.
func (s *Store) AdmitPendingUserTurn(x Session, owner string, expectedRevision uint64, payload []byte) (Session, error) {
	return s.admitPendingUserTurn(x, owner, expectedRevision, payload)
}

func (s *Store) admitPendingUserTurn(x Session, owner string, expectedRevision uint64, payload []byte) (Session, error) {
	if owner == "" {
		return Session{}, ErrInvalidSession
	}
	var saved Session
	err := s.withLock(func() error {
		var err error
		saved, err = s.saveSessionWithAdmissionLocked(x, expectedRevision, owner, payload, "")
		return err
	})
	return saved, err
}

// AdmitNewUserMessage is an owner-scoped CAS for an authorized, staged new
// Legacy request. Generic Save still cannot change provider or model.
func (s *Store) AdmitNewUserMessage(x Session, owner string, expectedRevision uint64) (Session, error) {
	if owner == "" {
		return Session{}, ErrInvalidSession
	}
	var saved Session
	err := s.withLock(func() error {
		var err error
		saved, err = s.saveSessionWithAdmissionLocked(x, expectedRevision, "", nil, owner)
		return err
	})
	return saved, err
}

func validNewUserMessageAdmission(old, next Session, owner string) bool {
	if old.Owner != owner || next.Owner != owner || old.Archived || next.Archived ||
		old.PendingUserTurn != nil || next.PendingUserTurn != nil || next.Status != "requesting_ai" ||
		next.ProviderRun == nil || next.ProviderRun.Kind != "message" || next.ProviderRun.Phase != "prepared" ||
		next.TurnBinding == nil || !ValidTurnBinding(next.TurnBinding) ||
		next.TurnBinding.ProviderID != next.ProviderID || next.TurnBinding.ModelID != next.ModelID ||
		next.TurnBinding.TurnID != next.ProviderRun.ID || next.TurnBinding.AttemptID != next.ProviderRun.ID ||
		next.TurnBinding.PayloadDigest != next.ProviderRun.PayloadSHA256 ||
		len(next.History) == 0 || next.History[len(next.History)-1].Type != "user" {
		return false
	}
	switch old.Status {
	case "created", "ready", "completed", "failed", "cancelled", "tool_rejected":
	default:
		return false
	}
	if old.ProviderRun != nil && (old.ProviderRun.ID == next.ProviderRun.ID ||
		old.ProviderRun.Phase == "prepared" || old.ProviderRun.Phase == "sending") {
		return false
	}
	if next.ProviderRun.CollectionAutoResume {
		if old.Status!="failed" || old.ProviderRun==nil || old.ProviderRun.Kind!="collection" ||
			(old.ProviderRun.Phase!="unknown"&&old.ProviderRun.Phase!="acknowledged") ||
			!CollectionAutoResumeConsent(old) || old.ProviderID!=next.ProviderID || old.ModelID!=next.ModelID ||
			old.ProviderRun.ProviderFingerprint!=next.ProviderRun.ProviderFingerprint || next.TurnBinding.ContextMode!=Stateless {
			return false
		}
	}
	if old.ProviderID != next.ProviderID || old.ModelID != next.ModelID {
		if next.TurnBinding.ContextMode != Stateless || next.PreviousResponseID != "" || next.ConversationID != "" {
			return false
		}
	}
	return true
}

func (s *Store) saveSessionWithAdmissionLocked(x Session, expectedRevision uint64, owner string, payload []byte, messageOwner string, selectedAdmission ...bool) (Session, error) {
	var saved Session
	err := func() error {
		// A long-running Collection session can temporarily exceed the active
		// history budget. Archive old completed reads before validating it.
		// Other fields are still validated after the archival transformation.
		if len(x.History) <= maxItems && len(x.ToolCalls) <= 32 {
			if err := validateSession(x); err != nil {
				return err
			}
		}
		if !s.matchesProject(x) {
			return invalidSessionField("project_binding")
		}
		existing, e := s.readLocked(x.ID)
		if errors.Is(e, ErrNotFound) {
			if expectedRevision != 0 {
				return ErrStaleRevision
			}
		} else if e != nil {
			return e
		} else {
			if existing.Revision != expectedRevision {
				return ErrStaleRevision
			}
			// Display title is independent metadata. An active provider/native
			// turn may be holding a pre-rename snapshot; preserve the latest
			// persisted title so that its next valid journal CAS cannot undo
			// an owner rename. Renaming never changes the turn revision.
			x.Title = existing.Title
			x.Sharing = existing.Sharing
			x.SharedOrigin = existing.SharedOrigin
			x.RefreshAutomation(existing)
			// Only UpdateAutomation can change the explicit CER preference.
			x.CommandRequestEnabled = existing.CommandRequestEnabled
			if existing.CollectApprovalRevision!=0&&x.CollectApprovalRevision<=existing.CollectApprovalRevision{
    x.CollectApprovalRevision=existing.CollectApprovalRevision
    x.AutoExecuteCollection=existing.AutoExecuteCollection
    x.StandingCollectAll=existing.StandingCollectAll
    x.CollectCommandApprovals=existing.CollectCommandApprovals
   }
			x.NextSelection = existing.NextSelection
			x.ProviderSelectionHistory = existing.ProviderSelectionHistory
			// Preserve explicit ON and OFF even in same-generation journal
			// projections. ContinueResetRevision also identifies old opt-ins.
			// Legacy ON sessions without a marker retain their saved grant.
			if existing.ContinuePreferenceRevision != 0 || existing.ContinueResetRevision != 0 || existing.AutoContinueText {
				x.AutoContinueText = existing.AutoContinueText
				x.ContinuePreferenceRevision = existing.ContinuePreferenceRevision
			}
			// Protect the persisted grant (and explicit revocation) even from a
			// journal projection carrying the same automation generation. Older
			// persistent grants have no dedicated preference marker yet.
			if existing.FeedbackPreferenceRevision != 0 || existing.AutoFeedbackPersistent {
				x.AutoFeedback = existing.AutoFeedback
				x.AutoFeedbackPersistent = existing.AutoFeedbackPersistent
				x.AutoFeedbackUntil = existing.AutoFeedbackUntil
				x.FeedbackPreferenceRevision = existing.FeedbackPreferenceRevision
			}
			if existing.Owner != x.Owner || existing.Workspace != x.Workspace || existing.ProjectID != x.ProjectID || ((existing.ProviderID != x.ProviderID || existing.ModelID != x.ModelID) && messageOwner == "" && len(selectedAdmission) == 0) || existing.Mode != x.Mode || !existing.CreatedAt.Equal(x.CreatedAt) ||
				x.HistoryArchiveParts != existing.HistoryArchiveParts || x.ArchivedHistoryItems != existing.ArchivedHistoryItems ||
				x.PatchArchiveParts != existing.PatchArchiveParts || x.ArchivedPatchCalls != existing.ArchivedPatchCalls {
				return invalidSessionField("immutable_session_binding")
			}
		}
		if len(selectedAdmission) > 0 {
			if e != nil || !validSelectedProviderAdmission(existing, x) {
				return ErrInvalidSession
			}
			if err := s.retainProviderSelectionCheckpoint(&x, existing); err != nil {
				return err
			}
		}
		if messageOwner != "" && (e != nil || !validNewUserMessageAdmission(existing, x, messageOwner)) {
			return ErrInvalidSession
		}
		// Generic Save must not discard or replace a queued message before an
		// atomic owner-scoped pending-to-PREPARED handoff exists.
		if owner != "" {
			if e != nil || !s.matchesProject(existing) || !pendingAdmissionCandidateMatches(existing, x, owner, expectedRevision, payload) {
				return ErrInvalidSession
			}
			// A crash before the journal rename leaves only an unreferenced
			// sidecar; a committed PREPARED journal always has staged bytes.
			if err := s.stageProviderPayloadLocked(x, payload); err != nil {
				return err
			}
		} else if e == nil && !preservesPendingUserTurn(existing.PendingUserTurn, x.PendingUserTurn) {
			return invalidSessionField("pending_user_turn_binding")
		}
		// Every PREPARED journal save must still reference the exact staged
		// bytes, including updates that retain the same provider run ID.
		if x.ProviderRun != nil && x.ProviderRun.Phase == "prepared" {
			fi, err := os.Lstat(s.providerRunFile(x.ID))
			if err != nil {
				return err
			}
			if !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > 2*maxProviderRunPayload {
				return ErrInvalidSession
			}
			raw, err := os.ReadFile(s.providerRunFile(x.ID))
			if err != nil {
				return err
			}
			var record providerPayloadRecord
			if json.Unmarshal(raw, &record) != nil || record.Version != 1 ||
				record.RunID != x.ProviderRun.ID || record.SHA256 != x.ProviderRun.PayloadSHA256 ||
				len(record.Payload) == 0 || len(record.Payload) > maxProviderRunPayload ||
				ProviderPayloadDigest(record.Payload) != record.SHA256 {
				return ErrInvalidSession
			}
		}
		if e == nil {
			// Guard metadata follows the same CAS as actual Patch ledger
			// transitions. Never drop an opaque future guard in a normal save.
			if len(existing.CollectionGuard) > 0 {
				if _, ok := existing.ReadCollectionGuard(); !ok || len(x.CollectionGuard) == 0 {
					x.CollectionGuard = existing.CollectionGuard
				}
			}
			if err := s.retainCollectionResumeCheckpoint(&x, existing); err != nil {
				return err
			}
			s.reconcileCollectionGuardAttempts(&x, existing)
			x.recordCollectionGuardPatchTransitions(existing)
		}
		// Hydrate only pre-bind immutable archive parts, under this same CAS.
		s.hydrateCollectionGuardArchiveLocked(&x)
		if err := s.archivePatchHistory(&x); err != nil {
			return err
		}
		if err := s.archiveCollectionHistory(&x); err != nil {
			return err
		}
		if err := validateSession(x); err != nil {
			return err
		}
		// Immutable plan parts must be durable BEFORE the referencing session
		// journal is atomically renamed. CAS and owner checks are complete.
		var old *Session
		if e == nil {
			old = &existing
		}
		if err := s.stageTaskPlanSegments(&x, old, expectedRevision+1); err != nil {
			return err
		}
		x.Revision = expectedRevision + 1
		x.UpdatedAt = time.Now().UTC()
		// Persist the compact manifest, never duplicate segment-backed steps.
		onDisk := x
		if len(x.TaskPlanSegments) > 0 {
			planMeta := *x.TaskPlan
			planMeta.Steps = nil
			onDisk.TaskPlan = &planMeta
		}
		raw, e := json.Marshal(onDisk)
		if e != nil {
			return e
		}
		if len(raw) > maxSessionBytes {
			return ErrSessionSizeLimit
		}
		temp, e := os.CreateTemp(s.dir, ".agent-session-*")
		if e != nil {
			return e
		}
		defer os.Remove(temp.Name())
		if e = temp.Chmod(0600); e != nil {
			temp.Close()
			return e
		}
		if _, e = temp.Write(raw); e != nil {
			temp.Close()
			return e
		}
		if e = temp.Sync(); e != nil {
			temp.Close()
			return e
		}
		if e = temp.Close(); e != nil {
			return e
		}
		// Archive / immutable page renames are staged first. Flush their
		// directory entries before the canonical journal can reference them.
		// A crash cannot leave a committed manifest referencing missing
		// pages solely because the directory rename was not yet durable.
		if e = s.syncDirectory(); e != nil {
			return e
		}
		if e = os.Rename(temp.Name(), s.file(x.ID)); e != nil {
			return e
		}
		// The journal's canonical name is the commit point. A failed fsync
		// AFTER rename is ambiguous; the caller must re-read authoritative
		// state and MUST NOT infer an unsent provider request.
		if e = s.syncDirectory(); e != nil {
			return fmt.Errorf("%w: %v", ErrJournalDurabilityUnknown, e)
		}
		// Do not fail or accidentally repeat a provider/native operation if
		// this derived handoff write fails after the canonical commit.
		// Handoff() can regenerate it from the journal on demand.
		_ = s.writeHandoffLocked(x)
		// Remove only old parts no longer referenced by the committed
		// journal. A crash may leave unreferenced new parts, never lost data.
		if e == nil {
			s.cleanupTaskPlanSegments(existing.TaskPlanSegments, x.TaskPlanSegments, x.ID)
		}
		saved = x
		return nil
	}()
	if err != nil {
		return Session{}, err
	}
	return saved, nil
}

// Rename updates only the display title, independently from an executing
// model turn. It holds the same cross-process journal lock as Save but does
// NOT advance the turn revision or touch history, tools, provider run, or
// approvals. Save preserves this latest title during any later in-flight
// model write. Never use Save for this metadata-only operation.
func (s *Store) Rename(id, owner, title string, observedRevision uint64) (Session, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 120 {
		return Session{}, ErrInvalidSession
	}
	var updated Session
	err := s.withLock(func() error {
		x, e := s.readLocked(id)
		if e != nil {
			return e
		}
		if x.Owner != owner || !s.matchesProject(x) {
			return ErrNotFound
		}
		// A revision that is already older is normal while the Agent works;
		// a future revision is impossible and must not be accepted as metadata.
		if observedRevision > x.Revision {
			return ErrStaleRevision
		}
		if x.Title == title {
			updated = x
			return nil
		}
		x.Title = title
		if err := validateSession(x); err != nil {
			return err
		}
		if err := s.writeSessionMetadataLocked(x); err != nil {
			return err
		}
		updated = x
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	return updated, nil
}

// HasUnresolvedWork identifies native work that would lose its ownership
// journal if deleted. Finished Patch calls may still have feedback pending:
// deleting that completed work is allowed, without re-running or delivering.
func HasUnresolvedWork(x Session) bool {
	if CommandRequestAwaitingOwner(x){return true}
	if x.Status == "requesting_ai" || x.Status == "tool_queuing" {
		return true
	}
	for _, call := range x.ToolCalls {
		switch call.Status {
		case "pending", "queuing", "queued", "dispatching", "running", "unknown":
			return true
		}
	}
	return false
}

// Delete is owner/project scoped and revision-fenced. Never delete a journal
// with an unresolved native Patch or live provider turn: those outcomes must
// remain recoverable until they reach a verified final state.
func (s *Store) Delete(id, owner string, expectedRevision uint64) error {
	return s.withLock(func() error {
		x, err := s.readLocked(id)
		if err != nil {
			return err
		}
		if x.Owner != owner || !s.matchesProject(x) {
			return ErrNotFound
		}
		if x.Revision != expectedRevision {
			return ErrStaleRevision
		}
		if HasUnresolvedWork(x) {
			return errors.New("conversation contains an active or unresolved tool operation")
		}
		if err := os.Remove(s.file(id)); err != nil {
			return err
		}
		if err := os.Remove(s.handoffFile(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.providerRunFile(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		// Remove private queues for this conversation (including prior owners).
		queues,err:=filepath.Glob(filepath.Join(s.dir,id+".message-queue.*.json"))
		if err!=nil{return err}
		for _,path:=range queues{if err=os.Remove(path);err!=nil&&!os.IsNotExist(err){return err}}
		// Remove only this resolved conversation's private CER journals.
		commandJournals, err := filepath.Glob(filepath.Join(s.dir, id+".cer.*.json"))
		if err != nil { return err }
		for _, path := range commandJournals {
			if err = os.Remove(path); err != nil && !os.IsNotExist(err) { return err }
		}
		// Response checkpoints are private conversation evidence. Explicit
		// owner deletion must remove failed as well as committed run files.
		checkpoints, err := filepath.Glob(filepath.Join(s.dir, id+".response.*.json"))
		if err != nil {
			return err
		}
		for _, path := range checkpoints {
			if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		// Attempt IDs contain only metadata, but leaving an orphan owner
		// support ledger after explicit session deletion is still incorrect.
		if err := os.Remove(s.providerAttemptsPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.cacheEpochPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.evidencePinsPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.contextRecoveryWindowPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.cacheObservationPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(s.providerHeartbeatFile(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, ref := range x.TaskPlanSegments {
			if err := os.Remove(s.taskPlanSegmentPath(id, ref)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		for _, part := range s.historyArchiveSequences(x) {
			if err := os.Remove(s.historyArchivePath(id, part)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		for part := uint64(1); part <= x.PatchArchiveParts; part++ {
			if err := os.Remove(s.patchArchivePath(id, part)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		// Commit directory-entry removals before reporting completed owner
		// deletion. Failure after journal unlink is explicitly uncertain.
		if err := s.syncDirectory(); err != nil {
			return fmt.Errorf("%w: %v", ErrJournalDurabilityUnknown, err)
		}
		return nil
	})
}

func (s *Store) List(owner string) ([]Session, error) {
	var result []Session
	err := s.withLock(func() error {
		entries, e := os.ReadDir(s.dir)
		if e != nil {
			return e
		}
		// Archive segments have names like <session>.history.<N>.json.
		// Multi-day Collection sessions can legitimately produce thousands of
		// those files. Count actual session journals, not unrelated private
		// history segments, against the session-list admission limit.
		out := make([]Session, 0)
		sessionFiles := 0
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".json") {
				continue
			}
			id := strings.TrimSuffix(name, ".json")
			if !validID(id) || !entry.Type().IsRegular() {
				continue
			}
			sessionFiles++
			if sessionFiles > 1024 {
				return fmt.Errorf("too many agent session journals")
			}
			x, e := s.readLocked(id)
			if e != nil {
				return e
			}
			if x.Owner == owner && s.matchesProject(x) {
				out = append(out, x)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
		result = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RefreshAutomation merges only owner settings from a newer metadata
// generation. A stale provider/native turn may commit its result without
// undoing a toggle. It must not replace canonical history or tool receipts.
func (x *Session) RefreshAutomation(latest Session) {
	if latest.AutomationRevision <= x.AutomationRevision {
		return
	}
	if latest.ContinueResetRevision > x.ContinueResetRevision && x.Continuation != nil &&
		latest.Continuation != nil && x.Continuation.ResponseDigest == latest.Continuation.ResponseDigest {
		x.Continuation.NoProgressTurns = latest.Continuation.NoProgressTurns
		x.Continuation.LastWorkSignature = latest.Continuation.LastWorkSignature
		x.Continuation.LastWorkSignatureVersion = latest.Continuation.LastWorkSignatureVersion
		x.Continuation.LastContinuationKey = latest.Continuation.LastContinuationKey
		x.Continuation.NextRetryAt = latest.Continuation.NextRetryAt
		x.Continuation.RetryStreak = latest.Continuation.RetryStreak
		if x.Continuation.Reason == "nonretryable_admission_failure" || x.Continuation.Reason == "stalled_without_verified_work" {
			x.Continuation.Reason = latest.Continuation.Reason
		}
	}
	x.CommandRequestEnabled = latest.CommandRequestEnabled
	x.AutoPatch = latest.AutoPatch
	x.AutoExecuteCollection = latest.AutoExecuteCollection
	x.CollectApprovalRevision = latest.CollectApprovalRevision
	x.StandingCollectAll = latest.StandingCollectAll
	x.CollectCommandApprovals = latest.CollectCommandApprovals
	x.AutoCollection = latest.AutoCollection
	x.MaskSensitiveData = latest.MaskSensitiveData
	x.AutoFeedback = latest.AutoFeedback
	x.AutoFeedbackPersistent = latest.AutoFeedbackPersistent
	x.AutoFeedbackUntil = latest.AutoFeedbackUntil
	x.FeedbackPreferenceRevision = latest.FeedbackPreferenceRevision
	x.NextSelection = latest.NextSelection
	x.AutoContinueText = latest.AutoContinueText
	x.ContinuePreferenceRevision = latest.ContinuePreferenceRevision
	x.RetryMode = latest.RetryMode
	x.AutomationRevision = latest.AutomationRevision
	x.ContinueResetRevision = latest.ContinueResetRevision
}

// UpdateAutomation commits settings under the same cross-process journal lock
// as Save and Rename, without taking the long-lived execution lease or
// changing the turn revision. Only this bounded metadata is writable.
func (s *Store) UpdateAutomation(id, owner, workspace string, observedRevision uint64, option string, enabled bool, mode RetryMode) (Session, error) {
	return s.updateAutomation(id, owner, workspace, observedRevision, option, enabled, mode, nil)
}

// UpdateLegacyAutoFeedback retains the bounded legacy grant without allowing a
// stale compatibility request to downgrade an already persistent opt-in.
func (s *Store) UpdateLegacyAutoFeedback(id, owner, workspace string, observedRevision uint64, enabled bool, until *time.Time) (Session, error) {
	if enabled && (until == nil || !until.After(time.Now().UTC())) {
		return Session{}, ErrInvalidSession
	}
	return s.updateAutomation(id, owner, workspace, observedRevision, "feedback_legacy", enabled, "", until)
}

func (s *Store) updateAutomation(id, owner, workspace string, observedRevision uint64, option string, enabled bool, mode RetryMode, until *time.Time) (Session, error) {
	var updated Session
	err := s.withLock(func() error {
		x, e := s.readLocked(id)
		if e != nil {
			return e
		}
		if x.Owner != owner || x.Workspace != workspace || !s.matchesProject(x) {
			return ErrNotFound
		}
		if observedRevision == 0 || observedRevision > x.Revision {
			return ErrStaleRevision
		}
		if x.Archived {
			return ErrInvalidSession
		}
		if x.AutomationRevision == ^uint64(0) {
			return ErrInvalidSession
		}
		x.AutomationRevision++
		switch option {
		case "patch":
			x.AutoPatch = enabled
		case "collection":
			x.AutoCollection = &enabled
		case "mask_sensitive_data":
			x.MaskSensitiveData = &enabled
		case "command_request":
			x.CommandRequestEnabled = enabled
		case "collect_execute":
			x.AutoExecuteCollection = enabled
			x.CollectApprovalRevision=x.AutomationRevision
			x.StandingCollectAll=enabled
			x.CollectCommandApprovals=nil
		case "feedback":
			x.AutoFeedback = enabled
			x.AutoFeedbackPersistent = enabled
			x.AutoFeedbackUntil = nil
			x.FeedbackPreferenceRevision = x.AutomationRevision
		case "feedback_legacy":
			if observedRevision != x.Revision {
				return ErrStaleRevision
			}
			if !enabled || !x.AutoFeedbackPersistent {
				x.AutoFeedback = enabled
				x.AutoFeedbackPersistent = false
				x.AutoFeedbackUntil = nil
				if enabled {
					x.AutoFeedbackUntil = until
				}
			}
			x.FeedbackPreferenceRevision = x.AutomationRevision
		case "continue":
			if enabled && x.TaskPlan != nil {
				return ErrInvalidSession
			}
			x.AutoContinueText = enabled
			x.ContinuePreferenceRevision = x.AutomationRevision
			if enabled {
				x.ContinueResetRevision = x.AutomationRevision
				if x.Continuation != nil {
					x.Continuation.NoProgressTurns = 0
					x.Continuation.LastWorkSignature = ""
					x.Continuation.LastWorkSignatureVersion = 0
					x.Continuation.LastContinuationKey = ""
					x.Continuation.NextRetryAt = nil
					x.Continuation.RetryStreak = 0
					if x.Continuation.Reason == "nonretryable_admission_failure" || x.Continuation.Reason == "stalled_without_verified_work" {
						x.Continuation.Reason = "owner_continuation_reenabled"
					}
				}
			}
		case "retry":
			if mode != RetryOff && mode != RetryLimited && mode != RetryUnlimited {
				return ErrInvalidSession
			}
			x.RetryMode = mode
		default:
			return ErrInvalidSession
		}
		if e := validateSession(x); e != nil {
			return e
		}
		if e := s.writeSessionMetadataLocked(x); e != nil {
			return e
		}
		updated = x
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	return updated, nil
}

func (s *Store) writeSessionMetadataLocked(x Session) error {
	onDisk := x
	// readLocked hydrates immutable plan segment steps; the canonical journal
	// stores only segment references, as Store.Save does.
	if len(x.TaskPlanSegments) > 0 {
		if x.TaskPlan == nil {
			return ErrInvalidSession
		}
		plan := *x.TaskPlan
		plan.Steps = nil
		onDisk.TaskPlan = &plan
	}
	raw, e := json.Marshal(onDisk)
	if e != nil {
		return e
	}
	if len(raw) > maxSessionBytes {
		return ErrSessionSizeLimit
	}
	temp, e := os.CreateTemp(s.dir, ".agent-session-rename-*")
	if e != nil {
		return e
	}
	defer os.Remove(temp.Name())
	if e = temp.Chmod(0600); e != nil {
		_ = temp.Close()
		return e
	}
	if _, e = temp.Write(raw); e != nil {
		_ = temp.Close()
		return e
	}
	if e = temp.Sync(); e != nil {
		_ = temp.Close()
		return e
	}
	if e = temp.Close(); e != nil {
		return e
	}
	if e = s.syncDirectory(); e != nil {
		return e
	}
	if e = os.Rename(temp.Name(), s.file(x.ID)); e != nil {
		return e
	}
	if e = s.syncDirectory(); e != nil {
		return fmt.Errorf("%w: %v", ErrJournalDurabilityUnknown, e)
	}
	// Derived handoff can always be regenerated; failure is not a rollback.
	_ = s.writeHandoffLocked(x)

	return nil
}
