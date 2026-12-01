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
 raw:="first\nkeep\r\nlast\n"
 register:=func(path,body,receipt string)Ref{
  t.Helper()
  ref,e:=reg.Register(scope,RefFile,path,[]byte(body),Coverage{ProofVersion:1,Full:true},"native_collect",receipt,false);if e!=nil{t.Fatal(e)}
  b:=ObservationBinding{ObservationSHA256:DigestString(receipt),CatalogSHA256:DigestString(receipt+"cat")}
  if e=reg.BindNativeObservation(scope,receipt,[]Ref{ref},b);e!=nil{t.Fatal(e)}
  if _,e=reg.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{{ObservationBinding:b,RunID:receipt,Attempt:1,PayloadSHA256:DigestString(receipt+"wire"),At:time.Now()}});e!=nil{t.Fatal(e)}
  return ref
 }
 f1,f2:=register("a.go",raw,"r1"),register("b.go","b\n","r2")
 resolver:=&Resolver{Files:map[Ref]*Snapshot{
  f1:{Ref:f1,Path:"a.go",Bytes:[]byte(raw),SHA256:DigestString(raw),Coverage:Coverage{Full:true}},
  f2:{Ref:f2,Path:"b.go",Bytes:[]byte("b\n"),SHA256:DigestString("b\n"),Coverage:Coverage{Full:true}},
 }}
 proposal,e:=Parse("cut "+f1.String()+":2 @h\npaste @h "+f2.String()+":end\nkeep @h");if e!=nil{t.Fatal(e)}
 res,e:=resolver.Resolve(proposal);if e!=nil{t.Fatal(e)}
 digest:=strings.Repeat("a",64)
 stored,e:=StoreBoundProposal(proposal,digest,"","invocation",strings.Repeat("b",64),strings.Repeat("c",64));if e!=nil{t.Fatal(e)}
 stored.Registers=res.RegisterExports
 forged:=*stored
 fake:=stored.Registers["@h"];fake.Data=[]byte("forged\n");fake.SHA256=DigestString("forged\n")
 forged.Registers=map[string]SavedRegister{"@h":fake}
 if _,e=reg.RegisterProposal(scope,&forged,true);e==nil{t.Fatal("forged staged bytes accepted")}
 ref,e:=reg.RegisterProposal(scope,stored,true);if e!=nil{t.Fatal(e)}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("pending exports were published")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64));e==nil{t.Fatal("unbound receipt published exports")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64),ProposalInvocationBinding{InvocationID:"wrong",ArgumentsSHA256:strings.Repeat("b",64),NativeProofSHA256:strings.Repeat("e",64)});e==nil{t.Fatal("foreign invocation published exports")}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("invalid receipt published exports")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64),ProposalInvocationBinding{InvocationID:"invocation",ArgumentsSHA256:strings.Repeat("c",64)});e==nil{t.Fatal("missing native proof accepted")}
 if e=reg.ReleaseSuccessfulProposal(scope,digest,"native-run",strings.Repeat("d",64),ProposalInvocationBinding{InvocationID:"invocation",ArgumentsSHA256:strings.Repeat("c",64),NativeProofSHA256:strings.Repeat("e",64)});e!=nil{t.Fatal(e)}
 reg,e=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 saved,e:=reg.LoadPublishedRegisters(scope,ref);if e!=nil||string(saved["@h"].Data)!="keep\r\n"{t.Fatalf("saved bytes lost: %v",e)}
 // Simulate a legacy/incomplete publication index: receipt and run exist,
 // but exact native proof is missing. Read paths must enforce the same
 // proof requirement as ReleaseSuccessfulProposal, even after reopen.
 doneProof,e:=reg.begin();if e!=nil{t.Fatal(e)}
 proofKey:=keyFor(scope,ref);proofEntry:=reg.refs[proofKey];proofMissing:=proofEntry;proofMissing.TerminalNativeProofSHA256="";reg.refs[proofKey]=proofMissing
 e=reg.saveLocked();doneProof();if e!=nil{t.Fatal(e)}
 reg,e=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("missing native publication proof accepted after reopen")}
 // Restore the exact original metadata only in this isolated fixture.
 doneProof,e=reg.begin();if e!=nil{t.Fatal(e)}
 reg.refs[proofKey]=proofEntry;e=reg.saveLocked();doneProof();if e!=nil{t.Fatal(e)}
 other:=scope;other.SessionID="other";if _,e=reg.LoadPublishedRegisters(other,ref);e==nil{t.Fatal("cross-session register leak")}
 resolver.PublishedRegisters=map[Ref]map[string]SavedRegister{ref:saved}
 next,e:=Parse("paste "+ref.String()+" @h "+f2.String()+":end");if e!=nil{t.Fatal(e)}
 result,e:=resolver.Resolve(next);if e!=nil||string(result.Files["b.go"].Bytes)!="b\nkeep\r\n"{t.Fatalf("repeat paste failed: %v",e)}
 // A durable child retains detached P bytes, not the old source graph.
 childProgram,e:=Parse("paste "+ref.String()+" @h \"detached.txt\"");if e!=nil{t.Fatal(e)}
 child,e:=StoreBoundProposal(childProgram,DigestString("child-pkg"),"","child",DigestString("raw-child"),DigestString("norm-child"));if e!=nil{t.Fatal(e)}
 otherOwner:=scope;otherOwner.Owner="foreign"
 if _,e=reg.RegisterProposal(otherOwner,child,true);e==nil{t.Fatal("foreign saved register retained")}
 childRef,e:=reg.RegisterProposal(scope,child,true);if e!=nil{t.Fatal(e)}
 done,e:=reg.begin();if e!=nil{t.Fatal(e)}
 for _,id:=range []Ref{f1,f2,ref}{
  k:=keyFor(scope,id);entry:=reg.refs[k];entry.ExpiresAt=time.Now().Add(-time.Minute);reg.refs[k]=entry
 }
 protected:=reg.protectedLocked(nil)
 if !protected[keyFor(scope,ref)]||protected[keyFor(scope,f1)]||protected[keyFor(scope,f2)]{done();t.Fatal("incorrect detached dependency closure")}
 e=reg.saveLocked();done();if e!=nil{t.Fatal(e)}
 reg,e=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 switched:=scope;switched.ProviderID="new-provider";switched.RunID="next-run"
 if saved,e=reg.LoadPublishedRegisters(switched,ref);e!=nil||string(saved["@h"].Data)!="keep\r\n"{t.Fatal("retained P lost on hot switch",e)}
 if _,_,e=reg.Lookup(scope,f1);e==nil{t.Fatal("detached historical F still retained")}
 prior,e:=reg.LoadProposal(scope,ref);if e!=nil{t.Fatal(e)}
 conflict:=*prior;conflict.Terminal=true;conflict.EvidenceVerified=true;conflict.Status="PARTIAL";conflict.NativeRunID="native-run";conflict.MutationState="UNKNOWN"
 done,e=reg.begin();if e!=nil{t.Fatal(e)}
 e=reg.ReplaceProposalLocked(scope,ref,prior,&conflict);done()
 if e==nil{t.Fatal("published receipt overwritten by PARTIAL")}
 // A failed or unknown child remains pinned for investigation but cannot
 // publish exports. Explicit local release of that pin does not refresh P.
 if _,e=reg.LoadPublishedRegisters(scope,childRef);e==nil{t.Fatal("pending child published")}
 if e=reg.Pin(scope,childRef,false);e!=nil{t.Fatal(e)}
 if _,e=reg.LoadPublishedRegisters(scope,ref);e==nil{t.Fatal("expired P revived")}
 staleChild,e:=StoreBoundProposal(childProgram,DigestString("stale-pkg"),"","stale",DigestString("stale"),DigestString("norm-stale"));if e!=nil{t.Fatal(e)}
 if _,e=reg.RegisterProposal(scope,staleChild,true);e==nil{t.Fatal("expired saved register re-pinned")}
}
