package server

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "runtime"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestCommandRequestRunManagerLifecycle(t *testing.T){runCommandRequestLifecycle(t,false)}
func TestCommandRequestRunManagerTextLifecycle(t *testing.T){runCommandRequestLifecycle(t,true)}
func runCommandRequestLifecycle(t *testing.T,textMode bool){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local executor")}
 s,_,_,spec:=providerToolRunFixture(t,"run-cer-native")
 enableCERFixture(t,s,spec.ConversationID)
 var envelope []byte
 if textMode{
  project,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
  registry,err:=s.agentChatProviders();if err!=nil{t.Fatal(err)}
  provider,err:=registry.Get("local",spec.ProviderID);if err!=nil{t.Fatal(err)}
  for i:=range provider.Models{if provider.Models[i].ID==spec.ModelID{provider.Models[i].ToolCalling=false}}
  if err=registry.Put("local",provider);err!=nil{t.Fatal(err)}
  model,ok:=provider.FindModel(spec.ModelID);if !ok{t.Fatal("model missing")}
  spec.ProviderConfigVersion=agentchat.RunProviderConfigVersion(provider,model)
  snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
  original,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,spec.ConversationID,project.ID);if err!=nil{t.Fatal(err)}
  original.Policy.RunBinding.ProviderConfigVersion=spec.ProviderConfigVersion
  updated,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,project.ID,original.History,original.SourceRefs,original.Policy);if err!=nil{t.Fatal(err)}
  spec.ContextSnapshotID=updated.ID
  envelope,err=json.Marshal(map[string]any{"type":commandrequest.TextProposalType,"project":commandrequest.TextProject{Key:project.Key,ID:project.ID},"request":json.RawMessage(cerFixture)});if err!=nil{t.Fatal(err)}
 }
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  if textMode{
   if _,ok:=agentchat.RunCommandTextWireProject(payload);!ok||commandrequest.WireAdvertised(payload){return agentchat.ResponsesResult{},fmt.Errorf("missing exact no-tools CER guidance")}
   if n==1{return agentchat.ResponsesResult{ResponseID:"run-cer-1",Text:string(envelope)},nil}
   if strings.Contains(string(payload),`"type":"function_call"`)||strings.Contains(string(payload),`"type":"function_call_output"`)||strings.Contains(string(payload),agentchat.RunCommandTextPrefix)||!strings.Contains(string(payload),"TaskDeck owner-reviewed command execution result")||!strings.Contains(string(payload),"owner fixture note")||!strings.Contains(string(payload),"secret=[REDACTED]"){return agentchat.ResponsesResult{},fmt.Errorf("wrong text receipt")}
   return agentchat.ResponsesResult{ResponseID:"run-cer-2",Text:"Reviewed results received."},nil
  }
  if !commandrequest.WireAdvertised(payload){return agentchat.ResponsesResult{},fmt.Errorf("missing CER schema")}
  if n==1{return agentchat.ResponsesResult{ResponseID:"run-cer-1",Calls:[]agentchat.FunctionCall{{Name:commandrequest.ToolName,CallID:"run-cer-call",Arguments:cerFixture}}},nil}
  if n!=2||!strings.Contains(string(payload),"run-cer-call")||!strings.Contains(string(payload),"owner fixture note")||!strings.Contains(string(payload),"secret=[REDACTED]"){return agentchat.ResponsesResult{},fmt.Errorf("wrong explicit continuation %d",n)}
  return agentchat.ResponsesResult{ResponseID:"run-cer-2",Text:"Reviewed results received."},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)};defer manager.Close()
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"propose the reviewed patch",ParentTurnID:spec.ParentTurnID}}
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.WaitingTool)
 run,_:=manager.Get(spec.RunID)
 if !agentrun.RunCommandRequestAdvertised(run){t.Fatal("missing actual wire proof")}
 call,ok:=agentrun.PendingCommandRequest(run);if !ok{t.Fatal("no pending CER")}
 if textMode!=strings.HasPrefix(call.CallID,agentchat.RunCommandTextPrefix){t.Fatal("wrong proposal lane")}
 endpoint:="/api/agent/runs/"+spec.RunID+"/tools/"+call.CallID+"/command-request"
 type view struct{
  Revision uint64 `json:"revision"`
  Digest string `json:"arguments_sha256"`
  Blocks []commandRequestBlockView `json:"blocks"`
  Ready bool `json:"ready_to_send"`
 }
 read:=func()view{
  deadline:=time.Now().Add(3*time.Second)
  for{
   w:=invokeAI(t,s.agentRunItemAPI,http.MethodGet,endpoint,nil)
   var v view
   if w.Code==200&&json.Unmarshal(w.Body.Bytes(),&v)==nil{return v}
   if w.Code!=409||time.Now().After(deadline){t.Fatalf("review %d %s",w.Code,w.Body)}
   time.Sleep(20*time.Millisecond)
  }
 }
 v:=read()
 if v.Ready||len(v.Blocks)!=2||!v.Blocks[0].CanExecute{t.Fatalf("bad initial review %+v",v)}
 post:=func(a map[string]any,code int)string{
  a["revision"]=v.Revision;a["arguments_sha256"]=v.Digest
  w:=invokeAI(t,s.agentRunItemAPI,http.MethodPost,endpoint,a)
  if w.Code!=code{t.Fatalf("action %v: %d %s",a["action"],w.Code,w.Body)}
  return w.Body.String()
 }
 post(map[string]any{"action":"execute","block_id":"one","review_digest":"wrong","confirm_execution":true},409)
 post(map[string]any{"action":"execute","block_id":"one","review_digest":v.Blocks[0].ReviewDigest,"confirm_execution":true},200)
 v=read()
 if v.Blocks[0].Status!=commandrequest.Success||v.Blocks[0].Console==nil||requests.Load()!=1{t.Fatal("execution did not remain private")}
 post(map[string]any{"action":"review_console","block_id":"one","capture":map[string]any{"mode":"tail","lines":2},"redact":[]string{"fixture"},"note":"checked"},200)
 v=read()
 post(map[string]any{"action":"reject","block_id":"two","note":"not needed"},200)
 v=read()
 if !v.Ready||requests.Load()!=1{t.Fatal("auto continuation before Send")}
 raw:=post(map[string]any{"action":"preview","note":"owner fixture note"},200)
 var preview struct{Digest string `json:"submission_digest"`}
 if json.Unmarshal([]byte(raw),&preview)!=nil||preview.Digest==""{t.Fatal("no digest")}
 post(map[string]any{"action":"send","submission_digest":preview.Digest,"note":"owner fixture note"},403)
 post(map[string]any{"action":"send","submission_digest":preview.Digest,"note":"owner fixture note","confirm_external":true},202)
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 if requests.Load()!=2{t.Fatal("incorrect provider delivery count")}
 post(map[string]any{"action":"send","submission_digest":preview.Digest,"note":"owner fixture note","confirm_external":true},409)
}
