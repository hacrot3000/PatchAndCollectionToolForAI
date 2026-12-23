package server

import(
 "context"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "path/filepath"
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

func TestExternalMCPEffectRecoversDurableJournalBeforeTerminalRelease(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};auth:=&externalCatalogAuth{};g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 defer func(){if g==nil{return};if e:=g.Close();e!=nil{for _,h:=range g.holds{h.release()};if g.unlockLedger!=nil{g.unlockLedger()}}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(filepath.Join(root,"bindings"));if e!=nil{t.Fatal(e)}
 jdir,rdir:=filepath.Join(root,"journal"),filepath.Join(root,"results");for _,dir:=range []string{jdir,rdir}{if e=os.Mkdir(dir,0700);e!=nil{t.Fatal(e)}}
 journal,e:=operation.Open(jdir);if e!=nil{t.Fatal(e)};receipts,e:=mcpbridge.OpenReceipts(rdir);if e!=nil{t.Fatal(e)}
 bridge:=&mcpbridge.Bridge{Journal:journal,Receipts:receipts}
 backendHash,e:=operation.Digest(struct{Ref agentengine.SessionRef;ID string}{ref,"model-operation"});if e!=nil{t.Fatal(e)}
 backend:="tdmcp_"+backendHash;req:=agentengine.MCPRequest{OperationID:backend,Tool:"project_info",Arguments:[]byte("{}")}
 res,e:=operation.Digest([]string{ref.ConversationID,ref.ExternalID});if e!=nil{t.Fatal(e)};res="mcp:"+res
 digest,e:=operation.Digest(req);if e!=nil{t.Fatal(e)}
 if _,e=journal.Do(ctx,ref.Scope,res,"model-operation","mcp:project_info",digest,func()(agentengine.SubmitReceipt,error){
  if e=g.BeginEffect(ctx,ref,req);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e}
  hash,e:=receipts.Put(ref,"model-operation","project_info",[]byte(`{"ok":true}`));if e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e}
  return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:hash,Correlation:backend},nil
 });e!=nil{t.Fatal(e)}
 // Simulate host exit after both private result and journal were committed
 // but before FinishEffect reached the primary run ledger.
 for _,hold:=range g.holds{hold.release()};g.unlockLedger();g.closed=true
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e==nil{t.Fatal("unresolved effect released reservation")}
 if n,e:=g.recoverDurableMCPEffects(ctx,bindings,bridge);e!=nil||n!=0{t.Fatal("recovered without binding",n,e)}
 if e=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 if n,e:=g.recoverDurableMCPEffects(ctx,bindings,bridge);e!=nil||n!=1{t.Fatal(n,e)}
 if n,e:=g.recoverDurableMCPEffects(ctx,bindings,bridge);e!=nil||n!=0{t.Fatal("duplicate",n,e)}
 if len(g.holds)!=1||engine.calls!=1{t.Fatal("recovery dispatched or prematurely released primary")}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
}
