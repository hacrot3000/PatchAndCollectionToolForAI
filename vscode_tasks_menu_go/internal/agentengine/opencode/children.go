package opencode

import (
 "context"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

// ChildPolicy attests the native lineage dialect AND the independently enforced
// child permission/credential/egress boundary. Observation does not grant a
// worker new access, allocate a slot, or authorize future worker dispatch.
type ChildPolicy interface {
 VerifyChildren(context.Context,agentengine.Scope,runtimehost.Runtime)error
 AuthorizeChildObservation(context.Context,agentengine.SessionRef,agentengine.ChildSession)error
}
// ChildTreePolicy is optional aggregate admission for an already observed
// native tree, including the independently configured active child budget.
type ChildTreePolicy interface{
 AuthorizeChildTree(context.Context,agentengine.SessionRef,[]agentengine.ChildSession)error
}
func(a *Adapter) childrenEnabled(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)bool{return a.ChildrenPolicy!=nil&&a.ChildrenPolicy.VerifyChildren(ctx,s,r)==nil}
func(a *Adapter) children(ctx context.Context,ref agentengine.SessionRef,r runtimehost.Runtime,loc v2.SessionLocation)([]agentengine.ChildSession,error){
 children,e:=r.Client.Children(ctx,ref.ExternalID,loc);if e!=nil{return nil,e};if policy,ok:=a.ChildrenPolicy.(ChildTreePolicy);ok{if e=policy.AuthorizeChildTree(ctx,ref,children);e!=nil{return nil,e}}else{for _,child:=range children{if e=a.ChildrenPolicy.AuthorizeChildObservation(ctx,ref,child);e!=nil{return nil,e}}};if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return nil,e};return children,nil
}
