package server

import(
 "context"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
func TestExternalMCPEffectFencesTerminalAndReplay(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer g.Close()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 id:="tdmcp_"+strings.Repeat("a",64);req:=agentengine.MCPRequest{OperationID:id,Tool:"run_task",Arguments:[]byte("{}")}
 if e=g.BeginEffect(ctx,ref,req);e!=nil{t.Fatal(e)}
 if e=g.BeginEffect(ctx,ref,req);e==nil{t.Fatal("duplicate effect admitted")}
 if e=g.Settle(ctx,ref,"m");e==nil{t.Fatal("unresolved effect released lease")}
 receipt:=agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:strings.Repeat("b",64),Correlation:id}
 wrong:=ref;wrong.ConversationID="other"
 if e=g.FinishEffect(ctx,wrong,id,"run_task",receipt);e==nil{t.Fatal("foreign completion")}
 // Simulate restart of the ledger reader without releasing the live hold.
 state:=externalRunLedger{Version:1,Records:g.records,Attempts:g.attempts,Effects:g.effects}
 if e=validateExternalMCPEffects(state);e!=nil{t.Fatal(e)}
 key,_:=externalRunKey(ref,"m");if !g.unresolvedMCPEffect(key){t.Fatal(operation.ErrUnknown)}
 if e=g.FinishEffect(ctx,ref,id,"run_task",receipt);e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 if e=g.FinishEffect(ctx,ref,id,"run_task",receipt);e!=nil{t.Fatal("durable receipt replay rejected",e)}
 if e=g.BeginEffect(ctx,ref,req);e==nil{t.Fatal("replay executed")}
}
