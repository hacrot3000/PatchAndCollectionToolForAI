package server

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentMessageQueueBusyPriorityFIFOAndAdmission(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 path:="/api/agent/sessions/"+id+"/message-queue"
 post:=func(a map[string]any)int{
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,a)
  if w.Code!=200{t.Logf("%v: %d %s",a,w.Code,w.Body)}
  return w.Code
 }
 get:=func()agentchat.MessageQueue{q,e:=store.GetMessageQueue(id,"local");if e!=nil{t.Fatal(e)};return q}
 var received []string
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,raw []byte)(agentchat.ResponsesResult,error){
  var wire struct{Input []struct{Role string `json:"role"`;Content string `json:"content"`} `json:"input"`}
  if e:=json.Unmarshal(raw,&wire);e!=nil{t.Fatal(e)}
  for i:=len(wire.Input)-1;i>=0;i--{if wire.Input[i].Role=="user"{received=append(received,wire.Input[i].Content);break}}
  return agentchat.ResponsesResult{ResponseID:"resp",Text:"ok"},nil
 }
 release,ok:=s.lockAgentTurn("local",id);if !ok{t.Fatal("lease")}
 defer release()
 if post(map[string]any{"action":"mode","mode":"queue"})!=200{t.Fatal("mode")}
 enqueue:=func(key,msg string,priority bool)map[string]any{
  return map[string]any{"action":"enqueue","id":key,"message":msg,"priority":priority,"confirm_external":true}
 }
 one:=enqueue("mq-fixture-one","first queued",false)
 two:=enqueue("mq-fixture-two","second queued",false)
 three:=enqueue("mq-fixture-three","priority queued",true)
 three["attachments"]=[]map[string]string{{"name":"log.txt","mime":"text/plain","text":"exact evidence"}}
 for _,a:=range []map[string]any{one,two,three,three}{if post(a)!=200{t.Fatal("enqueue")}}
 q:=get()
 if q.Mode!="queue"||len(q.Entries)!=3||q.Entries[0].ID!="mq-fixture-three"||q.Entries[1].ID!="mq-fixture-one"||q.Entries[2].ID!="mq-fixture-two"{t.Fatalf("bad order: %+v",q)}
 x,e:=store.Get(id,"local");if e!=nil||x.Revision!=1{t.Fatal("queue changed active journal revision",e)}
 if post(map[string]any{"action":"dispatch"})!=409||len(received)!=0{t.Fatal("busy dispatch crossed lease")}
 if post(map[string]any{"action":"remove","id":"mq-fixture-two"})!=200{t.Fatal("remove")}
 release()
 if post(map[string]any{"action":"pause"})!=200{t.Fatal("pause")}
 if post(map[string]any{"action":"dispatch"})!=200||len(received)!=0{t.Fatal("paused queue sent")}
 if post(map[string]any{"action":"resume"})!=200{t.Fatal("resume")}
 if post(map[string]any{"action":"dispatch"})!=200{t.Fatal("priority dispatch")}
 if len(received)!=1||!strings.Contains(received[0],"priority queued")||!strings.Contains(received[0],"exact evidence"){t.Fatalf("wrong payload: %q",received)}
 if len(get().Entries)!=1{t.Fatal("admitted item not retired")}
 if post(three)!=200||len(get().Entries)!=1{t.Fatal("duplicate enqueue replayed admitted item")}
 if post(map[string]any{"action":"dispatch"})!=200{t.Fatal("FIFO dispatch")}
 if len(received)!=2||!strings.Contains(received[1],"first queued")||len(get().Entries)!=0{t.Fatalf("FIFO failure: %q",received)}
 if post(map[string]any{"action":"dispatch"})!=200||len(received)!=2{t.Fatal("empty queue contacted provider")}
 if _,e=store.GetMessageQueue(id,"user:other");e==nil{t.Fatal("foreign owner read queue")}
}

func TestAgentMessageQueueRejectsChangedCredentialBeforeEgress(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 path:="/api/agent/sessions/"+id+"/message-queue"
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{"action":"enqueue","id":"mq-credential-fixture","message":"review","confirm_external":true})
 if w.Code!=200{t.Fatalf("enqueue: %d %s",w.Code,w.Body)}
 p:=agentProviderFixture()
 if e=s.ConnectionSecrets.Put(agentProviderSecretID(s.Workspace,"local",p.ID),[]byte("CHANGED-KEY"));e!=nil{t.Fatal(e)}
 calls:=0
 s.AgentChatCall=func(context.Context,agentchat.ProviderConfig,string,[]byte)(agentchat.ResponsesResult,error){calls++;return agentchat.ResponsesResult{Text:"unexpected"},nil}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{"action":"dispatch"})
 if w.Code!=409||calls!=0{t.Fatalf("credential drift: %d calls=%d %s",w.Code,calls,w.Body)}
 q,e:=store.GetMessageQueue(id,"local");if e!=nil||len(q.Entries)!=1||q.Entries[0].State!="blocked"{t.Fatalf("missing blocked queue: %+v %v",q,e)}
}
