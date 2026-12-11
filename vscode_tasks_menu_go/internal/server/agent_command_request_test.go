package server

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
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
