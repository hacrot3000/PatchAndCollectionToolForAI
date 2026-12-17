package server

import (
 "context"
 "os"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)
func TestExternalMCPReviewBindsCERAndRejectsExitOnly(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)};defer g.Close()
 ref:=gateRef(t.TempDir(),"one")
 if _,e=g.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 id:="tdmcp_"+strings.Repeat("d",64)
 block,e:=externalSSHBlock(id,"fixture","echo fixture");if e!=nil{t.Fatal(e)}
 scope:=commandrequest.Scope{Owner:"local",ProjectID:ref.Scope.NativeUUID,Workspace:ref.Scope.WorkspaceRoot,Generation:"gen",SessionID:ref.ConversationID,CallID:id,TargetRevision:"rev",TargetLabel:"fixture"}
 digest,e:=commandrequest.ApprovalDigest(scope,block);if e!=nil{t.Fatal(e)}
 binding:=ExternalSSHReviewBinding{OperationID:id,ApprovalDigest:digest,Scope:scope,Block:block}
 pin,e:=sshReviewTargetPin(binding);if e!=nil{t.Fatal(e)}
 reviewRoot:=t.TempDir();if e=os.Chmod(reviewRoot,0700);e!=nil{t.Fatal(e)}
 store,e:=OpenExternalMCPReviews(reviewRoot,g,&mcpReviewFixtureResolver{pin});if e!=nil{t.Fatal(e)}
 req:=agentengine.MCPRequest{OperationID:id,Tool:"ssh_execute",Arguments:[]byte(`{"profile_id":"fixture","command":"echo fixture"}`)}
 _=store.prepare(ctx,ref,req)
 views,e:=store.ListReviews(ctx,ref);if e!=nil||len(views)!=1{t.Fatal(views,e)}
 yes:=true;if e=store.DecideReview(ctx,ref,agentengine.MCPReviewDecision{ID:id,Fingerprint:views[0].Fingerprint,Allow:&yes,ConfirmResult:true});e!=nil{t.Fatal(e)}
 if e=g.BeginEffect(ctx,ref,req);e!=nil{t.Fatal(e)}
 if e=store.ConsumeReview(ctx,ref,req);e!=nil{t.Fatal(e)}
 entry,e:=store.BeginApprovedSSH(ctx,ref,binding);if e!=nil{t.Fatal(e)}
 if _,e=store.BeginApprovedSSH(ctx,ref,binding);e==nil{t.Fatal("second CER begin")}
 if e=store.CheckApprovedSSH(ctx,ref,binding,entry);e!=nil{t.Fatal(e)}
 exit:=0;receipt:=commandrequest.ExecutionReceipt{Status:commandrequest.Success,ExitCode:&exit,StartedAt:entry.StartedAt,EndedAt:time.Now()}
 receipt.Console,e=receipt.Archive.Project(block.Capture);if e!=nil{t.Fatal(e)}
 if settled,e:=store.FinishApprovedSSH(ctx,ref,binding,entry,receipt);e==nil||settled{t.Fatal("exit-only proof accepted")}
 saved,e:=store.read(id);if e!=nil||saved.CER==nil||saved.CER.Entries[0].Status!=commandrequest.Success||saved.SSHSettled{t.Fatal(saved,e)}
 if e=store.AuthorizeSSHResult(ctx,ref,binding);e==nil{t.Fatal("unsettled result")}
 if e=g.Settle(ctx,ref,"m");e==nil{t.Fatal("unsettled effect released")}
 // Fixture-only cleanup: the fake trusted bridge supplies a settled
 // positive receipt after the assertion. This must not be used in the
 // real backend without authoritative remote settlement proof.
 if e=g.FinishEffect(ctx,ref,id,req.Tool,agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:strings.Repeat("e",64),Correlation:id});e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
}
