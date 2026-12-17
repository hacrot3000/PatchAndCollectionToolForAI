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
