//go:build linux

package opencode

import(
 "context"
 "errors"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
type terminalFixture struct{seal bool;calls int}
func(*terminalFixture)VerifyTerminalDialect(context.Context,agentengine.SessionRef,runtimehost.Runtime)error{return nil}
func(f *terminalFixture)SealEffects(_ context.Context,_ agentengine.SessionRef,_ string,w []v2.TerminalWitness)(string,error){f.calls++;if !f.seal||len(w)!=1{return "",operation.ErrUnknown};return "fixture-seal",nil}
func TestAdapterTerminalProofRequiresNativeOutcomeAndHostSeal(t *testing.T){
 a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)}
 receipt,e:=a.Submit(ctx,ref,agentengine.SubmitRequest{MessageID:"one",Text:"fresh"});if e!=nil{t.Fatal(e)}
 if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 f:=&terminalFixture{};a.Terminal=f
 if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);e==nil||f.calls!=0{t.Fatal(e,f.calls)}
 s.mu.Lock();s.terminal=true;s.mu.Unlock()
 if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);!errors.Is(e,operation.ErrUnknown)||f.calls!=1{t.Fatal(e,f.calls)}
 f.seal=true;wrong:=receipt;wrong.ExternalMessageID="msg_wrong";if _,e=a.VerifyTerminal(ctx,ref,"one",wrong);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 proof,e:=a.VerifyTerminal(ctx,ref,"one",receipt);if e!=nil||!strings.HasPrefix(proof,"native-terminal:")||f.calls!=2{t.Fatal(proof,e,f.calls)}
 s.mu.Lock();defer s.mu.Unlock();if len(s.prompts)!=1||s.interrupts!=0{t.Fatal("observer dispatched mutation")}
}

type terminalRetireFixture struct{terminalFixture;verify bool}
func(f *terminalRetireFixture)VerifySeal(context.Context,agentengine.SessionRef,string,[]v2.TerminalWitness,string)error{if !f.verify{return operation.ErrUnknown};return nil}
func TestAdapterRetiresOnlyQuiescentInteractionAfterFullTerminalSeal(t *testing.T){
 for _,kind:=range []string{"permission","form"}{t.Run(kind,func(t *testing.T){
  a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)}
  receipt,e:=a.Submit(ctx,ref,agentengine.SubmitRequest{MessageID:"one",Text:"fresh"});if e!=nil{t.Fatal(e)}
  digest,e:=operation.Digest("uncertain control");if e!=nil{t.Fatal(e)}
  id:=kind+":fixture"
  if _,e=a.Operations.Do(ctx,scope,ref.ConversationID,id,"session."+kind,digest,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},operation.ErrUnknown});!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
  a.Terminal=&terminalFixture{seal:true}
  s.mu.Lock();s.terminal=true;s.mu.Unlock()
  if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);!errors.Is(e,operation.ErrUnknown){t.Fatal("no final seal verifier",e)}
  f:=&terminalRetireFixture{terminalFixture:terminalFixture{seal:true},verify:true};a.Terminal=f
  s.mu.Lock();if kind=="permission"{s.permission=true}else{s.form=true};s.mu.Unlock()
  if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);e==nil{t.Fatal("still pending native interaction")}
  s.mu.Lock();s.permission=false;s.form=false;s.mu.Unlock()
  f.verify=false
  if _,e=a.VerifyTerminal(ctx,ref,"one",receipt);!errors.Is(e,operation.ErrUnknown){t.Fatal("unverified seal",e)}
  f.verify=true
  proof,e:=a.VerifyTerminal(ctx,ref,"one",receipt);if e!=nil||!strings.HasPrefix(proof,"native-terminal:"){t.Fatal(proof,e)}
  record,pending,e:=a.Operations.Pending(scope,ref.ConversationID);if e!=nil||pending||record.Receipt.Certainty!=agentengine.Unknown||record.RetiredTerminal!=proof{t.Fatal(record,pending,e)}
  snap,e:=a.Snapshot(ctx,ref);if e!=nil||snap.RetiredControl!=kind{t.Fatal(snap,e)}
  if _,e=a.Operations.Do(ctx,scope,ref.ConversationID,id,"session."+kind,digest,func()(agentengine.SubmitReceipt,error){t.Fatal("replayed");return agentengine.SubmitReceipt{},nil});!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
  s.mu.Lock();if len(s.prompts)!=1||s.interrupts!=0{s.mu.Unlock();t.Fatal("retirement dispatched mutation")};s.mu.Unlock()
  if next,e:=a.Submit(ctx,ref,agentengine.SubmitRequest{MessageID:"two",Text:"new explicit input"});e!=nil||next.Certainty!=agentengine.Accepted{t.Fatal(next,e)}
  s.mu.Lock();defer s.mu.Unlock();if len(s.prompts)!=2||s.prompts[1]["text"]!="new explicit input"{t.Fatal("new input was not independent")}
 })}
}
