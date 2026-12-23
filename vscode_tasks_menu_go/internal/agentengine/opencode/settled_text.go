package opencode

import (
 "context"
 "reflect"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
var _ agentengine.SettledTextReader=(*Adapter)(nil)

// Native history stays native. This opt-in observation is only inert text,
// under a host-owned settled reservation fence and positively pinned dialect.
func(a *Adapter) ReadSettledText(ctx context.Context,ref agentengine.SessionRef,accepted []string)([]agentengine.SettledTextRow,error){
 if a==nil||a.Terminal==nil{return nil,agentengine.ErrUnsupported}
 r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return nil,e}
 if e=a.Terminal.VerifyTerminalDialect(ctx,ref,r);e!=nil{return nil,e}
 observe:=func()([]agentengine.SettledTextRow,error){
  if _,pending,e:=a.Operations.Pending(ref.Scope,ref.ConversationID);e!=nil||pending{return nil,operation.ErrUnknown}
  if e:=r.Client.Quiescent(ctx,ref.ExternalID,loc);e!=nil{return nil,e}
  if e:=r.Client.RuntimeQuiescent(ctx);e!=nil{return nil,e}
  children,e:=r.Client.Children(ctx,ref.ExternalID,loc);if e!=nil{return nil,e}
  if len(children)>0{
   if !a.childrenEnabled(ctx,ref.Scope,r){return nil,operation.ErrUnknown}
   if policy,ok:=a.ChildrenPolicy.(ChildTreePolicy);ok{if e=policy.AuthorizeChildTree(ctx,ref,children);e!=nil{return nil,e}}
   for _,child:=range children{
    if child.Status!=agentengine.Idle{return nil,operation.ErrUnknown}
    if _,ok:=a.ChildrenPolicy.(ChildTreePolicy);!ok{if e=a.ChildrenPolicy.AuthorizeChildObservation(ctx,ref,child);e!=nil{return nil,e}}
    if _,e=r.Client.TerminalTurn(ctx,child.ID,"",loc);e!=nil{return nil,e}
    if e=r.Client.Quiescent(ctx,child.ID,loc);e!=nil{return nil,e}
   }
  }
  return r.Client.SettledRootText(ctx,ref.ExternalID,loc,accepted)
 }
 first,e:=observe();if e!=nil{return nil,e};second,e:=observe();if e!=nil||!reflect.DeepEqual(first,second){return nil,operation.ErrUnknown}
 if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return nil,e}
 return second,nil
}
