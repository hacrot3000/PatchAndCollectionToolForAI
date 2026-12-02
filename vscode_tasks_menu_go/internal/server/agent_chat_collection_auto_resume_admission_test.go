package server

import (
 "context"
 "errors"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentRecoveredCollectionAdmissionDoesNotBurnBeforePrepared(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x.Status="failed"
 x.History=[]agentchat.HistoryItem{
  {Type:"user",Content:"Original recovery task"},
  {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"old-read",Arguments:`{"actions":[{"type":"ls","path":"."}]}`},
  {Type:"function_call_output",CallID:"old-read",Content:`{"status":"PASS","results":[]}`},
 }
 now:=time.Now().UTC()
 x.ProviderRun=&agentchat.ProviderRun{ID:"old-recovered",Kind:"collection",Phase:"acknowledged",CallID:"old-read",
  PayloadSHA256:strings.Repeat("a",64),ProviderFingerprint:"mismatched-provider",UsageRecorded:true,CreatedAt:now,UpdatedAt:now}
 x.AppendEvent("provider_ack_recovered","failed","old-read","old-recovered: verified local response accounting")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(payload),"Original recovery task")||strings.Contains(string(payload),`"previous_response_id"`){t.Fatal("recovery did not rebase original task")}
  return agentchat.ResponsesResult{ResponseID:"new-recovery",Text:"Recovery completed."},nil
 }
 s.AgentCollectionCall=func(string,patchtool.ProjectIdentity,[]byte)string{t.Fatal("old native Collection replayed");return ""}
 if !agentRecoveredCollectionResumeCandidate(x)||!s.autoResumeRecoveredCollectionOne(context.Background(),store,id){t.Fatal("first recovery not attempted")}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=0||x.ProviderRun.ID!="old-recovered"||x.Events[len(x.Events)-1].Kind!="collection_recovered_deferred"{t.Fatal("failed admission consumed recovery or sent request")}
 for _,ev:=range x.Events{if ev.Kind=="collection_resume_attempted"{t.Fatal("attempt marker persisted before admission")}}
 if agentRecoveredCollectionResumeCandidate(x){t.Fatal("local admission backoff not respected")}
 registry,err:=s.agentChatProviders();if err!=nil{t.Fatal(err)}
 p,err:=registry.Get("local",x.ProviderID);if err!=nil{t.Fatal(err)}
 m,ok:=p.FindModel(x.ModelID);if !ok{t.Fatal("missing fixture model")}
 x.ProviderRun.ProviderFingerprint=agentchat.CapabilityFingerprint(p,m)
 x.Events[len(x.Events)-1].At=now.Add(-time.Minute)
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if !agentRecoveredCollectionResumeCandidate(x)||!s.autoResumeRecoveredCollectionOne(context.Background(),store,id){t.Fatal("safe local retry not admitted")}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||got.ProviderRun.ID=="old-recovered"||!got.ProviderRun.CollectionAutoResume||got.Status!="completed"{t.Fatal("new recovery not committed once",calls,got.Status)}
 count:=0
 for _,ev:=range got.Events{if ev.Kind=="collection_resume_attempted"&&ev.Detail=="old-recovered"{count++}}
 if count!=1{t.Fatal("missing exact admission marker",count)}
 if s.autoResumeRecoveredCollectionOne(context.Background(),store,id)||calls!=1{t.Fatal("admitted recovery replayed")}
}

func TestAgentCollectionAutoResumeRevocationBeforeSending(t *testing.T){
 for _,option:=range []string{"continue","collection"}{
  t.Run(option,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   x.AutoContinueText=true
   on:=true;x.AutoCollection=&on
   x.Status="requesting_ai"
   x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Current recovery"}}
   p:=agentProviderFixture()
   payload:=[]byte(`{"model":"gpt-4.1-mini","input":"recovery fixture"}`)
   if err=prepareAgentProviderRun(store,&x,"message","",p,p.Models[0],payload);err!=nil{t.Fatal(err)}
   x.ProviderRun.CollectionAutoResume=true
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   stale:=x
   updated,err:=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,option,false,"");if err!=nil{t.Fatal(err)}
   if updated.Revision!=stale.Revision{t.Fatal("fixture did not exercise same-revision revocation")}
   if err=markAgentProviderSending(store,&stale);!errors.Is(err,agentchat.ErrCollectionReplanRevoked){t.Fatalf("expected revoked egress: %v",err)}
   got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if got.ProviderRun.Phase!="blocked"||stale.ProviderRun.Phase!="blocked"{t.Fatal("revoked recovery crossed sending")}
   for _,ev:=range got.Events{if ev.Kind=="provider_egress"{t.Fatal("revoked recovery egress persisted")}}
   if _,_,err=store.PreparedProviderPayload(id,"local");!errors.Is(err,agentchat.ErrInvalidSession){t.Fatal("blocked payload remained executable")}
  })
 }
}
