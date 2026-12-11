package commandrequest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestArchiveReviewAfterReload(t *testing.T){
	r,s:=fixture()
	l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
	d,_:=ApprovalDigest(s,r.Blocks[0])
	now:=time.Now().UTC()
	if _,err=l.Begin("cmd1",s,l.Revision,d,now);err!=nil{t.Fatal(err)}
	var console Console
	_,_=console.Write([]byte("begin\nsecret=example\nmiddle\nend\n"))
	console.Finish()
	a,err:=console.Snapshot();if err!=nil{t.Fatal(err)}
	p,err:=a.Project(r.Blocks[0].Capture);if err!=nil{t.Fatal(err)}
	exit:=0
	if err=l.FinishReceipt("cmd1",s,l.Revision,ExecutionReceipt{Status:Success,ExitCode:&exit,Console:p,Archive:a,EndedAt:now.Add(time.Second)});err!=nil{t.Fatal(err)}
	raw,err:=json.Marshal(l);if err!=nil{t.Fatal(err)}
	var restored Ledger
	if err=json.Unmarshal(raw,&restored);err!=nil{t.Fatal(err)}
	if err=restored.ReviewConsole("cmd1",s,restored.Revision,Capture{Mode:"head",Lines:2},[]string{"example"},false,"checked");err!=nil{t.Fatal(err)}
	result,err:=restored.Preview("owner note");if err!=nil{t.Fatal(err)}
	if !ValidSubmission(r,result)||result.Results[0].Console.Console!="begin\nsecret=[REDACTED]\n"||!result.Results[0].ConsoleRedacted{t.Fatalf("unexpected reviewed output: %+v",result)}
	out,hash,err:=SubmissionBytes(result);if err!=nil{t.Fatal(err)}
	if strings.Contains(string(out),"example")||strings.Contains(string(out),"middle")||strings.Contains(string(out),"TargetRevision"){t.Fatal("private archive leaked")}
	if _,err=restored.SealSubmission(s,restored.Revision,"different",hash);err==nil{t.Fatal("stale preview admitted")}
	if err=restored.ReviewConsole("cmd1",s,restored.Revision,Capture{Mode:"tail",Lines:1},nil,true,"omit");err!=nil{t.Fatal(err)}
	result,err=restored.Preview("");if err!=nil||!ValidSubmission(r,result)||!result.Results[0].ConsoleOmitted||result.Results[0].Console!=nil{t.Fatal("omit failed",err)}
	if _,err=restored.Begin("cmd1",s,restored.Revision,d,now);err==nil{t.Fatal("console review reopened execution")}
}

func TestArchiveRejectsInconsistentOverlap(t *testing.T){
	var c Console
	_,_=c.Write([]byte("a\nb\n"))
	c.Finish()
	a,err:=c.Snapshot();if err!=nil{t.Fatal(err)}
	a.Tail[0].Text="tampered\n"
	if _,err=a.Project(Capture{Mode:"full"});err==nil{t.Fatal("mismatched archive accepted")}
}

func TestSubmissionCannotClaimRejectedExecution(t *testing.T){
	r,s:=fixture()
	l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
	if err=l.Reject("cmd1",s,l.Revision,"declined",time.Now());err!=nil{t.Fatal(err)}
	p,err:=l.Preview("");if err!=nil||!ValidSubmission(r,p){t.Fatal(err)}
	p.Results[0].ExecutedScript="echo not executed"
	if ValidSubmission(r,p){t.Fatal("forged execution accepted")}
}
