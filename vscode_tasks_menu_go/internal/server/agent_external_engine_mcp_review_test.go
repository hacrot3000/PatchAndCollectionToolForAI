package server

import (
 "context"
 "errors"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
)
type mcpReviewFixtureResolver struct{pin string}
func(r *mcpReviewFixtureResolver)ResolveMCPReview(context.Context,agentengine.SessionRef,agentengine.MCPRequest)(ExternalMCPReviewTarget,error){return ExternalMCPReviewTarget{"fixture target",r.pin},nil}
func TestExternalMCPReviewRequiresExactOwnerDecision(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)}
 defer g.Close()
 ref:=gateRef(t.TempDir(),"one")
 if _,e=g.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 reviewRoot:=t.TempDir();if e=os.Chmod(reviewRoot,0700);e!=nil{t.Fatal(e)}
 resolver:=&mcpReviewFixtureResolver{strings.Repeat("a",64)}
 store,e:=OpenExternalMCPReviews(reviewRoot,g,resolver);if e!=nil{t.Fatal(e)}
 id:="tdmcp_"+strings.Repeat("b",64);req:=agentengine.MCPRequest{OperationID:id,Tool:"ssh_execute",Arguments:[]byte(`{"profile_id":"fixture","command":"echo fixture"}`)}
 if e=store.prepare(ctx,ref,req);!errors.Is(e,mcpbridge.ErrReviewRequired){t.Fatal(e)}
 views,e:=store.ListReviews(ctx,ref);if e!=nil||len(views)!=1{t.Fatal(views,e)}
 yes:=true;decision:=agentengine.MCPReviewDecision{ID:id,Fingerprint:views[0].Fingerprint,Allow:&yes}
 if e=store.DecideReview(ctx,ref,decision);e==nil{t.Fatal("missing egress consent")}
 decision.ConfirmResult=true
 wrong:=ref;wrong.ConversationID="other";if e=store.DecideReview(ctx,wrong,decision);e==nil{t.Fatal("foreign approval")}
 if e=store.DecideReview(ctx,ref,decision);e!=nil{t.Fatal(e)}
 if e=store.ConsumeReview(ctx,ref,req);e==nil{t.Fatal("no durable effect intent")}
 changed:=req;changed.Arguments=[]byte(`{"profile_id":"fixture","command":"echo other"}`);if e=store.prepare(ctx,ref,changed);e==nil{t.Fatal("changed script")}
 if e=g.BeginEffect(ctx,ref,req);e!=nil{t.Fatal(e)}
 if e=store.ConsumeReview(ctx,ref,req);e!=nil{t.Fatal(e)}
 if e=store.ConsumeReview(ctx,ref,req);e==nil{t.Fatal("approval replay")}
 if e=store.DecideReview(ctx,ref,decision);e==nil{t.Fatal("second decision")}
 if e=g.FinishEffect(ctx,ref,id,req.Tool,agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted});e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
}
