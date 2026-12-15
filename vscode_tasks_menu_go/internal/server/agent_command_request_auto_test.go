package server

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

func TestCommandRequestAutoBatch(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local shell")}
 for _,runMode:=range []bool{false,true}{
  for _,cancel:=range []bool{false,true}{
   t.Run(fmt.Sprintf("run=%v/cancel=%v",runMode,cancel),func(t *testing.T){testCERAutoBatch(t,runMode,cancel)})
  }
 }
}

func testCERAutoBatch(t *testing.T,runMode,cancel bool){
 var s *Server
 var id,endpoint string
 var spec agentchat.RunSpec
 var manager *agentrun.Manager
 if runMode{
  s,_,_,spec=providerToolRunFixture(t,"cer-auto-batch")
  id=spec.ConversationID
  var err error
  manager,err=s.agentRunManager("local");if err!=nil{t.Fatal(err)};defer manager.Close()
  endpoint="/api/agent/runs/"+spec.RunID+"/tools/cer-auto/command-request"
 }else{
  s,id=newAgentConversationFixture(t,"stateless")
  endpoint="/api/agent/sessions/"+id+"/tools/cer-auto/command-request"
 }
 enableCERFixture(t,s,id)
 dir:=t.TempDir()
 started:=filepath.Join(dir,"started")
 release:=filepath.Join(dir,"release")
 finished:=filepath.Join(dir,"finished")
 second:=filepath.Join(dir,"second")
 defer os.WriteFile(release,[]byte("release"),0600)
 req,err:=commandrequest.Parse(cerFixture);if err!=nil{t.Fatal(err)}
 req.Blocks[0].Script=fmt.Sprintf("printf 'line1\\nline2\\nline3\\nline4\\nline5\\n'\nprintf started > %q\nwhile [ ! -f %q ]; do sleep 0.05; done\nprintf finished > %q\nprintf 'first completed\\n'\n",started,release,finished)
 req.Blocks[1].Script=fmt.Sprintf("printf second > %q\nprintf 'second completed\\n'\n",second)
 raw,_:=json.Marshal(req)
 var calls atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=calls.Add(1)
  if n==1{return agentchat.ResponsesResult{ResponseID:"cer-auto-proposal",Calls:[]agentchat.FunctionCall{{Name:commandrequest.ToolName,CallID:"cer-auto",Arguments:string(raw)}}},nil}
  if n!=2||!strings.Contains(string(payload),"first completed")||!strings.Contains(string(payload),"second completed")||!strings.Contains(string(payload),"batch fixture note"){return agentchat.ResponsesResult{},fmt.Errorf("incorrect batch delivery %d",n)}
  return agentchat.ResponsesResult{ResponseID:"cer-auto-done",Text:"Batch received."},nil
 }
 handler:=s.agentChatSessionItemAPI
 if runMode{
  handler=s.agentRunItemAPI
  history:=[]agentchat.HistoryItem{{Type:"user",Content:"propose the reviewed patch",ParentTurnID:spec.ParentTurnID}}
  if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
  waitForAgentRunStatus(t,manager,spec.RunID,agentrun.WaitingTool)
 }else{
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Propose reviewed checks","expected_revision":1,"confirm_external":true})
  if w.Code!=200{t.Fatal(w.Code,w.Body)}
 }
 type view struct{
  Revision uint64 `json:"revision"`
  Digest string `json:"arguments_sha256"`
  Blocks []commandRequestBlockView `json:"blocks"`
  BatchID string `json:"auto_batch_id"`
  LiveBlock string `json:"live_console_block"`
  LiveConsole *commandrequest.LiveConsoleTail `json:"live_console"`
 }
 read:=func()view{
  deadline:=time.Now().Add(4*time.Second)
  for{
   w:=invokeAI(t,handler,http.MethodGet,endpoint,nil)
   var v view
   if w.Code==200&&json.Unmarshal(w.Body.Bytes(),&v)==nil{return v}
   if time.Now().After(deadline){t.Fatalf("GET %d %s",w.Code,w.Body)}
   time.Sleep(20*time.Millisecond)
  }
 }
 v:=read()
 batchID:="fixture-auto-batch-12345"
 body:=map[string]any{"action":"execute_all_send","revision":v.Revision,"arguments_sha256":v.Digest,"batch_id":batchID,"confirm_execution":true,"confirm_external":true,"review_digests":map[string]string{"one":v.Blocks[0].ReviewDigest,"two":v.Blocks[1].ReviewDigest},"note":"batch fixture note"}
 type response struct{code int;body string}
 done:=make(chan response,1)
 go func(){w:=invokeAI(t,handler,http.MethodPost,endpoint,body);done<-response{w.Code,w.Body.String()}}()
 deadline:=time.Now().Add(6*time.Second)
 for{
  if _,err=os.Stat(started);err==nil{break}
  select{case r:=<-done:t.Fatalf("batch ended before first block: %d %s",r.code,r.body);default:}
  if time.Now().After(deadline){t.Fatal("first block did not start")}
  time.Sleep(20*time.Millisecond)
 }
 current:=read()
 if current.BatchID!=batchID||current.Blocks[0].Status!=commandrequest.Running||calls.Load()!=1{t.Fatal("batch not exposed as live")}
 if current.LiveConsole!=nil||current.LiveBlock!=""{t.Fatal("collapsed console exposed")}
 tailDeadline:=time.Now().Add(3*time.Second)
 for{
  w:=invokeAI(t,handler,http.MethodGet,endpoint+"?live_console=one",nil)
  var live view
  if w.Code==200&&json.Unmarshal(w.Body.Bytes(),&live)==nil&&live.LiveBlock=="one"&&live.LiveConsole!=nil&&strings.Join(live.LiveConsole.Lines,",")=="line2,line3,line4,line5"{break}
  if time.Now().After(tailDeadline){t.Fatalf("missing live tail: %d %s",w.Code,w.Body)}
  time.Sleep(20*time.Millisecond)
 }
 w:=invokeAI(t,handler,http.MethodGet,endpoint+"?live_console=two",nil)
 var pending view
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&pending)!=nil||pending.LiveConsole!=nil{t.Fatal("pending block exposed live tail",w.Code,w.Body)}
 if calls.Load()!=1{t.Fatal("console inspection contacted provider")}

 // Standing permission belongs to the conversation, even if the current
 // batch was started by the ordinary one-shot Execute & auto-send button.
 grant:=commandrequest.Entry{Scope:commandrequest.Scope{Owner:"local",ProjectID:"fixture",Workspace:s.Workspace,Generation:"g",SessionID:id,CallID:"another",TargetRevision:"v",TargetLabel:"SSH: fixture"},Block:commandrequest.Block{Target:commandrequest.Target{Type:"ssh",ProfileID:"fixture"}}}
 if err:=s.cerStandingSet(grant,true);err!=nil{t.Fatal(err)}
 defer s.cerStandingClear("local",id)
 cancelReq:=func(token string)string{
  w:=invokeAI(t,handler,http.MethodPost,endpoint+"-cancel",map[string]any{"batch_id":token,"arguments_sha256":v.Digest,"confirm_cancel":true})
  if w.Code!=200{t.Fatalf("cancel %d %s",w.Code,w.Body)}
  var data struct{Phase string `json:"auto_batch_phase"`;Revoked bool `json:"auto_execute_revoked"`}
  if json.Unmarshal(w.Body.Bytes(),&data)!=nil{t.Fatal("invalid cancel reply")}
  if token==batchID&&!data.Revoked{t.Fatal("valid cancellation did not revoke standing permission")}
  return data.Phase
 }
 if cancelReq("wrong-auto-batch-token")!="not_active"||!s.cerStandingAllowed(grant){t.Fatal("wrong active token changed permission")}
 if cancel{
  if cancelReq(batchID)!="cancelled"||s.cerStandingAllowed(grant){t.Fatal("cancel refused or permission retained")}
  if _,err=os.Stat(finished);!os.IsNotExist(err){t.Fatal("current block finished before release")}
  if calls.Load()!=1{t.Fatal("sent prematurely")}
 }
 if err=os.WriteFile(release,[]byte("release"),0600);err!=nil{t.Fatal(err)}
 select{
 case r:=<-done:
  want:=200;if runMode&&!cancel{want=202}
  if r.code!=want{t.Fatalf("batch result %d %s",r.code,r.body)}
 case <-time.After(15*time.Second):t.Fatal("batch did not finish")
 }
 if _,err=os.Stat(finished);err!=nil{t.Fatal("current block was interrupted",err)}
 if cancel{
  if _,err=os.Stat(second);!os.IsNotExist(err){t.Fatal("unstarted block ran")}
  current=read()
  if current.BatchID!=""||current.Blocks[0].Status!=commandrequest.Success||current.Blocks[1].Status!=commandrequest.Pending||calls.Load()!=1{t.Fatal("cancelled batch did not retain manual review")}
 }else{
  if runMode{waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)}
  if _,err=os.Stat(second);err!=nil||calls.Load()!=2{t.Fatal("completed batch did not send exactly once",err,calls.Load())}
 }
 if phase:=cancelReq(batchID);phase!="not_active"&&phase!="too_late"{t.Fatal("late cancellation incorrectly accepted",phase)}
 if s.cerStandingAllowed(grant){t.Fatal("late cancellation retained future permission")}
}
