package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strconv"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func(s *Server)autoResumeRecoveredCollectionOne(ctx context.Context,store *agentchat.Store,id string)bool{
 if ctx.Err()!=nil||s.Config.SharedServerEnabled||s.agentConversationRequiresRunContinuation("local",id){return false}
 release,ok:=s.lockAgentTurn("local",id)
 if !ok{return false}
 x,err:=store.Get(id,"local")
 if err!=nil||x.Workspace!=s.Workspace{release();return false}
 if agentUnknownCollectionResumeCandidate(x){
  // No pre-admission "attempted" tombstone: if the daemon dies before
  // PREPARED, the next scheduler may still admit this exact NEW request.
  release()
  return s.autoResumeUnknownCollection(ctx,store,x)
 }
 if !agentRecoveredCollectionResumeCandidate(x){release();return false}
 runID:=x.ProviderRun.ID
 release()
 // The attempt marker belongs in the NEW message's PREPARED CAS, not a
 // pre-admission write. A crash or a temporary lease/format failure before
 // admission must not consume the only authorized recovery.
 msg:=recoveredCollectionResumeMessage(runID)
 requestID:="collect-recovered-"+agentchat.ProviderPayloadDigest([]byte(id+"\x00"+runID))
 body,err:=json.Marshal(map[string]any{"message":msg,"confirm_external":true,"expected_revision":x.Revision,"request_id":requestID})
 if err!=nil{return false}
 req:=httptest.NewRequest(http.MethodPost,"/api/agent/sessions/"+id+"/messages",bytes.NewReader(body)).
  WithContext(context.WithValue(collectionContinuationContext(ctx),recoveredCollectionAutoResumeKey{},runID))
 req.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder()
 s.agentChatMessageForOwner(w,req,id,x.Owner)
 if w.Code!=http.StatusOK&&ctx.Err()==nil{
  release,ok:=s.lockAgentTurn(x.Owner,id)
  if ok{
   defer release()
   current,e:=store.Get(id,x.Owner)
   // Only failures before admission can be deferred. If PREPARED was
   // committed, its new run ID owns recovery; never resubmit it here.
   if e==nil&&current.Workspace==s.Workspace&&current.ProviderRun!=nil&&current.ProviderRun.ID==runID&&agentRecoveredCollectionResumeCandidate(current){
    current.AppendEvent("collection_recovered_deferred",current.Status,current.ProviderRun.CallID,runID)
    if _,e=store.Save(current,current.Revision);e==nil{
     s.recordAgentDebugEvent(x.Owner,id,current.ProviderRun.CallID,"collection","collection.recovered_resume_deferred","HTTP_"+strconv.Itoa(w.Code),"New recovery admission deferred; no old provider request replayed")
    }
   }
  }
 }
 return true
}

type recoveredCollectionAutoResumeKey struct{}

func recoveredCollectionResumeMessage(runID string)string{
 return "TaskDeck user-authorized recovery of the ORIGINAL unfinished conversation after a verified local Collection validation failure. This is a new continuation, not replay of provider run "+runID+". Preserve all native Patch receipts and plan acceptance. Correct the rejected request using the current native COLLECT contract, choose a narrower action, and never assume the rejected request produced evidence."
}

// Private in-process provenance, never a wire field or header.
type collectionAutoResumeContextKey struct{}

func collectionAutoResumeRunID(ctx context.Context)string{
 id,_:=ctx.Value(collectionAutoResumeContextKey{}).(string)
 return id
}

func(s *Server)autoResumeUnknownCollection(ctx context.Context,store *agentchat.Store,x agentchat.Session)bool{
 if ctx.Err()!=nil{return false}
 run:=*x.ProviderRun
 body,err:=json.Marshal(map[string]any{
  "message":"Resume the original unfinished task after an interrupted read-only Collection delivery.",
  "confirm_external":true,"expected_revision":x.Revision,
  "request_id":"collect-auto-resume-"+x.ID+"-"+run.ID,
  "resume_collection_run_id":run.ID,
 })
 if err!=nil{return false}
 req:=httptest.NewRequest(http.MethodPost,"/api/agent/sessions/"+x.ID+"/messages",bytes.NewReader(body)).
  WithContext(context.WithValue(ctx,collectionAutoResumeContextKey{},run.ID))
 req.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder()
 s.agentChatMessageForOwner(w,req,x.ID,x.Owner)
 // A successful admission changes the run ID atomically. A failed
 // admission can be retried after backoff without replaying an admitted run.
 if w.Code!=http.StatusOK&&ctx.Err()==nil{
  release,ok:=s.lockAgentTurn(x.Owner,x.ID)
  if ok{
   defer release()
   current,e:=store.Get(x.ID,x.Owner)
   if e==nil&&current.Workspace==s.Workspace&&current.ProviderRun!=nil&&
    current.ProviderRun.ID==run.ID&&current.ProviderRun.Phase=="unknown"&&current.Status=="failed"&&
    agentchat.CollectionAutoResumeAllowed(current){
    current.AppendEvent("collection_auto_resume_deferred",current.Status,run.CallID,run.ID)
    if _,e=store.Save(current,current.Revision);e==nil{
     s.recordAgentDebugEvent(x.Owner,x.ID,run.CallID,"collection","collection.auto_resume_deferred","HTTP_"+strconv.Itoa(w.Code),"New Collection continuation admission deferred; old provider request was not replayed")
    }
   }
  }
 }
 return true
}


// Definite rejected message delivery is safe to rebase as a NEW inference
// request, never a replay of an old provider ID or an executed native tool.
type rejectedMessageAutoResumeKey struct{}
const rejectedMessageResumeInstruction="TaskDeck user-authorized continuation of the ORIGINAL unfinished task after a provider rejected the previous AI request. Use the retained conversation, source and native receipts. Continue the next feasible step using currently advertised tools. Do not repeat any completed or uncertain native operation, infer new permission or treat the previous provider error as completion."

func agentRejectedMessageResumeState(x agentchat.Session,now time.Time)string{
 r:=x.ProviderRun
 if x.Status!="failed"||r==nil||r.Kind!="message"||r.Phase!="rejected"||
  r.UsageRecorded||!agentchat.DefiniteProviderHTTPRejection(r.RejectionHTTPStatus){return "not_definite_message_rejection"}
 if x.Owner!="local"||x.Archived||x.TaskPlan!=nil||!x.AutoContinueText||x.RetryMode!=agentchat.RetryUnlimited{return "owner_grant_unavailable"}
 if x.PendingUserTurn!=nil||agentchat.HasUnresolvedWork(x)||agentDBUnconfirmedSinceOwnerMessage(x){return "unresolved_work"}
 if len(x.History)==0||r.ProviderFingerprint==""{return "missing_canonical_request"}
 tail:=x.History[len(x.History)-1]
 if tail.Type!="user"||tail.OriginRunID!=""{return "missing_canonical_request"}
 for _,call:=range x.ToolCalls{
  if (call.Status=="done"||call.Status=="error"||call.Status=="rejected")&&
   (!call.FeedbackSent||call.FeedbackStatus!="acknowledged"){return "unacknowledged_feedback"}
 }
 if now.Before(r.UpdatedAt.Add(10*time.Second)){return "retry_deferred"}
 for i:=len(x.Events)-1;i>=0;i--{
  e:=x.Events[i]
  if e.At.Before(r.CreatedAt){break}
  if e.Kind=="message_retry_deferred"&&e.Detail==r.ID{
   if now.Before(e.At.Add(30*time.Second)){return "retry_deferred"}
   break
  }
 }
 return "ready"
}
func agentRejectedMessageResumeCandidate(x agentchat.Session)bool{
 return agentRejectedMessageResumeState(x,time.Now().UTC())=="ready"
}
func(s *Server)autoResumeRejectedMessageOne(ctx context.Context,store *agentchat.Store,id string)bool{
 if ctx.Err()!=nil||s.Config.SharedServerEnabled||s.agentConversationRequiresRunContinuation("local",id){return false}
 x,e:=store.Get(id,"local")
 if e!=nil||x.Workspace!=s.Workspace||!agentRejectedMessageResumeCandidate(x){return false}
 runID:=x.ProviderRun.ID
 body,e:=json.Marshal(map[string]any{"message":rejectedMessageResumeInstruction,"confirm_external":true,"expected_revision":x.Revision,"request_id":"message-retry-"+agentchat.ProviderPayloadDigest([]byte(id+"\x00"+runID))})
 if e!=nil{return false}
 req:=httptest.NewRequest(http.MethodPost,"/api/agent/sessions/"+id+"/messages",bytes.NewReader(body)).
 WithContext(context.WithValue(collectionContinuationContext(ctx),rejectedMessageAutoResumeKey{},runID))
 req.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder()
 s.agentChatMessageForOwner(w,req,id,"local")
 if w.Code!=http.StatusOK&&ctx.Err()==nil{
  release,ok:=s.lockAgentTurn("local",id);if ok{
   defer release()
   fresh,e:=store.Get(id,"local")
   if e==nil&&fresh.Workspace==s.Workspace&&fresh.ProviderRun!=nil&&fresh.ProviderRun.ID==runID&&agentRejectedMessageResumeCandidate(fresh){
    fresh.AppendEvent("message_retry_deferred",fresh.Status,"",runID)
    if _,e=store.Save(fresh,fresh.Revision);e==nil{
     s.recordAgentDebugEvent("local",id,"","provider_retry","message.retry_deferred","HTTP_"+strconv.Itoa(w.Code),"Fresh message retry admission deferred; no old request or native tool was replayed")
    }
   }
  }
 }
 return true
}
