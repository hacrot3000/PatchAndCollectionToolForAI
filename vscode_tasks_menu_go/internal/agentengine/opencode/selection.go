package opencode

import (
 "context"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// SelectionPolicy attests the pinned native dialect and resolves the current
// allowed provider/model/variant and agent catalog. Authorize must reject
// untrusted custom agents and disallowed model/provider settings, and cannot
// broaden native tool permissions or grant credentials.
type SelectionPolicy interface {
 VerifySelection(context.Context,agentengine.Scope,runtimehost.Runtime)error
 AuthorizeSelection(context.Context,agentengine.Scope,string,agentengine.ModelRef,string)error
}
var _ agentengine.SelectionSwitcher=(*Adapter)(nil)
func(a *Adapter) selectionEnabled(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)bool{return a.Selection!=nil&&a.Selection.VerifySelection(ctx,s,r)==nil}
func(a *Adapter) authorizeSelection(ctx context.Context,s agentengine.Scope,id string,r runtimehost.Runtime,m agentengine.ModelRef,agent string)error{
 if m==(agentengine.ModelRef{})&&agent==""{return nil}
 if !a.selectionEnabled(ctx,s,r){return agentengine.ErrUnsupported}
 return a.Selection.AuthorizeSelection(ctx,s,id,m,agent)
}

// SwitchSelection is an independent native control operation, not a prompt.
// The same operation ID is never reused for a different model/agent or resent
// after an uncertain outcome. Read-back is required even after a 204 receipt.
// Reconciliation of uncertain selection changes requires separate evidence.
func(a *Adapter) SwitchSelection(ctx context.Context,ref agentengine.SessionRef,d agentengine.SelectionChange)error{
 if d.OperationID==""||len(d.OperationID)>200||strings.TrimSpace(d.OperationID)!=d.OperationID||(d.Model==(agentengine.ModelRef{}))==(d.Agent==""){return agentengine.ErrScope}
 r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionSelection);if e!=nil{return e}
 if e=a.authorizeSelection(ctx,ref.Scope,ref.ConversationID,r,d.Model,d.Agent);e!=nil{return e}
 digest,e:=operation.Digest(d);if e!=nil{return e}
 receipt,e:=a.Operations.Do(ctx,ref.Scope,ref.ConversationID,"selection:"+d.OperationID,"session.selection",digest,func()(agentengine.SubmitReceipt,error){
  rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
  if e:=a.authorize(ctx,ref.Scope,agentengine.ActionSelection,ref.ConversationID);e!=nil{return rejected,e}
  if e:=a.authorizeSelection(ctx,ref.Scope,ref.ConversationID,r,d.Model,d.Agent);e!=nil{return rejected,e}
  if e:=r.Client.CheckRootSession(ctx,ref.ExternalID,loc);e!=nil{return rejected,e}
  if e:=r.Client.SwitchSelection(ctx,ref.ExternalID,d);e!=nil{return unknown,e}
  if e:=r.Client.VerifySelection(ctx,ref.ExternalID,loc,d.Model,d.Agent);e!=nil{return unknown,e}
  return agentengine.SubmitReceipt{Certainty:agentengine.Accepted},nil
 });if e!=nil{return e};if receipt.Certainty!=agentengine.Accepted{return operation.ErrUnknown};return nil
}

// SelectionOptionPolicy optionally projects the same live host allowlist
// used for actual selection authorization. No guessed native model IDs.
type SelectionOptionPolicy interface {
 SelectionOptions(context.Context,agentengine.Scope,string)(agentengine.SelectionOptions,error)
}
var _ agentengine.SelectionOptionsReader=(*Adapter)(nil)
func(a *Adapter) SelectionOptions(ctx context.Context,ref agentengine.SessionRef)(agentengine.SelectionOptions,error){
 empty:=agentengine.SelectionOptions{}
 r,_,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return empty,e}
 if !a.selectionEnabled(ctx,ref.Scope,r){return empty,agentengine.ErrUnsupported}
 policy,ok:=a.Selection.(SelectionOptionPolicy);if !ok{return empty,agentengine.ErrUnsupported}
 options,e:=policy.SelectionOptions(ctx,ref.Scope,ref.ConversationID);if e!=nil{return empty,e}
 if len(options.Models)>4096||len(options.Agents)>128{return empty,agentengine.ErrScope}
 pending,unresolved,e:=a.Operations.Pending(ref.Scope,ref.ConversationID);if e!=nil{return empty,e}
 options.PendingSelection=unresolved&&pending.Kind=="session.selection"
 options.ReceiptSupported=true
 if options.PendingSelection&&strings.HasPrefix(pending.ID,"selection:"){options.PendingOperationID=strings.TrimPrefix(pending.ID,"selection:")}
 if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return empty,e};return options,nil
}

// ReadSelectionReceipt is distinct from native read-back of desired model
// state. An already-selected model is not proof of a lost native mutation;
// only a journal receipt written after positive native acknowledgement and
// verification (or classified pre-dispatch rejection) settles this lookup.
var _ agentengine.SelectionReceiptReader=(*Adapter)(nil)
func(a *Adapter) ReadSelectionReceipt(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.Certainty,error){
 if id==""||len(id)>200||strings.TrimSpace(id)!=id{return agentengine.Unknown,agentengine.ErrScope}
 r,_,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return agentengine.Unknown,e}
 if !a.selectionEnabled(ctx,ref.Scope,r){return agentengine.Unknown,agentengine.ErrUnsupported}
 record,e:=a.Operations.Lookup(ref.Scope,ref.ConversationID,"selection:"+id);if e!=nil{return agentengine.Unknown,e}
 if record.Kind!="session.selection"||record.ID!="selection:"+id{return agentengine.Unknown,agentengine.ErrConflict}
 if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return agentengine.Unknown,e}
 return record.Receipt.Certainty,nil
}
