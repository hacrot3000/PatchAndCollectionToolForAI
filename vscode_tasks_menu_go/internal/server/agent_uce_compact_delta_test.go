package server

import (
 "strings"
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPVerifiedDeltaMissingBaseIsUnknown(t *testing.T){
 dir:=t.TempDir();reg,e:=uce.NewRegistry(dir,time.Hour,16);if e!=nil{t.Fatal(e)}
 scope:=uce.RegistryScope{Owner:"o",SessionID:"s",Workspace:dir,ProjectID:"p",ProjectKey:"k",Contract:uce.ContractVersion}
 before,after:="a\nb\n","a\nc\n";size:=len(before)
 proof:=&ucePostState{Files:[]ucePostFile{{Path:"a.txt",Action:"modify",Before:uceTargetState{Size:&size,SHA256:uce.DigestString(before)}}}}
 ops:=map[string]ucePostOp{"a.txt":{Content:&after}}
 if v:=agentUCEVerifiedDelta(reg,scope,proof,ops);!strings.Contains(v,"counted=0 unknown=1"){t.Fatal(v)}
 ref,e:=reg.Register(scope,uce.RefFile,"a.txt",[]byte(before),uce.Coverage{ProofVersion:1,Full:true,Digest:uce.DigestString(before)},"native_collect","r",false);if e!=nil{t.Fatal(e)}
 binding:=uce.ObservationBinding{ObservationSHA256:uce.DigestString("obs"),CatalogSHA256:uce.DigestString("cat")}
 if e=reg.BindNativeObservation(scope,"r",[]uce.Ref{ref},binding);e!=nil{t.Fatal(e)}
 if v:=agentUCEVerifiedDelta(reg,scope,proof,ops);!strings.Contains(v,"unknown=1"){t.Fatal("undelivered base: "+v)}
 if _,e=reg.ConfirmHistoricalDelivery(scope,[]uce.DeliveryEvidence{{ObservationBinding:binding,RunID:"r",Attempt:1,PayloadSHA256:uce.DigestString("wire"),At:time.Now().UTC()}});e!=nil{t.Fatal(e)}
 if v:=agentUCEVerifiedDelta(reg,scope,proof,ops);!strings.Contains(v,"counted=1 unknown=0 rows +1 -1"){t.Fatal(v)}
 scope.SessionID="foreign"
 if v:=agentUCEVerifiedDelta(reg,scope,proof,ops);!strings.Contains(v,"unknown=1"){t.Fatal("foreign base: "+v)}
}
