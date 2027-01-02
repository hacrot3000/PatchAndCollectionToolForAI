package server

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// Standing CER consent is process-local, local-owner only, and never part
// of a provider request, shared transcript, continuation or durable replay.
type cerStandingKey struct {
 Namespace,Owner,Project,Workspace,Generation,Session,TargetType,Profile,Revision,Label string
}
type cerStandingContextKey struct{}
var cerStanding=struct{
 sync.Mutex
 grants map[cerStandingKey]bool
 attempts map[cerAutoKey]bool
}{grants:map[cerStandingKey]bool{},attempts:map[cerAutoKey]bool{}}

func(s *Server) cerStandingKey(e commandrequest.Entry)cerStandingKey{
 b:=e.Scope
 return cerStandingKey{s.agentRuntimeNamespace(s.Workspace),b.Owner,b.ProjectID,b.Workspace,b.Generation,b.SessionID,e.Block.Target.Type,e.Block.Target.ProfileID,b.TargetRevision,b.TargetLabel}
}
func(s *Server) cerStandingSet(e commandrequest.Entry,allow bool)error{
 if s.Config.SharedServerEnabled||e.Scope.Owner!="local"{return errors.New("standing command execution is local-owner only")}
 key:=s.cerStandingKey(e)
 cerStanding.Lock();defer cerStanding.Unlock()
 if !allow{delete(cerStanding.grants,key);return nil}
 if len(cerStanding.grants)>=1024&&!cerStanding.grants[key]{return errors.New("standing command grant limit reached")}
 cerStanding.grants[key]=true
 return nil
}
func(s *Server) cerStandingAllowed(e commandrequest.Entry)bool{
 if s.Config.SharedServerEnabled||e.Scope.Owner!="local"{return false}
 key:=s.cerStandingKey(e)
 cerStanding.Lock();defer cerStanding.Unlock()
 return cerStanding.grants[key]
}
func(s *Server) cerStandingClear(owner,id string){
 ns:=s.agentRuntimeNamespace(s.Workspace)
 cerStanding.Lock();defer cerStanding.Unlock()
 for key:=range cerStanding.grants{if key.Namespace==ns&&key.Owner==owner&&key.Session==id{delete(cerStanding.grants,key)}}
}
func(s *Server) cerStandingHasSession(x agentchat.Session)bool{
 if s.Config.SharedServerEnabled||x.Owner!="local"||x.Archived||!x.CommandRequestEnabled{return false}
 ns:=s.agentRuntimeNamespace(s.Workspace)
 cerStanding.Lock();defer cerStanding.Unlock()
 for key:=range cerStanding.grants{if key.Namespace==ns&&key.Owner==x.Owner&&key.Project==x.ProjectID&&key.Session==x.ID{return true}}
 return false
}
// A mixed-target request remains in review until every target is granted.
// Never skip an unapproved dependent block or auto-send previously manual
// results. Only a pristine all-pending batch can receive standing approval.
func(s *Server) cerStandingPlan(base commandrequest.Scope,j agentchat.CommandRequestJournal,enabled bool)map[string]string{
 if !enabled||s.Config.SharedServerEnabled||base.Owner!="local"||j.Ledger.SubmissionDigest!=""||len(j.Ledger.Entries)==0{return nil}
 digests:=map[string]string{}
 for _,e:=range j.Ledger.Entries{
  if e.Status!=commandrequest.Pending||!s.cerStandingAllowed(e){return nil}
  live:=s.commandRequestResolve(base,e.Block)
  if !live.Available||live.Scope!=e.Scope{return nil}
  digest,err:=commandrequest.ApprovalDigest(live.Scope,e.Block)
  if err!=nil{return nil}
  digests[e.Block.ID]=digest
 }
 cerStanding.Lock();defer cerStanding.Unlock()
 if cerStanding.attempts[s.cerAutoScopeKey(base)]||len(cerStanding.attempts)>=4096{return nil}
 return digests
}
func(s *Server) cerStandingClaim(base commandrequest.Scope,j agentchat.CommandRequestJournal)bool{
 key:=s.cerAutoScopeKey(base)
 cerStanding.Lock();defer cerStanding.Unlock()
 if s.Config.SharedServerEnabled||base.Owner!="local"||len(j.Ledger.Entries)==0||cerStanding.attempts[key]||len(cerStanding.attempts)>=4096{return false}
 for _,e:=range j.Ledger.Entries{if e.Status!=commandrequest.Pending||!cerStanding.grants[s.cerStandingKey(e)]{return false}}
 cerStanding.attempts[key]=true
 return true
}
func(s *Server) cerStandingBegin(ctx context.Context,e commandrequest.Entry,begin func()error)error{
 automatic,_:=ctx.Value(cerStandingContextKey{}).(bool)
 if !automatic{return begin()}
 cerStanding.Lock();defer cerStanding.Unlock()
 if !cerStanding.grants[s.cerStandingKey(e)]{return errCERAutoCancelled}
 return begin()
}
func(s *Server) cerStandingCommitSend(ctx context.Context,b *cerAutoBatch,j agentchat.CommandRequestJournal)bool{
 automatic,_:=ctx.Value(cerStandingContextKey{}).(bool)
 if !automatic{return b.commitSend()}
 cerStanding.Lock();defer cerStanding.Unlock()
 for _,e:=range j.Ledger.Entries{
  if e.Status==commandrequest.Pending||e.Status==commandrequest.Running||e.Status==commandrequest.Unknown||!cerStanding.grants[s.cerStandingKey(e)]{return false}
 }
 return b.commitSend()
}
// A fresh owner click grants the exact server-resolved target. If the whole
// current batch is now authorized, reuse the existing execute/send path
// including its captured notes. Other targets are not implicitly authorized.
func(s *Server) cerStandingReview(ctx context.Context,base commandrequest.Scope,j agentchat.CommandRequestJournal,e commandrequest.Entry,found,enabled bool,a *commandRequestAction)error{
 if !found||s.Config.SharedServerEnabled||base.Owner!="local"{return errors.New("standing command execution unavailable")}
 if a.Action=="revoke_auto_execute"{return s.cerStandingSet(e,false)}
 if !enabled||e.Status!=commandrequest.Pending||!a.ConfirmExecution||!a.ConfirmExternal||j.Ledger.SubmissionDigest!=""{return errors.New("explicit target and provider consent required")}
 live:=s.commandRequestResolve(base,e.Block)
 digest,_:=commandrequest.ApprovalDigest(live.Scope,e.Block)
 if !live.Available||live.Scope!=e.Scope||digest==""||digest!=a.ReviewDigest{return errors.New("reviewed target changed")}
 if s.sharedCERAdmission(ctx,base.Owner,e.Block.Target)!=nil||s.agentLiveProviderAdmission(ctx,base.Owner)!=nil{return errors.New("live execution or provider admission refused")}
 if err:=s.cerStandingGrantForBatch(e,a.BatchID,j.ArgumentsSHA256);err!=nil{return err}
 if digests:=s.cerStandingPlan(base,j,enabled);len(digests)>0{
  a.Action="execute_all_send"
  a.Automatic=true
  a.ReviewDigests=digests
 }
 return nil
}

// Existing bounded local scheduler uses the same authenticated review
// endpoint, turn lease, digest checks, Begin/Finish and result admission as
// manual execution. GET never executes; automatic POST checks the grant again.
func(s *Server) cerStandingWorker(ctx context.Context,store *agentchat.Store,id string)bool{
 x,err:=store.Get(id,"local")
 if err!=nil||!s.cerStandingHasSession(x)||ctx.Err()!=nil{return false}
 invoke:=func(lane,runID,call string)bool{
  if ctx.Err()!=nil{return false}
  key:=s.cerAutoKey(x.Owner,lane,id,call)
  if lane=="run"{key=s.cerAutoKey(x.Owner,lane,runID,call)}
  cerStanding.Lock();attempted:=cerStanding.attempts[key];cerStanding.Unlock()
  if attempted{return false}
  scope,targetID:="sessions",id
  if lane=="run"{scope,targetID="runs",runID}
  handler:=func(w http.ResponseWriter,r *http.Request){
   if lane=="run"{s.agentRunCommandRequestAPI(w,r,x.Owner,runID,call,false)}else{s.agentCommandRequestAPI(w,r,id,call)}
  }
  readReq,err:=newAgentInternalToolRequest(ctx,http.MethodGet,scope,targetID,call,"command-request",nil)
  if err!=nil{return false}
  w:=httptest.NewRecorder();handler(w,readReq)
  if w.Code!=200{return false}
  var v struct{
   Revision uint64 `json:"revision"`
   ArgumentsSHA256 string `json:"arguments_sha256"`
   AutoExecuteReady bool `json:"auto_execute_ready"`
   Blocks []commandRequestBlockView `json:"blocks"`
  }
  if json.Unmarshal(w.Body.Bytes(),&v)!=nil||!v.AutoExecuteReady{return false}
  a:=commandRequestAction{Action:"execute_all_send",Automatic:true,Revision:v.Revision,ArgumentsSHA256:v.ArgumentsSHA256,ConfirmExecution:true,ConfirmExternal:true,BatchID:"standing-"+agentchat.BodyDigest([]byte(call+time.Now().UTC().String()))[:32],ReviewDigests:map[string]string{}}
  for _,b:=range v.Blocks{if !b.CanExecute||b.Status!=commandrequest.Pending{return false};a.ReviewDigests[b.Block.ID]=b.ReviewDigest}
  raw,err:=json.Marshal(a);if err!=nil{return false}
  req,err:=newAgentInternalToolRequest(ctx,http.MethodPost,scope,targetID,call,"command-request",bytes.NewReader(raw))
  if err!=nil{return false}
  req.Header.Set("Content-Type","application/json")
  w=httptest.NewRecorder();handler(w,req)
  return true
 }
 if x.Status=="waiting_tool"{
  for _,c:=range x.ToolCalls{if c.Name==commandrequest.ToolName&&c.Status=="pending"&&agentFeedbackCallIsCurrent(x,c.CallID){if invoke("session","",c.CallID){return true}}}
 }
 runs,err:=s.completedAgentRuns(x.Owner,id);if err!=nil{return false}
 for _,r:=range runs{
  if r.Status!=agentrun.WaitingTool{continue}
  if call,ok:=agentrun.PendingCommandRequest(r);ok&&invoke("run",r.Spec.RunID,call.CallID){return true}
 }
 return false
}


// An early Cancel must not be undone by the still-in-flight Allow POST.
// Lock order: standing registry, then batch registry. Cancel records its
// batch intent before clearing grants, without holding the batch lock.
func(s *Server) cerStandingGrantForBatch(e commandrequest.Entry,batchID,digest string)error{
 if s.Config.SharedServerEnabled||e.Scope.Owner!="local"||!cerAutoID.MatchString(batchID)||len(digest)!=64{return errors.New("invalid standing approval identity")}
 key:=s.cerStandingKey(e)
 cerStanding.Lock();defer cerStanding.Unlock()
 cerAutoBatches.Lock();defer cerAutoBatches.Unlock()
 now:=time.Now()
 for k,expiry:=range cerAutoBatches.early{if !now.Before(expiry){delete(cerAutoBatches.early,k)}}
 if _,cancelled:=cerAutoBatches.early[cerAutoEarlyCancel{s.cerAutoScopeKey(e.Scope),batchID,digest}];cancelled||len(cerAutoBatches.early)>=256{return errCERAutoCancelled}
 if len(cerStanding.grants)>=1024&&!cerStanding.grants[key]{return errors.New("standing command grant limit reached")}
 cerStanding.grants[key]=true
 return nil
}

// The caller has resolved the authenticated owner and canonical session.
// A different active batch token cannot revoke this batch's permission.
// A valid early/late cancellation still revokes future standing consent.
func(s *Server) cerStandingCancelBatch(owner,id string,key cerAutoKey,batchID,digest string)(string,bool){
 if b:=s.cerAutoLookup(key);b!=nil&&(b.id!=batchID||b.digest!=digest){return "not_active",false}
 phase:=s.cerAutoCancel(key,batchID,digest)
 if s.Config.SharedServerEnabled||owner!="local"{return phase,false}
 s.cerStandingClear(owner,id)
 return phase,true
}
