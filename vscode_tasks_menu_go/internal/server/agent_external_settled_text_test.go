package server

import(
 "context"
 "errors"
 "os"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type settledTextGateEngine struct{externalGateEngine;reads int;during func();rows []agentengine.SettledTextRow}
func(e *settledTextGateEngine)ReadSettledText(_ context.Context,_ agentengine.SessionRef,accepted []string)([]agentengine.SettledTextRow,error){
 e.reads++;if len(accepted)!=1||accepted[0]!="msg_native"{return nil,agentengine.ErrScope};if e.during!=nil{e.during()};return e.rows,nil
}
func TestExternalSettledHistoryRequiresProofAndFencesDispatch(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)}
 ref:=gateRef(t.TempDir(),"source");engine:=&settledTextGateEngine{rows:[]agentengine.SettledTextRow{{Role:"user",Text:"question"},{Role:"assistant",Text:"answer"}}}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 if _,e=g.ReadSettledHistory(ctx,engine,ref);!errors.Is(e,agentengine.ErrUnsupported)||engine.reads!=0{t.Fatal(e)}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"question"});e!=nil{t.Fatal(e)}
 if _,e=g.ReadSettledHistory(ctx,engine,ref);!errors.Is(e,errExternalRunBusy)||engine.reads!=0{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 engine.during=func(){if _,e:=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"new",Text:"later"});e==nil{t.Fatal("history read allowed execution")}}
 history,e:=g.ReadSettledHistory(ctx,engine,ref);if e!=nil||history.Coverage!=agentengine.SettledRootTextCoverage||len(history.Fingerprint)!=64||len(history.Rows)!=2||engine.calls!=1{t.Fatal(history,e)}
 engine.during=nil
 if _,e=g.Enqueue(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"queued",Text:"later"});e!=nil{t.Fatal(e)}
 if _,e=g.ReadSettledHistory(ctx,engine,ref);!errors.Is(e,errExternalRunBusy){t.Fatal(e)}
 if _,e=g.CancelQueued(ctx,ref,"queued");e!=nil{t.Fatal(e)}
 engine.rows=[]agentengine.SettledTextRow{{Role:"assistant",Text:`{"api_key":"secret_fixture"}`}}
 if _,e=g.ReadSettledHistory(ctx,engine,ref);!errors.Is(e,agentengine.ErrScope){t.Fatal("known secret released",e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}
