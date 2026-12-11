package reviewedshell

import (
 "encoding/json"
 "strings"
 "testing"
)

func example() Proposal {
 return Proposal{Blocks: []Block{
  {ID:"discover", Title:"Find master", Reason:"Inspect current process",
   Target:Target{Kind:"ssh", ProfileID:"m3-local1"}, Script:"ps -eo pid,ppid,args", TimeoutSeconds:30,
   Console:Console{Mode:"full"}},
  {ID:"inspect", Title:"Inspect binary", Reason:"Compare running binary",
   Target:Target{Kind:"ssh", ProfileID:"m3-local1"}, Script:"readlink /proc/\"$TD_INPUT_PID\"/exe", TimeoutSeconds:30,
   Console:Console{Mode:"tail",Lines:20}, DependsOn:[]string{"discover"},
   Parameters:[]Parameter{{Name:"TD_INPUT_PID",Kind:"positive_integer",FromBlock:"discover",Prompt:"Confirm the current master PID"}}},
 }}
}

func TestProposal(t *testing.T) {
 p:=example()
 raw,_:=json.Marshal(p)
 if _,err:=Parse(string(raw));err!=nil { t.Fatal(err) }
 cases:=[]func(*Proposal){
  func(p *Proposal){p.Blocks[0].DependsOn=[]string{"inspect"}},
  func(p *Proposal){p.Blocks[1].ID="discover"},
  func(p *Proposal){p.Blocks[0].Target.Kind="local"},
  func(p *Proposal){p.Blocks[1].Parameters[0].Name="BASH_ENV"},
  func(p *Proposal){p.Blocks[1].DependsOn=nil},
  func(p *Proposal){p.Blocks[1].Console.Lines=0},
  func(p *Proposal){p.Blocks[0].TimeoutSeconds=0},
 }
 for i,mutate:=range cases {
  q:=example();mutate(&q)
  if q.Validate()==nil { t.Fatalf("invalid case %d accepted",i) }
 }
 if _,err:=Parse(string(raw)+" {}");err==nil {t.Fatal("extra JSON accepted")}
 if _,err:=Parse(strings.Replace(string(raw),"\"blocks\"","\"unknown\"",1));err==nil {t.Fatal("unknown field accepted")}
}

func TestApprovalDependencyBinding(t *testing.T) {
 b:=example().Blocks[1]
 d:=strings.Repeat("a",64)
 binding:=Binding{Owner:"local",ProjectID:"project",WorkspaceID:"worktree",ConversationID:"chat",CallID:"call",ArgumentsSHA256:d,TargetSHA256:d}
 inputs:=map[string]string{"TD_INPUT_PID":"95825"}
 receipts:=map[string]DependencyReceipt{"discover":{BlockID:"discover",Status:"succeeded",ReceiptSHA256:d}}
 if Ready(b,nil) {t.Fatal("missing dependency released")}
 if _,err:=ApprovalDigest(binding,b,inputs,nil);err==nil {t.Fatal("missing dependency accepted")}
 a,err:=ApprovalDigest(binding,b,inputs,receipts);if err!=nil {t.Fatal(err)}
 inputs["TD_INPUT_PID"]="12345"
 z,err:=ApprovalDigest(binding,b,inputs,receipts);if err!=nil||z==a {t.Fatal("PID not bound")}
 binding.TargetSHA256=strings.Repeat("b",64)
 z2,err:=ApprovalDigest(binding,b,inputs,receipts);if err!=nil||z2==z {t.Fatal("target not bound")}
 inputs["TD_INPUT_PID"]="1; echo injected"
 if _,err:=ApprovalDigest(binding,b,inputs,receipts);err==nil {t.Fatal("shell text accepted as integer")}
 receipts["discover"]=DependencyReceipt{BlockID:"discover",Status:"unknown",ReceiptSHA256:d}
 if Ready(b,receipts) {t.Fatal("unknown dependency released")}
}

func TestConsole(t *testing.T) {
 raw:="a\nb\nc"
 for _,tc:=range []struct{mode string;n int;want string;truncated bool}{
  {"full",0,raw,false},{"head",2,"a\nb\n",true},{"tail",2,"b\nc",true},
 } {
  got,err:=SelectConsole(raw,Console{Mode:tc.mode,Lines:tc.n},false)
  if err!=nil||got.Text!=tc.want||got.Truncated!=tc.truncated||got.TotalLines!=3 {t.Fatalf("%+v %v",got,err)}
 }
 got,err:=SelectConsole("a\n",Console{Mode:"full"},true)
 if err!=nil||!got.Truncated||got.TotalLines!=1 {t.Fatal("overflow or line count lost")}
}
