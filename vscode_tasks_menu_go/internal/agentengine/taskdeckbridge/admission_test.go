package taskdeckbridge

import (
 "context"
 "errors"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type rejectionFixtureEngine struct{*fakeEngine}
func(f *rejectionFixtureEngine)Submit(ctx context.Context,ref agentengine.SessionRef,r agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){
 if r.Text=="busy"{return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},errors.New("private workspace admission details")}
 return f.fakeEngine.Submit(ctx,ref,r)
}
func TestExternalSubmitDefiniteRejectionIsNotUnknown(t *testing.T){
 a,base:=fixture(t)
 f:=&rejectionFixtureEngine{base}
 a.Registry=agentengine.NewRegistry()
 if e:=a.Registry.Register(f);e!=nil{t.Fatal(e)}
 if e:=a.Registry.Enable(f.ID(),true);e!=nil{t.Fatal(e)}
 p:=ExternalPrefix+"ext_1234567890123456"
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 w:=request(a,"POST",p+"/messages",`{"message_id":"one","text":"busy"}`,"owner")
 if w.Code!=200||!strings.Contains(w.Body.String(),"\"certainty\":\"not_accepted\"")||strings.Contains(w.Body.String(),"private")||base.submits!=0{t.Fatal(w.Code,w.Body,base.submits)}
 w=request(a,"POST",p+"/messages",`{"message_id":"two","text":"fresh"}`,"owner")
 if w.Code!=202||base.submits!=1{t.Fatal(w.Code,w.Body,base.submits)}
 w=request(a,"POST",p+"/messages",`{"message_id":"three","text":"lost"}`,"owner")
 if w.Code!=409||!strings.Contains(w.Body.String(),"\"certainty\":\"unknown\""){t.Fatal(w.Code,w.Body)}
}
