// Package agentengine defines external-agent boundaries without importing Native Agent.
package agentengine

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "sort"
 "sync"
)

type EngineID string
const (
 NativeEngine EngineID = "taskdeck-native"
 OpenCodeEngine EngineID = "opencode"
)
var (
 ErrDisabled = errors.New("agent engine disabled")
 ErrUnsupported = errors.New("agent engine capability unsupported")
 ErrScope = errors.New("agent engine scope mismatch")
 ErrConflict = errors.New("agent engine binding conflict")
 ErrUnknownEngine = errors.New("unknown agent engine")
)
// Scope is constructed by the authenticated host, never decoded from browser input.
// Generations are opaque policy/credential identifiers, not credentials.
type Scope struct {
 ProjectID, NativeUUID, OwnerID, WorkspaceID, WorkspaceRoot string
 PolicyGeneration, CredentialGeneration string
}
func (s Scope) Validate() error {
 if s.ProjectID=="" || s.NativeUUID=="" || s.OwnerID=="" || s.WorkspaceID=="" || s.WorkspaceRoot=="" || s.PolicyGeneration=="" || s.CredentialGeneration=="" { return ErrScope }; return nil
}
type SessionRef struct { Engine EngineID; ExternalID, RuntimeID string; RuntimeGeneration uint64; Scope Scope; ConversationID string }
func (r SessionRef) Validate(s Scope, engine EngineID) error {
 if s.Validate()!=nil || r.Scope!=s || r.Engine!=engine || r.ExternalID=="" || r.RuntimeID=="" || r.RuntimeGeneration==0 {return ErrScope}; return nil
}
type EngineInfo struct { ID EngineID; Version string; Ready bool; Diagnostic string }
type Capabilities struct { Streaming, Resume, Fork, Delete, Forms, Permissions, ModelSwitch, AgentSwitch, Children, Usage, Snapshots, Commands, Skills bool; AttachmentTypes []string }
type ModelRef struct { Provider, Model, Variant string }
type AttachmentRef struct { ID, MediaType string }
type SessionSpec struct { Scope Scope; ConversationID, Title string; Model ModelRef; Agent string; Workflow WorkflowRef }
// WorkflowRef reserves lineage only. No scheduler or agent context is stored here.
type WorkflowRef struct { WorkflowID, StageID, TaskID, AttemptID, ParentRunID, ParentSessionRef, WorkerRole, WorkspaceLease, CompletionEvidenceRef string; InputArtifactRefs, ResultArtifactRefs []string }
type SubmitRequest struct { MessageID, Text string; Attachments []AttachmentRef; Model ModelRef; Agent string }
type Certainty string
const ( Accepted Certainty="accepted"; NotAccepted Certainty="not_accepted"; Unknown Certainty="unknown" )
type SubmitReceipt struct { Certainty Certainty; ExternalMessageID, Correlation string }
type Status string
const ( Queued Status="queued"; Submitting Status="submitting"; Running Status="running"; WaitingPermission Status="waiting_permission"; WaitingUser Status="waiting_user"; RetryingNative Status="retrying_native"; Idle Status="idle"; Interrupted Status="interrupted"; OutcomeUnknown Status="outcome_unknown"; Failed Status="failed"; Cancelled Status="cancelled" )
type Cursor string
type Projection struct { ID, ParentID, Role, Kind, Text, Status string }
type Interaction struct { ID, SessionID, Kind, Title string; Fingerprint string; Resources []string; Fields []FormField; Unsupported bool }
type ChildSession struct { ID, ParentID string; Status Status }
type Snapshot struct { Status Status; Messages []Projection; Pending []Interaction; Children []ChildSession; Cursor Cursor; RetiredControl string `json:",omitempty"` }
type Event struct { Kind, SessionID string; Cursor Cursor; Projection *Projection }
type EventSubscription struct { Events <-chan Event; Errors <-chan error; Close func() }
type EngineError struct { Category string; Retryable bool; Certainty Certainty; SafeDetail string }
func (e EngineError) Error() string { return fmt.Sprintf("agent engine: %s: %s", e.Category,e.SafeDetail) }
type Engine interface {
 ID() EngineID
 Probe(context.Context,Scope)(EngineInfo,error)
 Capabilities(context.Context,Scope)(Capabilities,error)
 CreateSession(context.Context,SessionSpec)(SessionRef,error)
 Submit(context.Context,SessionRef,SubmitRequest)(SubmitReceipt,error)
 Snapshot(context.Context,SessionRef)(Snapshot,error)
 Subscribe(context.Context,SessionRef,Cursor)(EventSubscription,error)
 Interrupt(context.Context,SessionRef)error
}
type PermissionDecision struct { RequestID string; Fingerprint string; Allow bool }
type FormOption struct { Value, Label, Description string }
type FormField struct { Key, Type, Title, Description string; Required, Custom bool; Options []FormOption }
type FormAnswer struct { FormID, Fingerprint string; Answer map[string]json.RawMessage }
type ForkSpec struct { MessageID, ConversationID string }
type ResumeSpec struct{}
// CreationReconciler checks the exact durable creation intent and native root.
// It must never start a runtime, create a native session or submit a message.
type CreationReconciler interface { ReconcileCreation(context.Context,SessionSpec)(SessionRef,Certainty,error) }
// SubmitReconciler may only query authoritative native admission evidence.
// It must never re-dispatch an ambiguous prompt.
type SubmitReconciler interface { ReconcileSubmit(context.Context,SessionRef,string)(SubmitReceipt,error) }
type PermissionResponder interface { ReplyPermission(context.Context,SessionRef,PermissionDecision)error }
type FormResponder interface { ReplyForm(context.Context,SessionRef,FormAnswer)error }
type SessionResumer interface { Resume(context.Context,SessionRef,ResumeSpec)error }
type SessionForker interface { Fork(context.Context,SessionRef,ForkSpec)(SessionRef,error) }
type SessionDeleter interface { Delete(context.Context,SessionRef)error }
// SelectionChange carries an explicit operation ID so repeated HTTP requests
// cannot silently change a session twice. Exactly one of Model/Agent is set.
type SelectionChange struct { OperationID string; Model ModelRef; Agent string }
type SelectionSwitcher interface { SwitchSelection(context.Context,SessionRef,SelectionChange)error }

// Registry routes external engines only. Native is deliberately kept on the
// existing server path; choosing Native never probes or initializes an adapter.
type Registry struct { mu sync.RWMutex; entries map[EngineID]Engine; enabled map[EngineID]bool }
func NewRegistry() *Registry { return &Registry{entries:make(map[EngineID]Engine),enabled:make(map[EngineID]bool)} }
func NormalizeID(id EngineID) EngineID { if id=="" {return NativeEngine};return id }
func (r *Registry) Register(e Engine) error {
 if e==nil || e.ID()=="" || e.ID()==NativeEngine {return ErrConflict}; id:=e.ID();r.mu.Lock();defer r.mu.Unlock();if _,ok:=r.entries[id];ok{return ErrConflict};r.entries[id]=e;return nil
}
func (r *Registry) Enable(id EngineID, enabled bool) error { r.mu.Lock();defer r.mu.Unlock();if _,ok:=r.entries[id];!ok{return ErrUnknownEngine};r.enabled[id]=enabled;return nil }
// Resolve returns nil,nil only for the legacy Native path. Disabled or unknown
// external engines cannot silently fall back to Native.
func (r *Registry) Resolve(id EngineID)(Engine,error) { id=NormalizeID(id);if id==NativeEngine{return nil,nil};r.mu.RLock();defer r.mu.RUnlock();e,ok:=r.entries[id];if !ok{return nil,ErrUnknownEngine};if !r.enabled[id]{return nil,ErrDisabled};return e,nil }

// Registration is administrative metadata only. Listing engines never probes
// or launches an external runtime.
type Registration struct { ID EngineID `json:"id"`; Enabled bool `json:"enabled"` }
func(r *Registry) Registrations()[]Registration{
 out:=[]Registration{{ID:NativeEngine,Enabled:true}};if r==nil{return out};r.mu.RLock();defer r.mu.RUnlock();for id:=range r.entries{out=append(out,Registration{ID:id,Enabled:r.enabled[id]})};sort.Slice(out[1:],func(i,j int)bool{return out[i+1].ID<out[j+1].ID});return out
}
