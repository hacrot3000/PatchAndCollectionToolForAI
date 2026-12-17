package opencode

import (
 "context"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// PermissionPolicy must attest the pinned native permission dialect and make a
// live host policy decision on the full request (including metadata). It is
// never implemented by browser input. No policy means no permission capability.
type PermissionPolicy interface {
 VerifyPermissions(context.Context,agentengine.Scope,runtimehost.Runtime) error
 AuthorizePermission(context.Context,agentengine.SessionRef,v2.PermissionRequest,bool) error
}
// PermissionProjectionPolicy lets a host suppress unsafe approval controls
// and sensitive metadata in the UI without preventing an explicit rejection.
type PermissionProjectionPolicy interface{
 ReviewPermission(context.Context,agentengine.SessionRef,v2.PermissionRequest)(bool,error)
}
var _ agentengine.PermissionResponder=(*Adapter)(nil)
func(a *Adapter) permissionEnabled(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)bool{return a.Permissions!=nil&&a.Permissions.VerifyPermissions(ctx,s,r)==nil}
func(a *Adapter) pendingPermissions(ctx context.Context,ref agentengine.SessionRef,c *v2.Client,loc v2.SessionLocation)([]agentengine.Interaction,error){
 requests,e:=c.Permissions(ctx,ref.ExternalID,loc);if e!=nil{return nil,e};out:=make([]agentengine.Interaction,0,len(requests));for _,r:=range requests{digest,e:=operation.Digest(r);if e!=nil{return nil,e};item:=agentengine.Interaction{ID:r.ID,Kind:"permission",Title:r.Action,Fingerprint:digest,Resources:r.Resources};if policy,ok:=a.Permissions.(PermissionProjectionPolicy);ok{allowed,err:=policy.ReviewPermission(ctx,ref,r);if err!=nil{item.Title="Restricted permission request";item.Resources=nil};item.Unsupported=!allowed||err!=nil};out=append(out,item)};return out,nil
}
func(a *Adapter) ReplyPermission(ctx context.Context,ref agentengine.SessionRef,d agentengine.PermissionDecision)error{
 r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionPermission);if e!=nil{return e};if !a.permissionEnabled(ctx,ref.Scope,r){return agentengine.ErrUnsupported};if d.RequestID==""||len(d.RequestID)>128||len(d.Fingerprint)!=64{return agentengine.ErrScope}
 // Read current native request and bind consent to its exact content. Repeat
 // inside the journal lock so a stale decision cannot dispatch another request.
 find:=func()(v2.PermissionRequest,error){requests,e:=r.Client.Permissions(ctx,ref.ExternalID,loc);if e!=nil{return v2.PermissionRequest{},e};for _,p:=range requests{if p.ID==d.RequestID{digest,e:=operation.Digest(p);if e!=nil||digest!=d.Fingerprint{return v2.PermissionRequest{},agentengine.ErrConflict};return p,nil}};return v2.PermissionRequest{},agentengine.ErrConflict}
 p,e:=find();if e!=nil{return e};if e=a.Permissions.AuthorizePermission(ctx,ref,p,d.Allow);e!=nil{return e};digest,e:=operation.Digest(d);if e!=nil{return e};receipt,e:=a.Operations.Do(ctx,ref.Scope,ref.ConversationID,"permission:"+d.RequestID,"session.permission",digest,func()(agentengine.SubmitReceipt,error){rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};if e:=a.authorize(ctx,ref.Scope,agentengine.ActionPermission,ref.ConversationID);e!=nil{return rejected,e};p,e:=find();if e!=nil{return rejected,e};if e=a.Permissions.AuthorizePermission(ctx,ref,p,d.Allow);e!=nil{return rejected,e};if e=r.Client.ReplyPermission(ctx,ref.ExternalID,d.RequestID,d.Allow);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted},nil});if e!=nil{return e};if receipt.Certainty!=agentengine.Accepted{return operation.ErrUnknown};return nil
}
