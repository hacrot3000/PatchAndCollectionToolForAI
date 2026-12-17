package server

import (
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)
func TestExternalMCPSSHRequiresExactReviewedEntry(t *testing.T){
 op:="tdmcp_"+strings.Repeat("a",64)
 block,e:=externalSSHBlock(op,"profile","echo fixture");if e!=nil{t.Fatal(e)}
 if block.Target.Type!="ssh"||block.Script!="echo fixture"||block.TimeoutSeconds!=30||block.Shell!="sh"{t.Fatal(block)}
 scope:=commandrequest.Scope{Owner:"local",ProjectID:"project",Workspace:"/work",Generation:"gen",SessionID:"conversation",CallID:op,TargetRevision:"rev",TargetLabel:"fixture"}
 digest,e:=commandrequest.ApprovalDigest(scope,block);if e!=nil{t.Fatal(e)}
 binding:=ExternalSSHReviewBinding{OperationID:op,ApprovalDigest:digest,Scope:scope,Block:block}
 ledger,e:=commandrequest.NewLedger(commandrequest.Request{Title:"Review",Reason:"Fixture",Blocks:[]commandrequest.Block{block}},[]commandrequest.Scope{scope});if e!=nil{t.Fatal(e)}
 if e=validateExternalSSHEntry(binding,ledger.Entries[0]);e==nil{t.Fatal("pending proposal executed")}
 if _,e=ledger.Begin(block.ID,scope,ledger.Revision,digest,time.Now());e!=nil{t.Fatal(e)}
 if e=validateExternalSSHEntry(binding,ledger.Entries[0]);e!=nil{t.Fatal(e)}
 wrong:=ledger.Entries[0];wrong.Block.Script="echo different";if e=validateExternalSSHEntry(binding,wrong);e==nil{t.Fatal("changed script")}
 wrong=ledger.Entries[0];wrong.Scope.TargetRevision="different";if e=validateExternalSSHEntry(binding,wrong);e==nil{t.Fatal("changed profile")}
 wrong=ledger.Entries[0];wrong.Status=commandrequest.Unknown;if e=validateExternalSSHEntry(binding,wrong);e==nil{t.Fatal("unknown replay")}
 for _,raw:=range []string{`{"profile_id":"profile","command":"one","command":"two"}`,`{"profile_id":"profile","command":"one","approval":"always"}`}{if _,_,e:=externalMCPSSHArguments([]byte(raw));e==nil{t.Fatal(raw)}}
 if _,e:=externalSSHBlock(op,"../profile","echo fixture");e==nil{t.Fatal("invalid profile")}
}
