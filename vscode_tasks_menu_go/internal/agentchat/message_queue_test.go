package agentchat

import (
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestMessageQueueDurabilityAndOwnerScope(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"agent")
 store,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("user:alice","/workspace/project","project-uuid","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}
 item:=func(id string,priority bool)QueuedMessage{
  return QueuedMessage{ID:id,Message:"text",ProviderID:"provider",ModelID:"model",ConfigVersion:"v1",CredentialFingerprint:strings.Repeat("a",64),State:"queued",Priority:priority,QueuedAt:time.Now().UTC()}
 }
 q,e:=store.EditMessageQueue(x.ID,x.Owner,func(q *MessageQueue,_ Session)(bool,error){
  q.Mode="queue";q.Insert(item("mq-restart-first",false));q.Insert(item("mq-restart-priority",true));q.Paused=true
  return true,nil
 })
 if e!=nil{t.Fatal(e)}
 reopened,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 got,e:=reopened.GetMessageQueue(x.ID,x.Owner)
 if e!=nil||got.Revision!=q.Revision||got.Mode!="queue"||!got.Paused||len(got.Entries)!=2||got.Entries[0].ID!="mq-restart-priority"{t.Fatalf("restart lost queue: %+v %v",got,e)}
 if _,e=reopened.GetMessageQueue(x.ID,"user:bob");e==nil{t.Fatal("cross-owner queue read")}
 if _,ok:=got.Next();ok{t.Fatal("paused queue admitted")}
 if persisted,e:=reopened.Get(x.ID,x.Owner);e!=nil||persisted.Revision!=x.Revision{t.Fatal("queue modified session revision",e)}
}
func TestMessageQueueReconcileOnlyExactRequestIdentity(t *testing.T){
 q:=MessageQueue{Entries:[]QueuedMessage{{ID:"mq-receipt-first",Message:"same",State:"dispatching"},{ID:"mq-receipt-second",Message:"same",State:"queued"}}}
 x:=Session{History:[]HistoryItem{{Type:"user",Content:"same",UserRequestID:"mq-receipt-first"}}}
 if !reconcileMessageQueue(&q,x)||len(q.Entries)!=1||q.Entries[0].ID!="mq-receipt-second"||len(q.Admitted)!=1||q.Admitted[0]!="mq-receipt-first"{t.Fatalf("wrong reconciliation: %+v",q)}
 if reconcileMessageQueue(&q,x){t.Fatal("text match retired different request")}
}
