package opencode

import (
 "context"
 "reflect"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// TerminalPolicy must attest the exact pinned history/inbox/interaction/child
// dialect, and enforce exclusive native dispatch. SealEffects must verify all
// external MCP/SSH/DB/task receipts and OS descendants have settled; it must
// prevent later execution for this turn until the next admitted primary run.
// Without such a host fence, native history reads cannot safely release a
// workspace lease. A success/idle outcome is never workflow completion.
type TerminalPolicy interface{
 VerifyTerminalDialect(context.Context,agentengine.SessionRef,runtimehost.Runtime)error
 SealEffects(context.Context,agentengine.SessionRef,string,[]v2.TerminalWitness)(string,error)
}

// TerminalSealVerifier allows the host to recheck OS and effect evidence
// after the second native observation, immediately before the run gate
// persists settlement. Older explicitly supplied policies retain their
// existing contract: SealEffects must itself establish a durable fence.
type TerminalSealVerifier interface{
 VerifySeal(context.Context,agentengine.SessionRef,string,[]v2.TerminalWitness,string)error
}

// VerifyTerminal implements the host run gate's positive evidence contract.
// It performs native observation only; no resume, cancel, prompt or repair.
func(a *Adapter) VerifyTerminal(ctx context.Context,ref agentengine.SessionRef,messageID string,receipt agentengine.SubmitReceipt)(string,error){
 if a==nil||a.Terminal==nil||messageID==""||len(messageID)>200||receipt.Certainty!=agentengine.Accepted{return "",operation.ErrUnknown}
 r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionObserve);if e!=nil{return "",e}
 if e=a.Terminal.VerifyTerminalDialect(ctx,ref,r);e!=nil{return "",e}
 mid,e:=operation.Digest([]string{ref.ExternalID,messageID});if e!=nil{return "",e};mid="msg_"+mid
 if receipt.ExternalMessageID!=mid{return "",agentengine.ErrScope}
 stored,e:=a.Operations.Lookup(ref.Scope,ref.ConversationID,"message:"+messageID);if e!=nil||stored.Kind!="session.submit"||stored.Receipt!=receipt{return "",operation.ErrUnknown}
 pendingRecord,pending,e:=a.Operations.Pending(ref.Scope,ref.ConversationID);if e!=nil{return "",operation.ErrUnknown}
 // Only a response to a permission/form may become irrelevant after a
 // positive terminal seal. Unknown submit/selection/create stays fenced.
 if pending{
  if !((pendingRecord.Kind=="session.permission"&&strings.HasPrefix(pendingRecord.ID,"permission:"))||(pendingRecord.Kind=="session.form"&&strings.HasPrefix(pendingRecord.ID,"form:"))){return "",operation.ErrUnknown}
  if _,ok:=a.Terminal.(TerminalSealVerifier);!ok{return "",operation.ErrUnknown}
 }
 observe:=func()([]v2.TerminalWitness,error){
  if e:=r.Client.CheckRootSession(ctx,ref.ExternalID,loc);e!=nil{return nil,e}
  root,e:=r.Client.TerminalTurn(ctx,ref.ExternalID,mid,loc);if e!=nil{return nil,e}
  if e=r.Client.Quiescent(ctx,ref.ExternalID,loc);e!=nil{return nil,e}
  children,e:=r.Client.Children(ctx,ref.ExternalID,loc);if e!=nil{return nil,e}
  out:=[]v2.TerminalWitness{root}
  if len(children)>0{
   if !a.childrenEnabled(ctx,ref.Scope,r){return nil,operation.ErrUnknown}
   if policy,ok:=a.ChildrenPolicy.(ChildTreePolicy);ok{if e=policy.AuthorizeChildTree(ctx,ref,children);e!=nil{return nil,e}}
  }
  for _,child:=range children{
   if child.Status!=agentengine.Idle{return nil,operation.ErrUnknown}
   if _,ok:=a.ChildrenPolicy.(ChildTreePolicy);!ok{if e=a.ChildrenPolicy.AuthorizeChildObservation(ctx,ref,child);e!=nil{return nil,e}}
   v,e:=r.Client.TerminalTurn(ctx,child.ID,"",loc);if e!=nil{return nil,e}
   if e=r.Client.Quiescent(ctx,child.ID,loc);e!=nil{return nil,e}
   out=append(out,v)
  }
  return out,nil
 }
 before,e:=observe();if e!=nil{return "",e}
 sealed,e:=a.Terminal.SealEffects(ctx,ref,messageID,before);if e!=nil||sealed==""||len(sealed)>512{return "",operation.ErrUnknown}
 after,e:=observe();if e!=nil||!reflect.DeepEqual(before,after){return "",operation.ErrUnknown}
 current,stillPending,e:=a.Operations.Pending(ref.Scope,ref.ConversationID);if e!=nil||stillPending!=pending||(pending&&current!=pendingRecord){return "",operation.ErrUnknown}
 if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return "",e}
 if verifier,ok:=a.Terminal.(TerminalSealVerifier);ok{if e=verifier.VerifySeal(ctx,ref,messageID,after,sealed);e!=nil{return "",operation.ErrUnknown}}
 digest,e:=operation.Digest(struct{Ref agentengine.SessionRef;MessageID,Seal string;Witnesses []v2.TerminalWitness}{ref,messageID,sealed,after});if e!=nil{return "",e}
 evidence:="native-terminal:"+digest
 if pending{if e=a.authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return "",e};if e=a.Operations.RetireTerminalInteraction(ctx,ref.Scope,ref.ConversationID,"message:"+messageID,pendingRecord,evidence);e!=nil{return "",e}}
 return evidence,nil
}
