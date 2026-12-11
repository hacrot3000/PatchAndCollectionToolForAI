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
)

func TestCommandRequestRunManagerLifecycle(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local executor")}
 t.Setenv("TASKDECK_COMMAND_REQUEST","1")
 s,_,_,spec:=providerToolRunFixture(t,"run-cer-native")
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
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
 endpoint:="/api/agent/runs/"+spec.RunID+"/tools/run-cer-call/command-request"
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
