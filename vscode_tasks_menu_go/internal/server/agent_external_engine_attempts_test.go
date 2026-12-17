package server

import("context";"os";"strings";"testing";"errors";"bletonfc/vscode_tasks_menu/internal/agentengine";"bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress";"bletonfc/vscode_tasks_menu/internal/agentengine/operation")
func TestExternalProviderAttemptDurableBeforeDispatch(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{terminal:true};gate,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 ref:=gateRef(t.TempDir(),"one");grant:=egress.Grant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration}
 engine:=&externalGateEngine{};if _,e=gate.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"private prompt"});e!=nil{t.Fatal(e)}
 pinned,release,e:=gate.beginProviderRequest(ctx,grant);if e!=nil{t.Fatal(e)}
 digest:=strings.Repeat("a",64);finish,e:=gate.beginProviderAttempt(pinned,grant,digest);if e!=nil{t.Fatal(e)}
 raw,e:=os.ReadFile(root+"/primary-runs.json");if e!=nil||!strings.Contains(string(raw),digest)||!strings.Contains(string(raw),"sending")||strings.Contains(string(raw),"private prompt"){t.Fatal(e)}
 if _,e=gate.beginProviderAttempt(pinned,grant,digest);e==nil{t.Fatal("second transport attempt admitted")}
 if e=finish(egress.AttemptOutcome{HTTPStatus:200,Complete:true});e!=nil{t.Fatal(e)};release()
 if e=gate.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)};if e=gate.Close();e!=nil{t.Fatal(e)}
 gate,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)};defer gate.Close()
 if len(gate.attempts)!=1{t.Fatal("attempt evidence lost")};for _,a:=range gate.attempts{if a.State!="response_complete"{t.Fatal(a)}}
}
func TestExternalProviderUnknownAttemptSurvivesRestart(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{terminal:true};gate,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 ref:=gateRef(t.TempDir(),"one");grant:=egress.Grant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration}
 engine:=&externalGateEngine{};if _,e=gate.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 pinned,release,e:=gate.beginProviderRequest(ctx,grant);if e!=nil{t.Fatal(e)}
 if _,e=gate.beginProviderAttempt(pinned,grant,strings.Repeat("b",64));e!=nil{t.Fatal(e)};release()
 if e=gate.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 for _,h:=range gate.holds{h.release()};gate.unlockLedger();gate.closed=true
 gate,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 defer func(){for _,h:=range gate.holds{h.release()};gate.unlockLedger()}()
 if e=gate.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown)||engine.calls!=1{t.Fatal(e,engine.calls)}
}
