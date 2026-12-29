// Package opencode delegates agent turns to a verified native OpenCode runtime.
package opencode

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

type RuntimeAccess interface {
 Ensure(context.Context,agentengine.Scope)(runtimehost.Runtime,error)
 Lookup(context.Context,agentengine.Scope)(runtimehost.Runtime,error)
}
// DialectAdmission must verify the actual pinned version/schema and native
// location. Reference documentation or an arbitrary successful HTTP call is
// insufficient. Streaming must be explicitly verified. The host must also
// enforce egress and OS isolation independently of this adapter.
type DialectAdmission interface {
 Verify(context.Context,agentengine.Scope,runtimehost.Runtime)(v2.SessionLocation,bool,error)
}

type Adapter struct {
 DrainOnly bool // trusted immutable host setting; observations remain available
 Runtimes RuntimeAccess
 Dialect DialectAdmission
 Authz agentengine.Authz
 Bindings *agentengine.BindingStore
 Operations *operation.Journal
 Permissions PermissionPolicy
 Forms FormPolicy
 ChildrenPolicy ChildPolicy
 Selection SelectionPolicy
 Attachments AttachmentPolicy
 Terminal TerminalPolicy
}
var _ agentengine.Engine=(*Adapter)(nil)

func(*Adapter)ID()agentengine.EngineID{return agentengine.OpenCodeEngine}
func(a *Adapter)configured()bool{return a!=nil&&a.Runtimes!=nil&&a.Dialect!=nil&&a.Authz!=nil&&a.Bindings!=nil&&a.Operations!=nil}
func(a *Adapter)authorize(ctx context.Context,s agentengine.Scope,action agentengine.Action,resource string)error{if !a.configured(){return agentengine.ErrDisabled};if s.Validate()!=nil||resource==""||len(resource)>256{return agentengine.ErrScope};return a.Authz.Authorize(ctx,s,action,resource)}
func(a *Adapter)verified(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)(v2.SessionLocation,bool,error){if r.Client==nil||r.Intent.RuntimeID==""||r.Intent.Generation==0{return v2.SessionLocation{},false,agentengine.ErrScope};key,e:=runtimehost.RuntimeKey(s);if e!=nil||r.Intent.Key!=key{return v2.SessionLocation{},false,agentengine.ErrScope};loc,stream,e:=a.Dialect.Verify(ctx,s,r);if e!=nil{return v2.SessionLocation{},false,e};if loc.Directory!=s.WorkspaceRoot||loc.ProjectID==""{return v2.SessionLocation{},false,agentengine.ErrScope};if e=r.Client.Probe(ctx);e!=nil{return v2.SessionLocation{},false,e};return loc,stream,nil}
func(a *Adapter)Probe(ctx context.Context,s agentengine.Scope)(agentengine.EngineInfo,error){info:=agentengine.EngineInfo{ID:agentengine.OpenCodeEngine};if e:=a.authorize(ctx,s,agentengine.ActionObserve,"engine");e!=nil{return info,e};r,e:=a.Runtimes.Lookup(ctx,s);if e!=nil{return info,e};if _,_,e=a.verified(ctx,s,r);e!=nil{return info,e};info.Version=r.Intent.Version;info.Ready=true;return info,nil}
func(a *Adapter)Capabilities(ctx context.Context,s agentengine.Scope)(agentengine.Capabilities,error){if e:=a.authorize(ctx,s,agentengine.ActionObserve,"engine");e!=nil{return agentengine.Capabilities{},e};r,e:=a.Runtimes.Lookup(ctx,s);if e!=nil{return agentengine.Capabilities{},e};_,stream,e:=a.verified(ctx,s,r);if e!=nil{return agentengine.Capabilities{},e};return agentengine.Capabilities{Snapshots:true,Streaming:stream,Permissions:a.permissionEnabled(ctx,s,r),Forms:a.formEnabled(ctx,s,r),Children:a.childrenEnabled(ctx,s,r),ModelSwitch:a.selectionEnabled(ctx,s,r),AgentSwitch:a.selectionEnabled(ctx,s,r),AttachmentTypes:a.attachmentTypes(ctx,s,r)},nil}

func(a *Adapter)CreateSession(ctx context.Context,spec agentengine.SessionSpec)(agentengine.SessionRef,error){
 s:=spec.Scope;id:=spec.ConversationID;if e:=a.authorize(ctx,s,agentengine.ActionCreate,id);e!=nil{return agentengine.SessionRef{},e};if (spec.Model!=(agentengine.ModelRef{})||spec.Agent!="")&&a.Selection==nil{return agentengine.SessionRef{},agentengine.ErrUnsupported}
 if old,e:=a.Bindings.Get(s,id);e==nil{if _,_,_,e=a.resolve(ctx,old.Ref,agentengine.ActionObserve);e!=nil{return agentengine.SessionRef{},e};return old.Ref,nil}else if !errors.Is(e,os.ErrNotExist){return agentengine.SessionRef{},e}
 // Existing bindings and explicit creation-receipt reconciliation do not
 // need a new native session. Drain blocks before Ensure/dispatch.
 if a.DrainOnly{return agentengine.SessionRef{},agentengine.ErrDisabled}
 r,e:=a.Runtimes.Ensure(ctx,s);if e!=nil{return agentengine.SessionRef{},e};loc,_,e:=a.verified(ctx,s,r);if e!=nil{return agentengine.SessionRef{},e};if e=a.authorizeSelection(ctx,s,id,r,spec.Model,spec.Agent);e!=nil{return agentengine.SessionRef{},e};nativeID,e:=operation.Digest([]string{r.Intent.Key,id});if e!=nil{return agentengine.SessionRef{},e};nativeID="ses_"+nativeID
 ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:nativeID,RuntimeID:r.Intent.RuntimeID,RuntimeGeneration:r.Intent.Generation,Scope:s,ConversationID:id};digest,e:=operation.Digest(struct{Spec agentengine.SessionSpec; Ref agentengine.SessionRef}{spec,ref});if e!=nil{return agentengine.SessionRef{},e}
 receipt,e:=a.Operations.Do(ctx,s,id,"create","session.create",digest,func()(agentengine.SubmitReceipt,error){if e:=a.authorize(ctx,s,agentengine.ActionCreate,id);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},e};if e:=a.authorizeSelection(ctx,s,id,r,spec.Model,spec.Agent);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},e};created,e:=r.Client.CreateSelectedSession(ctx,nativeID,spec.Title,spec.Model,spec.Agent);if e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e};if e=r.Client.VerifySelection(ctx,created,loc,spec.Model,spec.Agent);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:created},nil});
 // A prior accepted-but-unacknowledged creation is recoverable by positive
 // exact root-session evidence. Do verified the original intent digest before
 // returning ErrUnknown. Never replay create or accept a child as the root.
 if errors.Is(e,operation.ErrUnknown){receipt,e=a.Operations.ReconcileAccepted(ctx,s,id,"create","session.create",func()(agentengine.SubmitReceipt,error){unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};if err:=a.authorize(ctx,s,agentengine.ActionCreate,id);err!=nil{return unknown,err};if err:=a.authorizeSelection(ctx,s,id,r,spec.Model,spec.Agent);err!=nil{return unknown,err};if err:=r.Client.VerifySelection(ctx,nativeID,loc,spec.Model,spec.Agent);err!=nil{return unknown,operation.ErrUnknown};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:nativeID},nil})}
 if e!=nil{return agentengine.SessionRef{},e};if receipt.Certainty!=agentengine.Accepted||receipt.ExternalMessageID!=nativeID{return agentengine.SessionRef{},operation.ErrUnknown};if e=r.Client.VerifySelection(ctx,nativeID,loc,spec.Model,spec.Agent);e!=nil{return agentengine.SessionRef{},e};if e=a.Bindings.Create(s,agentengine.Binding{SchemaVersion:1,ConversationID:id,Ref:ref});e!=nil{return agentengine.SessionRef{},e};return ref,nil
}
func(a *Adapter)resolve(ctx context.Context,ref agentengine.SessionRef,action agentengine.Action)(runtimehost.Runtime,v2.SessionLocation,bool,error){
 if ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil{return runtimehost.Runtime{},v2.SessionLocation{},false,agentengine.ErrScope};if e:=a.authorize(ctx,ref.Scope,action,ref.ConversationID);e!=nil{return runtimehost.Runtime{},v2.SessionLocation{},false,e};b,e:=a.Bindings.Get(ref.Scope,ref.ConversationID);if e!=nil||b.Ref!=ref{return runtimehost.Runtime{},v2.SessionLocation{},false,agentengine.ErrScope};r,e:=a.Runtimes.Lookup(ctx,ref.Scope);if e!=nil{return runtimehost.Runtime{},v2.SessionLocation{},false,e};if r.Intent.RuntimeID!=ref.RuntimeID||r.Intent.Generation!=ref.RuntimeGeneration{return runtimehost.Runtime{},v2.SessionLocation{},false,agentengine.ErrScope};loc,stream,e:=a.verified(ctx,ref.Scope,r);if e!=nil{return runtimehost.Runtime{},v2.SessionLocation{},false,e};if e=r.Client.CheckRootSession(ctx,ref.ExternalID,loc);e!=nil{return runtimehost.Runtime{},v2.SessionLocation{},false,e};return r,loc,stream,nil
}
func(a *Adapter)Submit(ctx context.Context,ref agentengine.SessionRef,req agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){
 rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};if a==nil||a.DrainOnly{return rejected,agentengine.ErrDisabled};if req.Model!=(agentengine.ModelRef{})||req.Agent!=""{return rejected,agentengine.ErrUnsupported};if req.MessageID==""||len(req.MessageID)>200||(strings.TrimSpace(req.Text)==""&&len(req.Attachments)==0)||len(req.Text)>4<<20{return rejected,agentengine.ErrScope};r,_,_,e:=a.resolve(ctx,ref,agentengine.ActionSubmit);if e!=nil{return rejected,e};mid,e:=operation.Digest([]string{ref.ExternalID,req.MessageID});if e!=nil{return rejected,e};mid="msg_"+mid;items,e:=a.prepareAttachments(ctx,ref.Scope,r,req.Attachments,ref);if e!=nil{return rejected,e}
 // Preserve the old text-only digest format for already journaled operations.
 digest,e:=operation.Digest(req);if len(items)>0{digest,e=operation.Digest(struct{Request agentengine.SubmitRequest;Files []preparedFile}{req,items})};if e!=nil{return rejected,e}
 return a.Operations.Do(ctx,ref.Scope,ref.ConversationID,"message:"+req.MessageID,"session.submit",digest,func()(agentengine.SubmitReceipt,error){if e:=a.authorize(ctx,ref.Scope,agentengine.ActionSubmit,ref.ConversationID);e!=nil{return rejected,e};if len(items)>0{current,e:=a.prepareAttachments(ctx,ref.Scope,r,req.Attachments,ref);if e!=nil{return rejected,e};now,e:=operation.Digest(struct{Request agentengine.SubmitRequest;Files []preparedFile}{req,current});if e!=nil||now!=digest{return rejected,agentengine.ErrConflict};return r.Client.SubmitFiles(ctx,ref.ExternalID,mid,req.Text,wireFiles(current))};return r.Client.Submit(ctx,ref.ExternalID,mid,req.Text)})
}
func(a *Adapter)Snapshot(ctx context.Context,ref agentengine.SessionRef)(agentengine.Snapshot,error){r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return agentengine.Snapshot{},e};status,e:=r.Client.ActiveState(ctx,ref.ExternalID,loc);if e!=nil{return agentengine.Snapshot{},e};page,e:=r.Client.ReadMessages(ctx,ref.ExternalID,loc,"",100);if e!=nil{return agentengine.Snapshot{},e};var children []agentengine.ChildSession;if a.childrenEnabled(ctx,ref.Scope,r){children,e=a.children(ctx,ref,r,loc);if e!=nil{return agentengine.Snapshot{},e};for _,child:=range children{if child.Status==agentengine.Running&&status==agentengine.Idle{status=agentengine.Running}}};var interactions []agentengine.Interaction;if a.permissionEnabled(ctx,ref.Scope,r){interactions,e=a.pendingPermissions(ctx,ref,r.Client,loc);if e!=nil{return agentengine.Snapshot{},e};if len(interactions)>0{status=agentengine.WaitingPermission}};if a.formEnabled(ctx,ref.Scope,r){ forms,err:=a.pendingForms(ctx,ref,r.Client,loc);if err!=nil{return agentengine.Snapshot{},err};interactions=append(interactions,forms...);if len(forms)>0&&status!=agentengine.WaitingPermission{status=agentengine.WaitingUser} };var retired string;if last,pending,err:=a.Operations.Pending(ref.Scope,ref.ConversationID);err!=nil{if !errors.Is(err,operation.ErrBusy){return agentengine.Snapshot{},err};status=agentengine.Submitting}else if pending{status=agentengine.OutcomeUnknown}else if last.RetiredTerminal!=""{retired=strings.TrimPrefix(last.Kind,"session.")};return agentengine.Snapshot{Status:status,Messages:page.Messages,Pending:interactions,Children:children,RetiredControl:retired},nil}
func(a *Adapter)Interrupt(ctx context.Context,ref agentengine.SessionRef)error{r,_,_,e:=a.resolve(ctx,ref,agentengine.ActionInterrupt);if e!=nil{return e};return r.Client.Interrupt(ctx,ref.ExternalID)}

// Subscribe treats volatile upstream events as invalidations only. It never
// exposes raw payloads, assumes replay, or treats event order as status truth.
// Consumers must reconcile a fresh snapshot on each reconnect/disconnect.
func(a *Adapter)Subscribe(ctx context.Context,ref agentengine.SessionRef,cursor agentengine.Cursor)(agentengine.EventSubscription,error){
 if cursor!=""{return agentengine.EventSubscription{},agentengine.ErrUnsupported};r,loc,stream,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return agentengine.EventSubscription{},e};if !stream{return agentengine.EventSubscription{},agentengine.ErrUnsupported}
 streamCtx,cancel:=context.WithTimeout(ctx,30*time.Second);body,e:=r.Client.Events(streamCtx);if e!=nil{cancel();return agentengine.EventSubscription{},e};events:=make(chan agentengine.Event,1);errs:=make(chan error,1)
 go func(){defer close(events);defer close(errs);defer cancel();defer body.Close();decoder:=v2.NewDecoder(body);for{frame,e:=decoder.Next();if e!=nil{if streamCtx.Err()!=context.Canceled{errs<-errors.New("opencode event stream ended; snapshot required")};return};if e=a.authorize(streamCtx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{errs<-agentengine.ErrScope;return};var event struct{Type string;Location struct{Directory string};Data struct{SessionID string}};if json.Unmarshal([]byte(frame.Data),&event)!=nil||event.Location.Directory!=loc.Directory||event.Data.SessionID!=ref.ExternalID||event.Type==""{continue};select{case events<-agentengine.Event{Kind:"snapshot_required",SessionID:ref.ExternalID}:default:}}}()
 return agentengine.EventSubscription{Events:events,Errors:errs,Close:cancel},nil
}

// ReconcileSubmit is an explicit read-only recovery operation. It never calls
// Submit and never concludes that a missing native message was not accepted.
func(a *Adapter) ReconcileSubmit(ctx context.Context,ref agentengine.SessionRef,messageID string)(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};if messageID==""||len(messageID)>200{return unknown,agentengine.ErrScope};r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return unknown,e};mid,e:=operation.Digest([]string{ref.ExternalID,messageID});if e!=nil{return unknown,e};mid="msg_"+mid
 return a.Operations.ReconcileAccepted(ctx,ref.Scope,ref.ConversationID,"message:"+messageID,"session.submit",func()(agentengine.SubmitReceipt,error){if e:=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return unknown,e};found,e:=r.Client.AcceptedPrompt(ctx,ref.ExternalID,mid,loc);if e!=nil{return unknown,e};if !found{return unknown,operation.ErrUnknown};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:mid,Correlation:mid},nil})
}

var _ agentengine.FreshMessageReadiness=(*Adapter)(nil)
// A prior unknown operation (selection, permission, form, create or submit)
// may still be executing natively. Inspect the journal before the host turns
// a waiting fresh input into an unknown admission intent. No provider call,
// prompt, session creation, retry or journal write occurs here.
func(a *Adapter) CheckFreshMessage(ctx context.Context,ref agentengine.SessionRef)error{
 if a==nil||a.DrainOnly{return agentengine.ErrDisabled}
 if _,_,_,e:=a.resolve(ctx,ref,agentengine.ActionSubmit);e!=nil{return e}
 _,pending,e:=a.Operations.Pending(ref.Scope,ref.ConversationID);if e!=nil{return e};if pending{return operation.ErrUnknown};return nil
}
