package opencode

import (
 "context"
 "errors"
 "os"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// ReconcileCreation is an explicit receipt lookup, not a second CreateSession.
// A missing journal, unavailable runtime, mismatched intent or absent native
// root is not proof of rejection. Only the exact existing durable intent can
// acquire the missing host binding, and no native create is dispatched here.
func(a *Adapter)ReconcileCreation(ctx context.Context,spec agentengine.SessionSpec)(agentengine.SessionRef,agentengine.Certainty,error){
 var empty agentengine.SessionRef
 unknown:=agentengine.Unknown
 s,id:=spec.Scope,spec.ConversationID
 if e:=a.authorize(ctx,s,agentengine.ActionCreate,id);e!=nil{return empty,unknown,e}
 rec,e:=a.Operations.Lookup(s,id,"create")
 if errors.Is(e,os.ErrNotExist){return empty,unknown,operation.ErrUnknown}
 if e!=nil{return empty,unknown,e}
 if rec.Kind!="session.create"{return empty,unknown,agentengine.ErrConflict}
 // Lookup is deliberately used instead of Ensure, even for not-accepted.
 r,e:=a.Runtimes.Lookup(ctx,s);if e!=nil{return empty,unknown,e}
 loc,_,e:=a.verified(ctx,s,r);if e!=nil{return empty,unknown,e}
 nativeID,e:=operation.Digest([]string{r.Intent.Key,id});if e!=nil{return empty,unknown,e};nativeID="ses_"+nativeID
 ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:nativeID,RuntimeID:r.Intent.RuntimeID,RuntimeGeneration:r.Intent.Generation,Scope:s,ConversationID:id}
 digest,e:=operation.Digest(struct{Spec agentengine.SessionSpec; Ref agentengine.SessionRef}{spec,ref})
 if e!=nil{return empty,unknown,e}
 if digest!=rec.Digest{return empty,unknown,agentengine.ErrConflict}
 if b,e:=a.Bindings.Get(s,id);e==nil{
  if b.Ref!=ref||rec.Receipt.Certainty!=agentengine.Accepted||rec.Receipt.ExternalMessageID!=nativeID{return empty,unknown,agentengine.ErrConflict}
  if _,_,_,e=a.resolve(ctx,ref,agentengine.ActionObserve);e!=nil{return empty,unknown,e}
  return ref,agentengine.Accepted,nil
 }else if !errors.Is(e,os.ErrNotExist){return empty,unknown,e}
 if rec.Receipt.Certainty==agentengine.NotAccepted{if e=a.authorize(ctx,s,agentengine.ActionCreate,id);e!=nil{return empty,unknown,e};return empty,agentengine.NotAccepted,nil}
 if e=a.authorizeSelection(ctx,s,id,r,spec.Model,spec.Agent);e!=nil{return empty,unknown,e}
 receipt,e:=a.Operations.ReconcileAccepted(ctx,s,id,"create","session.create",func()(agentengine.SubmitReceipt,error){
  u:=agentengine.SubmitReceipt{Certainty:unknown}
  if err:=a.authorize(ctx,s,agentengine.ActionCreate,id);err!=nil{return u,err}
  if err:=a.authorizeSelection(ctx,s,id,r,spec.Model,spec.Agent);err!=nil{return u,err}
  if err:=r.Client.VerifySelection(ctx,nativeID,loc,spec.Model,spec.Agent);err!=nil{return u,operation.ErrUnknown}
  return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:nativeID},nil
 })
 if e!=nil{return empty,unknown,e}
 if receipt.Certainty!=agentengine.Accepted||receipt.ExternalMessageID!=nativeID{return empty,unknown,operation.ErrUnknown}
 if e=r.Client.VerifySelection(ctx,nativeID,loc,spec.Model,spec.Agent);e!=nil{return empty,unknown,e}
 if e=a.authorize(ctx,s,agentengine.ActionCreate,id);e!=nil{return empty,unknown,e}
 if e=a.Bindings.Create(s,agentengine.Binding{SchemaVersion:1,ConversationID:id,Ref:ref});e!=nil{return empty,unknown,e}
 return ref,agentengine.Accepted,nil
}
