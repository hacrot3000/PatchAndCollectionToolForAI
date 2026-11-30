package uce

import (
 "strings"
 "testing"
 "time"
)

func TestSavedRegisterReceiptGateAndReopen(t *testing.T){
 root:=t.TempDir()
 reg,e:=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,Contract:ContractVersion}
 f1,f2:=Ref{Kind:RefFile,ID:"1"},Ref{Kind:RefFile,ID:"2"}
 raw:="first\nkeep\r\nlast\n"
 resolver:=&Resolver{Files:map[Ref]*Snapshot{
  f1:{Ref:f1,Path:"a.go",Bytes:[]byte(raw),SHA256:DigestString(raw),Coverage:Coverage{Full:true}},
  f2:{Ref:f2,Path:"b.go",Bytes:[]byte("b\n"),SHA256:DigestString("b\n"),Coverage:Coverage{Full:true}},
 }}
 proposal,e:=Parse("cut F1:2 @h\npaste @h F2:end\nkeep @h");if e!=nil{t.Fatal(e)}
 res,e:=resolver.Resolve(proposal);if e!=nil{t.Fatal(e)}
 digest:=strings.Repeat("a",64)
 stored,e:=StoreBoundProposal(proposal,digest,"","invocation",strings.Repeat("b",64),strings.Repeat("c",64));if e!=nil{t.Fatal(e)}
 stored.Registers=res.RegisterExports
 ref,e:=reg.RegisterProposal(scope,stored,true);if e!=nil{t.Fatal(e)}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("pending exports were published")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64));e==nil{t.Fatal("unbound receipt published exports")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64),ProposalInvocationBinding{InvocationID:"wrong",ArgumentsSHA256:strings.Repeat("b",64)});e==nil{t.Fatal("foreign invocation published exports")}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("invalid receipt published exports")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64),ProposalInvocationBinding{InvocationID:"invocation",ArgumentsSHA256:strings.Repeat("c",64)});e!=nil{t.Fatal(e)}
 reg,e=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 saved,e:=reg.LoadPublishedRegisters(scope,ref);if e!=nil||string(saved["@h"].Data)!="keep\r\n"{t.Fatalf("saved bytes lost: %v",e)}
 other:=scope;other.SessionID="other";if _,e=reg.LoadPublishedRegisters(other,ref);e==nil{t.Fatal("cross-session register leak")}
 resolver.PublishedRegisters=map[Ref]map[string]SavedRegister{ref:saved}
 next,e:=Parse("paste "+ref.String()+" @h F2:end");if e!=nil{t.Fatal(e)}
 result,e:=resolver.Resolve(next);if e!=nil||string(result.Files["b.go"].Bytes)!="b\nkeep\r\n"{t.Fatalf("repeat paste failed: %v",e)}
}
