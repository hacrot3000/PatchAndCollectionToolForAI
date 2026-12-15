package server

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
 "os"
 "path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/sshprofile"
)

const cerFixture = `{"title":"Inspect local fixture","reason":"Confirm manually reviewed evidence","blocks":[{"id":"one","title":"Inspect","target":{"type":"local"},"shell":"sh","script":"printf 'first\\nsecret=fixture\\nlast\\n'","timeout_seconds":10,"capture":{"mode":"full"}},{"id":"two","title":"Optional check","target":{"type":"local"},"shell":"sh","script":"printf 'must not run\\n'","timeout_seconds":10,"capture":{"mode":"full"}}]}`

func TestCommandRequestActualWireAdmission(t *testing.T){
	for _,tc:=range []struct{wire string;want bool}{
		{`{"tools":[{"type":"function","name":"taskdeck_request_command_execution"}]}`,true},
		{`{"tools":[{"type":"function","function":{"name":"taskdeck_request_command_execution"}}]}`,true},
		{`{"instructions":"taskdeck_request_command_execution"}`,false},
		{`{"tools":[{"type":"function","name":"taskdeck_request_command_execution"},{"type":"function","name":"taskdeck_request_command_execution"}]}`,false},
	}{
		if commandRequestAdvertised([]byte(tc.wire))!=tc.want{t.Fatalf("wire admission %s",tc.wire)}
	}
	for _,on:=range []bool{false,true}{
		x:=agentchat.Session{Owner:"local"}
		result:=agentchat.ResponsesResult{CommandRequestAdvertised:on,Calls:[]agentchat.FunctionCall{{CallID:"cer",Name:commandrequest.ToolName,Arguments:cerFixture}}}
		appendAgentProviderResult(&x,result,true)
		if len(x.ToolCalls)!=1||((x.ToolCalls[0].Status=="pending")!=on){t.Fatalf("unexpected admission %v %+v",on,x.ToolCalls)}
		if on{
			x.AutoFeedback=true;x.AutoFeedbackPersistent=true;x.AutoContinueText=true
			if _,reason:=agentAutoFeedbackAdmission(x);reason!="explicit_command_review_and_send_required"{t.Fatal(reason)}
			if agentTabLegacyState(x,"",true)!="input"{t.Fatal("review not projected as owner input")}
		}
	}
}

func TestCommandRequestLocalReviewExecuteRejectSend(t *testing.T){
	if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local execution platform")}
	s,id:=newAgentConversationFixture(t,"stateless")
	enableCERFixture(t,s,id)
	calls:=0
	var delivered commandrequest.Submission
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
		calls++
		if !commandRequestAdvertised(payload){t.Fatal("CER missing from actual wire")}
		if calls==1{return agentchat.ResponsesResult{ResponseID:"cer-proposal",Calls:[]agentchat.FunctionCall{{CallID:"cer-call",Name:commandrequest.ToolName,Arguments:cerFixture}}},nil}
		if calls!=2{t.Fatal("unexpected repeated provider delivery")}
		// Use raw maps for the snake_case call_id in Responses wire.
		var wire struct{Input []map[string]json.RawMessage `json:"input"`}
		if err:=json.Unmarshal(payload,&wire);err!=nil{t.Fatal(err)}
		found:=0
		for _,it:=range wire.Input{
			var kind,call,output string
			_=json.Unmarshal(it["type"],&kind);_=json.Unmarshal(it["call_id"],&call);_=json.Unmarshal(it["output"],&output)
			if kind=="function_call_output"&&call=="cer-call"{
				found++
				if err:=json.Unmarshal([]byte(output),&delivered);err!=nil{t.Fatal(err)}
			}
		}
		if found!=1{t.Fatalf("expected one exact CER feedback: %d",found)}
		return agentchat.ResponsesResult{ResponseID:"cer-finished",Text:"Reviewed results received."},nil
	}
	w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Propose reviewed local checks","expected_revision":1,"confirm_external":true,"request_id":"cer-integration"})
	if w.Code!=200||calls!=1{t.Fatalf("proposal %d calls=%d %s",w.Code,calls,w.Body)}
	endpoint:="/api/agent/sessions/"+id+"/tools/cer-call/command-request"
	type view struct{
		Revision uint64 `json:"revision"`
		Digest string `json:"arguments_sha256"`
		Blocks []commandRequestBlockView `json:"blocks"`
		Ready bool `json:"ready_to_send"`
	}
	read:=func()view{
		w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,endpoint,nil)
		if w.Code!=200{t.Fatalf("review GET %d %s",w.Code,w.Body)}
		var v view;if err:=json.Unmarshal(w.Body.Bytes(),&v);err!=nil{t.Fatal(err)};return v
	}
	v:=read()
	if v.Ready||len(v.Blocks)!=2||!v.Blocks[0].CanExecute{t.Fatalf("initial review %+v",v)}
	post:=func(a map[string]any,expected int){
		a["revision"]=v.Revision;a["arguments_sha256"]=v.Digest
		w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,a)
		if w.Code!=expected{t.Fatalf("action %v: %d %s",a["action"],w.Code,w.Body)}
	}
	post(map[string]any{"action":"execute","block_id":"one","review_digest":v.Blocks[0].ReviewDigest},403)
	// Revocation must win even for a previously reviewed valid digest.
	store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
	x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
	off:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/automation",map[string]any{"option":"command_request","enabled":false,"expected_revision":x.Revision})
	if off.Code!=200{t.Fatal("disable failed",off.Body)}
	post(map[string]any{"action":"execute","block_id":"one","review_digest":v.Blocks[0].ReviewDigest,"confirm_execution":true},409)
	v=read();if v.Blocks[0].CanExecute||v.Blocks[0].Status!=commandrequest.Pending{t.Fatal("OFF allowed execution")}
	enableCERFixture(t,s,id);v=read()
	post(map[string]any{"action":"execute","block_id":"one","review_digest":v.Blocks[0].ReviewDigest,"confirm_execution":true},200)
	v=read()
	if v.Blocks[0].Status!=commandrequest.Success||v.Blocks[0].Console==nil||!strings.Contains(v.Blocks[0].Console.Console,"secret=fixture")||calls!=1{t.Fatal("execution did not remain private")}
	post(map[string]any{"action":"execute","block_id":"one","review_digest":"stale","confirm_execution":true},409)
	post(map[string]any{"action":"review_console","block_id":"one","capture":map[string]any{"mode":"tail","lines":2},"redact":[]string{"fixture"},"note":"checked"},200)
	v=read()
	post(map[string]any{"action":"reject","block_id":"two","note":"not needed"},200)
	v=read()
	if !v.Ready||calls!=1{t.Fatal("partial rejection not resolved")}
	post(map[string]any{"action":"preview","note":"owner note"},200)
	var preview struct{Digest string `json:"submission_digest"`}
	if json.Unmarshal(w.Body.Bytes(),&preview)!=nil||preview.Digest==""{t.Fatal("missing outbound digest")}
	post(map[string]any{"action":"send","note":"owner note","submission_digest":preview.Digest},403)
	post(map[string]any{"action":"send","note":"owner note","submission_digest":preview.Digest,"confirm_external":true},200)
	if calls!=2||len(delivered.Results)!=2||delivered.Results[1].Status!=commandrequest.Rejected||delivered.UserNote!="owner note"||
		delivered.Results[0].Console==nil||delivered.Results[0].Console.Console!="secret=[REDACTED]\nlast\n"{t.Fatalf("incorrect explicit output %+v calls=%d",delivered,calls)}
}

func enableCERFixture(t *testing.T,s *Server,id string){
 t.Helper()
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/automation",map[string]any{
  "option":"command_request","enabled":true,"expected_revision":x.Revision,"confirm_execution":true,
 })
 if w.Code!=200{t.Fatalf("enable CER: %d %s",w.Code,w.Body)}
}

func TestCommandRequestAutomationPreference(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local execution platform")}
 // The retired variable may not enable or disable the conversation.
 t.Setenv("TASKDECK_COMMAND_REQUEST","1")
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 get:=func()agentchat.Session{x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)};return x}
 x:=get()
 if x.CommandRequestEnabled||s.commandRequestEnabled(x){t.Fatal("old environment variable granted CER")}
 set:=func(on,confirm bool,want int){
  x:=get()
  w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/automation",map[string]any{"option":"command_request","enabled":on,"expected_revision":x.Revision,"confirm_execution":confirm})
  if w.Code!=want{t.Fatalf("toggle %v: %d %s",on,w.Code,w.Body)}
 }
 set(true,false,403)
 t.Setenv("TASKDECK_COMMAND_REQUEST","")
 set(true,true,200)
 enabled:=get()
 if !enabled.CommandRequestEnabled||!s.commandRequestEnabled(enabled)||enabled.AutoPatch||enabled.AutoExecuteCollection||enabled.AutoFeedback{t.Fatal("wrong independent preference")}
 if enabled.Revision!=x.Revision{t.Fatal("preference invalidated active turn revision")}
 otherID:=createAgentSessionWithSameFixture(t,s)
 other,err:=store.Get(otherID,"local");if err!=nil||other.CommandRequestEnabled{t.Fatal("preference leaked to another conversation",err)}
 for _,native:=range []bool{true,false}{
  c:=agentchat.RequestConfig{}
  s.commandRequestConfigure(enabled,&c,native)
  if c.EnableCommandRequestTool!=native||(!native&&!strings.Contains(c.Instructions,commandrequest.TextGuidancePrefix)){t.Fatal("ON not advertised")}
  set(false,false,200)
  off:=get()
  s.commandRequestConfigure(off,&c,native)
  if c.EnableCommandRequestTool||strings.Contains(c.Instructions,commandrequest.TextGuidancePrefix){t.Fatal("OFF not applied")}
  // Same-generation or stale provider writes cannot resurrect owner consent.
  enabled.AutomationRevision=off.AutomationRevision
  enabled,err=store.Save(enabled,off.Revision)
  if err!=nil||enabled.CommandRequestEnabled{t.Fatal("stale journal resurrected CER",err)}
  set(true,true,200);enabled=get()
 }
}


func TestCommandRequestReviewUnknownSSHFailure(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local executor")}
 s,id:=newAgentConversationFixture(t,"stateless")
 enableCERFixture(t,s,id)
 // Persist a real saved SSH profile. A local fixture executable returns
 // the same error as the production incident; never contact a real host.
 profiles,err:=s.sshProfileStore();if err!=nil{t.Fatal(err)}
 p:=sshprofile.Profile{ID:"cer-ssh-fixture",Name:"Fixture",Host:"fixture.invalid",Username:"root",AuthMethod:sshprofile.AuthAgent}
 if _,err=profiles.Create(p);err!=nil{t.Fatal(err)}
 fake:=filepath.Join(t.TempDir(),"ssh")
 if err=os.WriteFile(fake,[]byte("#!/bin/sh\nprintf 'root@fixture.invalid: Permission denied (publickey,gssapi-keyex,gssapi-with-mic,password).\\n' >&2\nexit 255\n"),0700);err!=nil{t.Fatal(err)}
 t.Setenv("PATH",filepath.Dir(fake)+string(os.PathListSeparator)+os.Getenv("PATH"))
 proposal,err:=commandrequest.Parse(cerFixture);if err!=nil{t.Fatal(err)}
 for i:=range proposal.Blocks{proposal.Blocks[i].Target=commandrequest.Target{Type:"ssh",ProfileID:p.ID}}
 raw,_:=json.Marshal(proposal)
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1{return agentchat.ResponsesResult{ResponseID:"ssh-failure-proposal",Calls:[]agentchat.FunctionCall{{CallID:"ssh-failure",Name:commandrequest.ToolName,Arguments:string(raw)}}},nil}
  if calls!=2||!strings.Contains(string(payload),"Permission denied")||!strings.Contains(string(payload),"ssh_exit_255_outcome_unknown"){t.Fatalf("missing exact failure feedback %d",calls)}
  return agentchat.ResponsesResult{ResponseID:"ssh-failure-reviewed",Text:"Authentication failed; inspect SSH profile."},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Request reviewed SSH check","expected_revision":1,"confirm_external":true})
 if w.Code!=200||calls!=1{t.Fatalf("proposal: %d %s",w.Code,w.Body)}
 endpoint:="/api/agent/sessions/"+id+"/tools/ssh-failure/command-request"
 type view struct{Revision uint64 `json:"revision"`;Digest string `json:"arguments_sha256"`;Blocks []commandRequestBlockView `json:"blocks"`;Ready bool `json:"ready_to_send"`}
 read:=func()view{
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,endpoint,nil)
  var v view;if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&v)!=nil{t.Fatalf("GET %d %s",w.Code,w.Body)};return v
 }
 v:=read()
 post:=func(a map[string]any,want int)string{
  a["revision"]=v.Revision;a["arguments_sha256"]=v.Digest
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,a)
  if w.Code!=want{t.Fatalf("%v: %d %s",a["action"],w.Code,w.Body)}
  return w.Body.String()
 }
 post(map[string]any{"action":"execute_all","confirm_execution":true,"review_digests":map[string]string{"one":v.Blocks[0].ReviewDigest,"two":v.Blocks[1].ReviewDigest}},200)
 v=read()
 if v.Blocks[0].Status!=commandrequest.Unknown||v.Blocks[1].Status!=commandrequest.Pending||v.Ready||calls!=1{t.Fatal("batch did not stop at ambiguous SSH error")}
 post(map[string]any{"action":"finalize_review"},403)
 post(map[string]any{"action":"finalize_review","confirm_finalize":true},200)
 v=read()
 if !v.Ready||v.Blocks[0].Status!=commandrequest.Unknown||!v.Blocks[0].UnknownAcknowledged||v.Blocks[1].Status!=commandrequest.Rejected||calls!=1{t.Fatal("finalization did not preserve actual outcome")}
 result:=post(map[string]any{"action":"preview","note":"SSH failed"},200)
 var preview struct{Digest string `json:"submission_digest"`}
 if json.Unmarshal([]byte(result),&preview)!=nil||preview.Digest==""{t.Fatal("missing preview")}
 post(map[string]any{"action":"send","note":"SSH failed","submission_digest":preview.Digest,"confirm_external":true},200)
 if calls!=2{t.Fatal("failure was not delivered exactly once")}
}


func TestCERUnavailableProfileView(t *testing.T){
 s:=&Server{Workspace:t.TempDir()}
 base:=commandrequest.Scope{Owner:"local",ProjectID:"p",Workspace:s.Workspace,Generation:"g",SessionID:"session",CallID:"call"}
 req,err:=commandrequest.Parse(cerFixture);if err!=nil{t.Fatal(err)}
 req.Blocks=req.Blocks[:1];req.Blocks[0].Target=commandrequest.Target{Type:"ssh",ProfileID:"missing-profile-fixture"}
 target:=s.commandRequestResolve(base,req.Blocks[0])
 if target.Available{t.Fatal("unexpected profile")}
 l,err:=commandrequest.NewLedger(req,[]commandrequest.Scope{target.Scope});if err!=nil{t.Fatal(err)}
 j:=agentchat.CommandRequestJournal{Ledger:*l}
 v:=s.commandRequestViewEnabled(base,j,true)
 rows:=v["blocks"].([]commandRequestBlockView)
 if len(rows)!=1||rows[0].CanExecute||rows[0].CanAllowAutoExecute||rows[0].ExecutionBlockReason!="target_unavailable"{t.Fatalf("incorrect blocked state: %+v",rows)}
 if err=l.Reject(req.Blocks[0].ID,target.Scope,l.Revision,"Target unavailable; no execution",time.Now());err!=nil{t.Fatal(err)}
 if _,err=l.Preview("request corrected target");err!=nil{t.Fatal("rejected request cannot be sent",err)}
}
