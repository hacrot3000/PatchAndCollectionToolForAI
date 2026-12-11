package commandrequest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func fixture() (Request,Scope) {
	b:=Block{ID:"cmd1",Title:"inspect",Target:Target{Type:"local"},Shell:"bash",Script:"printf 'ok\n'",TimeoutSeconds:30,Capture:Capture{Mode:"full"}}
	return Request{Title:"inspect",Reason:"check",Blocks:[]Block{b}},Scope{Owner:"alice",ProjectID:"p",Workspace:"/work",Generation:"g1",SessionID:"s",CallID:"c",TargetRevision:"rev1"}
}

func TestParseAndBinding(t *testing.T){
	r,s:=fixture()
	raw,_:=json.Marshal(r)
	if _,err:=Parse(string(raw));err!=nil{t.Fatal(err)}
	for _,bad:=range []string{
		string(raw)+" {}",
		strings.Replace(string(raw),`"type":"local"`,`"type":"ssh","type":"local"`,1),
		strings.Replace(string(raw),`"type":"local"`,`"type":"local","profile_id":"p"`,1),
		strings.Replace(string(raw),`"shell":"bash"`,`"shell":"arbitrary"`,1),
		strings.Replace(string(raw),`"mode":"full"`,`"mode":"tail"`,1),
		strings.Replace(string(raw),`"timeout_seconds":30`,`"timeout_seconds":0`,1),
		strings.Replace(string(raw),`"id":"cmd1"`,`"id":"cmd1","unknown":true`,1),
	}{
		if _,err:=Parse(bad);err==nil{t.Errorf("accepted invalid proposal: %s",bad)}
	}
	a,err:=ApprovalDigest(s,r.Blocks[0]);if err!=nil{t.Fatal(err)}
	for _,mutate:=range []func(*Scope,*Block){
		func(s *Scope,b *Block){s.Owner="bob"},
		func(s *Scope,b *Block){s.Generation="g2"},
		func(s *Scope,b *Block){s.TargetRevision="rev2"},
		func(s *Scope,b *Block){b.Script+="\ntrue"},
		func(s *Scope,b *Block){b.Target=Target{Type:"ssh",ProfileID:"server"}},
	}{
		scope,b:=s,r.Blocks[0];mutate(&scope,&b)
		d,err:=ApprovalDigest(scope,b);if err!=nil||d==a{t.Fatalf("binding did not change: %v",err)}
	}
}

func TestConsoleProjection(t *testing.T){
	var c Console
	for _,s:=range []string{"a\nb","\nc\n","d"}{if _,err:=c.Write([]byte(s));err!=nil{t.Fatal(err)}}
	if _,err:=c.Project(Capture{Mode:"full"});err==nil{t.Fatal("running console exposed as final")}
	c.Finish()
	for _,tc:=range []struct{spec Capture;want string;lines int;truncated bool}{
		{Capture{Mode:"full"},"a\nb\nc\nd",4,false},
		{Capture{Mode:"head",Lines:2},"a\nb\n",2,true},
		{Capture{Mode:"tail",Lines:2},"c\nd",2,true},
		{Capture{Mode:"head_tail",HeadLines:1,TailLines:1},"a\nd",2,true},
		{Capture{Mode:"head_tail",HeadLines:3,TailLines:3},"a\nb\nc\nd",4,false},
	}{
		got,err:=c.Project(tc.spec)
		if err!=nil||got.Console!=tc.want||got.TotalLines!=4||got.ReturnedLines!=tc.lines||got.Truncated!=tc.truncated{t.Fatalf("%+v: %+v %v",tc.spec,got,err)}
	}
	if _,err:=c.Write([]byte("extra"));err==nil{t.Fatal("write after finish")}
}

func TestConsoleBounded(t *testing.T){
	var c Console
	for i:=0;i<MaxCaptureLines+10;i++{_,_ = c.Write([]byte("line\n"))}
	_,_=c.Write([]byte(strings.Repeat("x",MaxConsoleLineBytes+20)+"\nend\n"))
	c.Finish()
	full,_:=c.Project(Capture{Mode:"full"})
	tail,_:=c.Project(Capture{Mode:"tail",Lines:2})
	if !full.Truncated||!tail.Truncated||tail.ReturnedLines!=2||!strings.HasSuffix(tail.Console,"end\n")||len(tail.Console)>MaxConsoleLineBytes+10{t.Fatalf("unexpected bounded capture: %+v",tail)}
}

func TestLedgerOneShotAndSend(t *testing.T){
	r,s:=fixture()
	b:=r.Blocks[0];b.ID="cmd2";b.Target=Target{Type:"ssh",ProfileID:"host"};r.Blocks=append(r.Blocks,b)
	ss:=s;ss.TargetRevision="ssh1"
	l,err:=NewLedger(r,[]Scope{s,ss});if err!=nil{t.Fatal(err)}
	if _,err:=l.Preview("");err==nil{t.Fatal("unresolved preview")}
	now:=time.Unix(100,0)
	digest,_:=ApprovalDigest(s,r.Blocks[0])
	foreign:=s;foreign.Owner="bob"
	if _,err:=l.Begin("cmd1",foreign,l.Revision,digest,now);err==nil{t.Fatal("foreign approval")}
	edit:=r.Blocks[0];edit.Script="echo edited"
	if err:=l.Edit("cmd1",s,l.Revision,edit);err!=nil{t.Fatal(err)}
	if _,err:=l.Begin("cmd1",s,l.Revision,digest,now);err==nil{t.Fatal("old script approved")}
	digest,_=ApprovalDigest(s,edit)
	if _,err:=l.Begin("cmd1",s,l.Revision,digest,now);err!=nil{t.Fatal(err)}
	if _,err:=l.Begin("cmd1",s,l.Revision,digest,now);err==nil{t.Fatal("duplicate execution")}
	d2,_:=ApprovalDigest(ss,b)
	if _,err:=l.Begin("cmd2",ss,l.Revision,d2,now);err==nil{t.Fatal("parallel execution")}
	exit:=0
	if err:=l.Finish("cmd1",s,l.Revision,Success,&exit,nil,now.Add(time.Second));err!=nil{t.Fatal(err)}
	if err:=l.Reject("cmd2",ss,l.Revision,"not required",now);err!=nil{t.Fatal(err)}
	p,err:=l.Preview("note");if err!=nil{t.Fatal(err)}
	if p.Results[0].ExecutedScript!="echo edited"||p.Results[1].ExecutedScript!=""||p.Results[1].Status!=Rejected{t.Fatalf("bad result %+v",p)}
	_,h,err:=SubmissionBytes(p);if err!=nil{t.Fatal(err)}
	if _,err:=l.SealSubmission(s,l.Revision,"changed",h);err==nil{t.Fatal("unreviewed note sent")}
	if _,err:=l.SealSubmission(s,l.Revision,"note",h);err!=nil{t.Fatal(err)}
	if _,err:=l.SealSubmission(s,l.Revision,"note",h);err==nil{t.Fatal("duplicate send")}
}

func TestRecoveryNeverReplays(t *testing.T){
	r,s:=fixture()
	l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
	now:=time.Now();d,_:=ApprovalDigest(s,r.Blocks[0])
	if _,err:=l.Begin("cmd1",s,l.Revision,d,now);err!=nil{t.Fatal(err)}
	if !l.Recover(now)||l.Recover(now){t.Fatal("bad recovery transition")}
	if _,err:=l.Begin("cmd1",s,l.Revision,d,now);err==nil{t.Fatal("replay")}
	if _,err:=l.Preview("");err==nil{t.Fatal("unacknowledged unknown")}
	if err:=l.AcknowledgeUnknown("cmd1",s,l.Revision,"remote outcome unknown");err!=nil{t.Fatal(err)}
	if _,err:=l.Preview("");err!=nil{t.Fatal(err)}
}
