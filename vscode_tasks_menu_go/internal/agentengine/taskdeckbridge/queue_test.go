package taskdeckbridge

import(
 "context"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type fixtureQueue struct{fixtureRunDispatch;ref agentengine.SessionRef;item agentengine.QueuedMessageView;enqueues,cancels,reads int;paused bool}
func(f *fixtureQueue)Enqueue(_ context.Context,_ agentengine.Engine,ref agentengine.SessionRef,req agentengine.SubmitRequest)(agentengine.QueuedMessageView,error){
 f.enqueues++;f.ref=ref;f.item=agentengine.QueuedMessageView{MessageID:req.MessageID,Sequence:1,State:"queued"};return f.item,nil
}
func(f *fixtureQueue)QueuedMessages(_ context.Context,ref agentengine.SessionRef)([]agentengine.QueuedMessageView,error){
 f.reads++;if ref!=f.ref{return nil,agentengine.ErrScope};return []agentengine.QueuedMessageView{f.item},nil
}
func(f *fixtureQueue)CancelQueued(_ context.Context,ref agentengine.SessionRef,id string)(agentengine.QueuedMessageView,error){
 if ref!=f.ref||id!=f.item.MessageID{return agentengine.QueuedMessageView{},agentengine.ErrScope};f.cancels++;f.item.State="cancelled";return f.item,nil
}
func(f *fixtureQueue)QueuePaused(_ context.Context,ref agentengine.SessionRef)(bool,error){if ref!=f.ref{return false,agentengine.ErrScope};return f.paused,nil}
func(f *fixtureQueue)SetQueuePaused(_ context.Context,ref agentengine.SessionRef,paused bool)error{if ref!=f.ref{return agentengine.ErrScope};f.paused=paused;return nil}
func TestQueueRoutesAreScopedAndNeverDirectSubmit(t *testing.T){
 a,engine:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456"
 if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code,r.Body)}
 if r:=request(a,"GET",p+"/queue","","owner");r.Code!=422{t.Fatal(r.Code,r.Body)}
 q:=&fixtureQueue{};a.Runs=q
 for _,tc:=range []struct{method,path,body,owner string;code int}{
  {"POST","/queue",`{"message_id":"m","text":"PRIVATE_PROMPT"}`,"other",404},
  {"POST","/queue",`{"message_id":"m","text":"fresh","scope":"other"}`,"owner",400},
  {"GET","/queue?scope=other","","owner",400},
  {"POST","/queue",`{"message_id":"m","text":"PRIVATE_PROMPT"}`,"owner",200},
  {"POST","/queue-control",`{"paused":true}`,"other",404},
  {"POST","/queue-control",`{}`,"owner",400},
  {"POST","/queue-control",`{"paused":true}`,"owner",200},
  {"GET","/queue","","owner",200},
  {"POST","/queue-control",`{"paused":false}`,"owner",200},
  {"GET","/queue","","other",404},
  {"POST","/queue-cancel",`{"message_id":"m"}`,"other",404},
  {"POST","/queue-cancel",`{"message_id":"m"}`,"owner",200},
 }{r:=request(a,tc.method,p+tc.path,tc.body,tc.owner);if r.Code!=tc.code||strings.Contains(r.Body.String(),"PRIVATE_PROMPT")||strings.Contains(r.Body.String(),"private-session"){t.Fatal(tc,r.Code,r.Body)}}
 if q.enqueues!=1||q.cancels!=1||q.reads!=1||engine.submits!=0||q.item.State!="cancelled"||q.paused{t.Fatal(q,engine.submits)}
}

type fixtureRejectedQueue struct{fixtureQueue;retries,discards int}
func(f *fixtureRejectedQueue)RetryRejected(_ context.Context,_ agentengine.Engine,ref agentengine.SessionRef,old,next string)(agentengine.QueuedMessageView,error){
 if ref!=f.ref||old!="m"||next!="retry"{return agentengine.QueuedMessageView{},agentengine.ErrScope}
 f.retries++;return agentengine.QueuedMessageView{MessageID:next,Sequence:2,State:"queued"},nil
}
func(f *fixtureRejectedQueue)DiscardRejected(_ context.Context,ref agentengine.SessionRef,id string)(agentengine.QueuedMessageView,error){
 if ref!=f.ref||id!="m"{return agentengine.QueuedMessageView{},agentengine.ErrScope};f.discards++
 return agentengine.QueuedMessageView{MessageID:id,Sequence:1,State:"not_accepted"},nil
}
func TestQueueRejectedRetryRoutesAreExplicitAndScoped(t *testing.T){
 a,engine:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456"
 if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code,r.Body)}
 q:=&fixtureRejectedQueue{};a.Runs=q
 if r:=request(a,"POST",p+"/queue",`{"message_id":"m","text":"private fresh"}`,"owner");r.Code!=200{t.Fatal(r.Code,r.Body)}
 for _,tc:=range []struct{path,body,owner string;code int}{
  {"/queue-retry",`{"message_id":"m","replacement_id":"retry"}`,"other",404},
  {"/queue-retry",`{"message_id":"m","replacement_id":"m"}`,"owner",400},
  {"/queue-retry",`{"message_id":"m","replacement_id":"retry","text":"injected"}`,"owner",400},
  {"/queue-retry",`{"message_id":"m","replacement_id":"retry"}`,"owner",200},
  {"/queue-discard",`{"message_id":"m","replacement_id":"retry"}`,"owner",400},
  {"/queue-discard",`{"message_id":"m"}`,"owner",200},
 }{r:=request(a,"POST",p+tc.path,tc.body,tc.owner);if r.Code!=tc.code||strings.Contains(r.Body.String(),"private fresh"){t.Fatal(tc,r.Code,r.Body)}}
 if q.retries!=1||q.discards!=1||engine.submits!=0{t.Fatal(q,engine.submits)}
}
