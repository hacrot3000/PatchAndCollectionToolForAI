package server

import (
 "context"
 "encoding/json"
 "net/http"
 "runtime"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestCommandRequestTextAdmissionAndFeedback(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local execution platform")}
 t.Setenv("TASKDECK_COMMAND_REQUEST","1")
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 project,err:=patchtool.ReadProjectIdentity(x.Workspace);if err!=nil{t.Fatal(err)}
 provider:=agentProviderFixture()
 provider.Models[0].ToolCalling=false
 providers,err:=s.agentChatProviders();if err!=nil{t.Fatal(err)}
 if err=providers.Put("local",provider);err!=nil{t.Fatal(err)}
 raw,err:=json.Marshal(map[string]any{"type":commandrequest.TextProposalType,"project":commandrequest.TextProject{Key:project.Key,ID:project.ID},"request":json.RawMessage(cerFixture)})
 if err!=nil{t.Fatal(err)}
 for _,bad:=range []string{"prose "+string(raw),"\x60\x60\x60json\n"+string(raw)+"\n\x60\x60\x60",strings.Replace(string(raw),`"type":"taskdeck_command_request"`,`"type":"other","type":"taskdeck_command_request"`,1)}{
  if _,_,err:=commandrequest.ParseText(bad);err==nil{t.Fatal("accepted malformed envelope")}
 }
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !commandRequestTextAdvertised(payload)||commandRequestAdvertised(payload){t.Fatal("incorrect text-only capability")}
  if calls==1{return agentchat.ResponsesResult{ResponseID:"cer-text-proposal",Text:string(raw)},nil}
  if calls!=2{t.Fatal("duplicate delivery")}
  var wire struct{Input []map[string]json.RawMessage `json:"input"`}
  if err:=json.Unmarshal(payload,&wire);err!=nil{t.Fatal(err)}
  found:=0
  for _,it:=range wire.Input{
   var kind,content string
   _=json.Unmarshal(it["type"],&kind);_=json.Unmarshal(it["content"],&content)
   if kind=="function_call"||kind=="function_call_output"{t.Fatal("synthetic native call leaked to provider")}
   if strings.HasPrefix(content,commandrequest.TextReceiptPrefix){found++}
  }
  // Responses may encode message content as a string or content parts.
  if found==0&&!strings.Contains(string(payload),"TaskDeck owner-reviewed command execution result"){t.Fatal("missing text receipt")}
  return agentchat.ResponsesResult{ResponseID:"cer-text-done",Text:"Reviewed."},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Request manual review","expected_revision":1,"confirm_external":true,"request_id":"cer-text"})
 if w.Code!=200||calls!=1{t.Fatalf("text proposal: %d %s",w.Code,w.Body)}
 x,err=store.Get(id,"local")
 if err!=nil||len(x.ToolCalls)!=1||!x.ToolCalls[0].TextFallback||x.Status!="waiting_tool"{t.Fatalf("text review not staged: %v %+v",err,x.ToolCalls)}
 if !agentchat.ValidCommandRequestRecord(x.ToolCalls[0],x.History){t.Fatal("invalid canonical text review")}
 endpoint:="/api/agent/sessions/"+id+"/tools/"+x.ToolCalls[0].CallID+"/command-request"
 var v struct{Revision uint64 `json:"revision"`;Digest string `json:"arguments_sha256"`}
 read:=func(){w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,endpoint,nil);if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&v)!=nil{t.Fatalf("review GET %d %s",w.Code,w.Body)}}
 post:=func(a map[string]any){a["revision"]=v.Revision;a["arguments_sha256"]=v.Digest;w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,a);if w.Code!=200{t.Fatalf("action %v: %d %s",a["action"],w.Code,w.Body)}}
 read();post(map[string]any{"action":"reject_all","note":"not needed"});read()
 post(map[string]any{"action":"preview","note":"owner note"})
 var preview struct{Digest string `json:"submission_digest"`}
 if json.Unmarshal(w.Body.Bytes(),&preview)!=nil||preview.Digest==""{t.Fatal("missing preview")}
 if calls!=1{t.Fatal("automatic provider feedback")}
 post(map[string]any{"action":"send","note":"owner note","submission_digest":preview.Digest,"confirm_external":true})
 if calls!=2{t.Fatal("missing explicit delivery")}
}

func TestCommandRequestCancelExactActiveBlock(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local execution platform")}
 t.Setenv("TASKDECK_COMMAND_REQUEST","1")
 s,id:=newAgentConversationFixture(t,"stateless")
 request,err:=commandrequest.Parse(cerFixture);if err!=nil{t.Fatal(err)}
 request.Blocks[0].Script="printf 'started\\n'; sleep 15";request.Blocks[0].TimeoutSeconds=20
 raw,_:=json.Marshal(request)
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  return agentchat.ResponsesResult{ResponseID:"cer-cancel-proposal",Calls:[]agentchat.FunctionCall{{CallID:"cer-cancel",Name:commandrequest.ToolName,Arguments:string(raw)}}},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Review cancellation fixture","expected_revision":1,"confirm_external":true,"request_id":"cer-cancel"})
 if w.Code!=200{t.Fatalf("proposal %d %s",w.Code,w.Body)}
 endpoint:="/api/agent/sessions/"+id+"/tools/cer-cancel/command-request"
 type view struct{Revision uint64 `json:"revision"`;Digest string `json:"arguments_sha256"`;Blocks []commandRequestBlockView `json:"blocks"`}
 read:=func()view{w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,endpoint,nil);var v view;if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&v)!=nil{t.Fatalf("review %d %s",w.Code,w.Body)};return v}
 v:=read()
 type reply struct{code int;body string}
 done:=make(chan reply,1)
 go func(){
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,map[string]any{"action":"execute_all","revision":v.Revision,"arguments_sha256":v.Digest,"confirm_execution":true,"review_digests":map[string]string{"one":v.Blocks[0].ReviewDigest,"two":v.Blocks[1].ReviewDigest}})
  done<-reply{w.Code,w.Body.String()}
 }()
 // Observe registration without competing for the nonblocking turn
 // lease. A concurrent initializing GET can legitimately win admission
 // and cause the Execute POST to return 409 before any process starts.
 deadline:=time.Now().Add(5*time.Second)
 registered:=false
 for time.Now().Before(deadline){
  select{case result:=<-done:t.Fatalf("execution exited before active registration: %d %s",result.code,result.body);default:}
  cerActiveExecutions.Lock()
  for k:=range cerActiveExecutions.entries{if k.Session==id&&k.Call=="cer-cancel"&&k.Block=="one"{registered=true;break}}
  cerActiveExecutions.Unlock()
  if registered{break}
  time.Sleep(20*time.Millisecond)
 }
 if !registered{t.Fatal("active handle missing")}
 active:=read()
 if !active.Blocks[0].CanCancel{t.Fatalf("registered command not visible: %+v",active.Blocks[0])}
 cancel:=map[string]any{"revision":active.Revision,"arguments_sha256":active.Digest,"block_id":"one","approval_digest":"wrong","confirm_cancel":true}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint+"-cancel",cancel)
 if w.Code!=409{t.Fatal("wrong digest cancelled command")}
 cancel["approval_digest"]=active.Blocks[0].ApprovalDigest
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint+"-cancel",cancel)
 if w.Code!=200{t.Fatalf("cancel %d %s",w.Code,w.Body)}
 select{case result:=<-done:if result.code!=200{t.Fatalf("execution response %d %s",result.code,result.body)}
 case <-time.After(5*time.Second):t.Fatal("cancel did not return")}
 final:=read()
 if final.Blocks[0].Status==commandrequest.Running||final.Blocks[0].Status==commandrequest.Pending||final.Blocks[1].Status!=commandrequest.Pending{t.Fatalf("cancel failed or next block dispatched: %+v",final)}
}
