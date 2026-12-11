package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strconv"
 "strings"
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


// A failed inference may be rebased as a NEW stateless request once the
// canonical message or read-only Manifest receipt is present. Delivery of
// the old provider request remains unconfirmed; no native replay.
type rejectedMessageAutoResumeKey struct{}
const rejectedMessageResumeInstruction="TaskDeck user-authorized continuation of the ORIGINAL unfinished task after the previous AI request failed or its response could not be committed. Use the retained conversation, source and native receipts. Continue the next feasible step using currently advertised tools. Do not repeat any completed or uncertain native operation, infer new permission or treat the previous provider error as completion."

// Match only the restart reconciliation event of the current exact egress.
// A generic network failure, a user Stop, or a prior run's marker is not a
// startup continuation grant. The old UNKNOWN request is never replayed.
func agentRestartInterruptedInference(x agentchat.Session)bool{
 r:=x.ProviderRun
 if x.Status!="failed"||r==nil||r.Phase!="unknown"||r.UsageRecorded{return false}
 _,seqText,ok:=strings.Cut(r.ID,"-e");if !ok{return false}
 seq,err:=strconv.ParseUint(seqText,10,64);if err!=nil||seq==0{return false}
 egress,interrupted:=false,false
 for _,e:=range x.Events{
  if e.Seq<seq{continue}
  if e.Seq==seq&&e.Kind=="provider_egress"&&e.CallID==r.CallID&&e.Detail==r.Kind{egress=true}
  if e.Seq>seq&&e.Kind=="turn_interrupted"&&e.Status=="failed"&&e.Detail=="provider_egress_after_restart_unknown"&&!e.At.Before(r.CreatedAt){interrupted=true}
  if e.Seq>seq&&(e.Kind=="turn_cancelled"||e.Kind=="turn_cancel_requested"||e.Kind=="turn_started"||e.Kind=="provider_egress"){return false}
 }
 return egress&&interrupted
}

func agentRejectedMessageResumeState(x agentchat.Session,now time.Time)string{
 r:=x.ProviderRun
 if x.Status!="failed"||r==nil{return "not_recoverable_inference"}
 restart:=agentRestartInterruptedInference(x)
 if r.Kind!="message"&&r.Kind!="ai_manifest"&&!(restart&&r.Kind=="collection"){return "not_recoverable_inference"}
 // A failed recovery of a prior feedback/Collection receipt still needs
 // its original mandatory receipt and the dedicated recovery lane.
 if restart&&(r.FeedbackAutoResume||r.CollectionAutoResume){return "owner_grant_unavailable"}
 switch r.Phase{
 case "rejected","unknown","acknowledged":
 default:return "not_recoverable_inference"
 }
 if x.Owner!="local"||x.Archived{return "owner_grant_unavailable"}
 // Restart recovery continues a previously admitted turn once. It is
 // independent of Retry Off/5/Unlimited and does not enable Auto Continue.
 // A paused plan is an explicit stop, not permission to restart.
 if restart{
  if x.TaskPlan!=nil&&x.TaskPlan.State!="active"{return "owner_grant_unavailable"}
 }else if x.TaskPlan!=nil||!x.AutoContinueText||x.RetryMode!=agentchat.RetryUnlimited{return "owner_grant_unavailable"}
 if x.PendingUserTurn!=nil||agentchat.HasUnresolvedWork(x)||agentDBUnconfirmedSinceOwnerMessage(x){return "unresolved_work"}
 if len(x.History)==0||r.ProviderFingerprint==""{return "missing_canonical_request"}
 tail:=x.History[len(x.History)-1]
 if tail.OriginRunID!=""{return "missing_canonical_request"}
 if r.Kind=="message"{
  if tail.Type!="user"||r.CallID!=""{return "missing_canonical_request"}
 }else if r.Kind=="collection"{
  if _,ok:=agentchat.CollectionResumeReceipt(x);!ok{return "missing_canonical_request"}
 }else if _,ok:=agentFailedManifestPair(x);!ok{return "missing_canonical_request"}
 for _,call:=range x.ToolCalls{
  if (call.Status=="done"||call.Status=="error"||call.Status=="rejected")&&
   (!call.FeedbackSent||call.FeedbackStatus!="acknowledged"){return "unacknowledged_feedback"}
 }
 if !restart&&now.Before(r.UpdatedAt.Add(10*time.Second)){return "retry_deferred"}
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


// The manifest receipt is local read-only evidence, not proof of delivery.
// Keep its exact pair mandatory on the fresh inference wire.
func agentFailedManifestPair(x agentchat.Session)(int,bool){
 r:=x.ProviderRun
 n:=len(x.History)
 if r==nil||r.Kind!="ai_manifest"||r.CallID==""||n<2{return -1,false}
 out:=x.History[n-1]
 if out.Type!="function_call_output"||out.CallID!=r.CallID||out.OriginRunID!=""||out.Content==""{return -1,false}
 source:=-1
 for i,it:=range x.History[:n-1]{
  if it.CallID!=r.CallID{continue}
  if source>=0||it.Type!="function_call"||it.Name!=agentchat.AIManifestToolName||it.OriginRunID!=""{return -1,false}
  source=i
 }
 return source,source>=0
}
func agentFailedManifestResumeProjection(x agentchat.Session,history []agentchat.HistoryItem,next agentchat.HistoryItem)([]agentchat.HistoryItem,[]agentchat.HistoryItem,bool){
 source,ok:=agentFailedManifestPair(x)
 if !ok||len(history)<len(x.History){return nil,nil,false}
 for i,it:=range x.History{if history[i]!=it{return nil,nil,false}}
 last:=len(x.History)-1
 retained:=make([]agentchat.HistoryItem,0,len(history)-2)
 for i,it:=range history{if i!=source&&i!=last{retained=append(retained,it)}}
 return retained,[]agentchat.HistoryItem{history[source],history[last],next},true
}
