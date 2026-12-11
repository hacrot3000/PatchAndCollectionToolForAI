package server

import (
 "context"
 "net/http"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentRestartResumeRequiresExactCurrentEgressAndSafeHistory(t *testing.T){
 now:=time.Now().UTC()
 for _,kind:=range []string{"message","collection","ai_manifest","database_write","feedback"}{
  t.Run(kind,func(t *testing.T){
   x:=agentchat.Session{Owner:"local",Status:"failed",RetryMode:agentchat.RetryOff,
    History:[]agentchat.HistoryItem{{Type:"user",Content:"original objective"}},
    ProviderRun:&agentchat.ProviderRun{ID:"r4-e7",Kind:kind,Phase:"unknown",ProviderFingerprint:"p",CreatedAt:now.Add(-time.Minute),UpdatedAt:now}}
   if kind!="message"{
    name:="taskdeck_collect_workspace"
    if kind=="ai_manifest"{name=agentchat.AIManifestToolName}
    x.ProviderRun.CallID="call"
    x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:"call",Name:name,Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:"call",Content:"verified receipt"})
   }
   x.Events=[]agentchat.SessionEvent{{Seq:7,Kind:"provider_egress",Status:"requesting_ai",CallID:x.ProviderRun.CallID,Detail:kind,At:now.Add(-time.Second)},{Seq:8,Kind:"turn_interrupted",Status:"failed",Detail:"provider_egress_after_restart_unknown",At:now}}
   want:=kind=="message"||kind=="collection"||kind=="ai_manifest"
   if (agentRejectedMessageResumeState(x,now)=="ready")!=want{t.Fatalf("kind %s: %s",kind,agentRejectedMessageResumeState(x,now))}
   if !want{return}
   x.Events[1].Detail="generic network failure"
   if agentRejectedMessageResumeCandidate(x){t.Fatal("ordinary error bypassed Retry Off")}
   x.Events[1].Detail="provider_egress_after_restart_unknown"
   x.Events[0].Seq=6
   if agentRejectedMessageResumeCandidate(x){t.Fatal("different run admitted")}
   x.Events[0].Seq=7
   x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"unresolved",Status:"running"}}
   if agentRejectedMessageResumeCandidate(x){t.Fatal("unresolved native operation admitted")}
   x.ToolCalls=nil
   x.Status="cancelled"
   if agentRejectedMessageResumeCandidate(x){t.Fatal("explicit Stop ignored")}
  })
 }
}

func TestAgentRestartResumeStopBeforeAdmission(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 p:=agentProviderFixture()
 x.Status="requesting_ai"
 x.RetryMode=agentchat.RetryOff
 x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:"restart objective"})
 if e=prepareAgentProviderRun(store,&x,"message","",p,p.Models[0],[]byte(`{"input":"restart objective"}`));e!=nil{t.Fatal(e)}
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 if e=markAgentProviderSending(store,&x);e!=nil{t.Fatal(e)}
 s.agentReconcilePendingOnStartup(context.Background())
 x,e=store.Get(id,"local");if e!=nil||!agentRejectedMessageResumeCandidate(x){t.Fatalf("missing restart candidate: %v",e)}
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/cancel",map[string]any{})
 if w.Code!=200{t.Fatalf("Stop: %d %s",w.Code,w.Body)}
 calls:=0
 s.AgentChatCall=func(context.Context,agentchat.ProviderConfig,string,[]byte)(agentchat.ResponsesResult,error){calls++;return agentchat.ResponsesResult{Text:"unexpected"},nil}
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 got,e:=store.Get(id,"local");if e!=nil||got.Status!="cancelled"||calls!=0||got.ProviderRun.ID!=x.ProviderRun.ID||got.ProviderRun.Phase!="unknown"{t.Fatalf("Stop lost: calls=%d status=%s err=%v",calls,got.Status,e)}
}
