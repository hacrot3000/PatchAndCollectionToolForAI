package server

import (
 "context"
 "os"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
)
func TestExternalMCPCallerCannotCrossPrimaryRun(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)};defer g.Close()
 ref:=gateRef(t.TempDir(),"one")
 if _,e=g.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m1",Text:"first"});e!=nil{t.Fatal(e)}
 defer func(){_ = g.Settle(ctx,ref,"m1");_ = g.Settle(ctx,ref,"m2")}()
 key,e:=externalRunKey(ref,"m1");if e!=nil{t.Fatal(e)}
 p:=mcpbridge.CallerProof{Ref:ref,RunKey:key,ExpiresAt:time.Now().Add(time.Minute).Unix()}
 if e=g.verifyMCPCaller(ctx,p);e!=nil{t.Fatal(e)}
 child:=p;child.Ref.ExternalID="ses_child";if e=g.verifyMCPCaller(ctx,child);e==nil{t.Fatal("unbound child")}
 expired:=p;expired.ExpiresAt=time.Now().Add(-time.Second).Unix();if e=g.verifyMCPCaller(ctx,expired);e==nil{t.Fatal("expired")}
 if e=g.Settle(ctx,ref,"m1");e!=nil{t.Fatal(e)}
 if _,e=g.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m2",Text:"second"});e!=nil{t.Fatal(e)}
 if e=g.verifyMCPCaller(ctx,p);e==nil{t.Fatal("stale caller crossed primary run")}
 p.RunKey,e=externalRunKey(ref,"m2");if e!=nil{t.Fatal(e)}
 if e=g.verifyMCPCaller(ctx,p);e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m2");e!=nil{t.Fatal(e)}
}
