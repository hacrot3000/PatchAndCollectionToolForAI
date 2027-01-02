package server

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Independent from Legacy and the suspended Unified creation policy.
// Verified local native Run Manager lane. Shared/remote remain unavailable;
// this does not enable public Unified run creation.
const agentRunDatabaseToolsEnabled = true

// Digest projection is derived from the same canonical records returned by
// GET /runs. It is only a review binding, never an approval or grant token.
type agentRunDBReviewBinding struct {
 AttemptID string `json:"attempt_id"`
 InputSnapshotID string `json:"input_snapshot_id"`
 CallID string `json:"call_id"`
 ArgumentsSHA256 string `json:"arguments_sha256"`
}

func agentRunDBReviewBindings(records []agentrun.Record,enabled bool)map[string]agentRunDBReviewBinding{
 out:=map[string]agentRunDBReviewBinding{}
 if !enabled||!agentdb.ToolsEnabled{return out}
 for _,run:=range records{
  var call agentchat.HistoryItem
  var ok bool
  switch run.Status{
  case agentrun.WaitingTool,agentrun.Interrupted:
   call,ok=agentrun.PendingDatabasePermission(run)
  }
  if !ok&&(run.Status==agentrun.Stopped||run.Status==agentrun.Interrupted||run.Status==agentrun.Failed){
   call,ok=agentrun.PendingDatabaseWrite(run)
  }
  if ok{out[run.Spec.RunID]=agentRunDBReviewBinding{run.Spec.AttemptID,run.Spec.ContextSnapshotID,call.CallID,agentchat.BodyDigest([]byte(call.Arguments))}}
 }
 return out
}

type agentRunDBDecisionRequest struct {
 Action string `json:"action"`
 AttemptID string `json:"attempt_id"`
 InputSnapshotID string `json:"input_snapshot_id"`
 ExpectedRevision uint64 `json:"expected_revision"`
 ArgumentsSHA256 string `json:"arguments_sha256"`
 Challenge string `json:"challenge,omitempty"`
 Selected []agentdb.Choice `json:"selected,omitempty"`
 SelectedEffects []agentdb.EffectChoice `json:"selected_effects,omitempty"`
 EffectGraphDigest string `json:"effect_graph_digest,omitempty"`
 ConfirmExternal bool `json:"confirm_external,omitempty"`
 OwnerReason string `json:"owner_reason,omitempty"`
}

func agentRunDBPermissionBinding(run agentrun.Record, inputs AgentRunInputs, req agentRunDBDecisionRequest, callID string)(agentchat.HistoryItem,error){
 call,ok:=agentrun.PendingDatabasePermission(run)
 if !ok||(run.Status!=agentrun.WaitingTool&&run.Status!=agentrun.Interrupted)||run.Spec.AttemptID!=req.AttemptID||
  run.Spec.ContextSnapshotID!=req.InputSnapshotID||call.CallID!=callID||
  agentchat.BodyDigest([]byte(call.Arguments))!=req.ArgumentsSHA256{
  return agentchat.HistoryItem{},errors.New("database permission call binding changed")
 }
 if err:=agentRunDBInputBinding(run,inputs,callID);err!=nil{return agentchat.HistoryItem{},err}
 return call,nil
}

func(s *Server) agentRunDatabasePermissionAPI(w http.ResponseWriter,r *http.Request,owner,runID,callID string,enabled bool){
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 if !enabled||!agentdb.ToolsEnabled||owner!="local"||aiPlanOwner(r)!=owner||s.Config.SharedServerEnabled||s.DBAdapters==nil{
  http.Error(w,"Run Manager database permissions unavailable",403);return
 }
 var req agentRunDBDecisionRequest
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10));d.DisallowUnknownFields()
 if d.Decode(&req)!=nil{http.Error(w,"invalid database permission decision",400);return}
 var extra any
 if d.Decode(&extra)!=io.EOF||req.AttemptID==""||req.InputSnapshotID==""||
  (req.Action!="prepare"&&req.Action!="decide"&&req.Action!="recover")||
  (req.Action=="recover"&&(req.Challenge!=""||len(req.Selected)!=0||len(req.SelectedEffects)!=0||req.EffectGraphDigest!=""||req.OwnerReason!=""))||
  (req.Action=="prepare"&&(req.Challenge!=""||len(req.Selected)!=0||len(req.SelectedEffects)!=0||req.EffectGraphDigest!=""||req.OwnerReason!="")){
  http.Error(w,"invalid database permission decision binding",400);return
 }
 if (req.Action=="decide"||req.Action=="recover")&&!req.ConfirmExternal{http.Error(w,"explicit owner and provider consent required",403);return}
 manager,err:=s.agentRunManager(owner)
 if err!=nil{http.Error(w,"run manager unavailable",503);return}
 run,ok:=manager.Get(runID)
 if !ok{http.Error(w,"run unavailable",404);return}
 release,ok:=s.lockAgentTurn(owner,run.Spec.ConversationID)
 if !ok{http.Error(w,"conversation busy",409);return};defer release()
 run,ok=manager.Get(runID)
 if !ok{http.Error(w,"run unavailable",404);return}
 if s.Config.SharedServerEnabled{
  registry,registryErr:=s.agentWorkspaceRegistryForOwner(owner)
  if registryErr!=nil{http.Error(w,"workspace registry unavailable",500);return}
  if _,liveErr:=s.agentRequireLiveWorkspaceBinding(r.Context(),run.Spec,owner,registry);liveErr!=nil{http.Error(w,"run workspace binding changed",409);return}
 }
 inputs,err:=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(r.Context(),owner),run.Spec)
 if err!=nil{http.Error(w,"run workspace binding changed",409);return}
 var call agentchat.HistoryItem
 if req.Action!="recover"{
  call,err=agentRunDBPermissionBinding(run,inputs,req,callID)
 }else{err=agentRunDBInputBinding(run,inputs,callID)}
 if err!=nil{http.Error(w,"database permission binding changed; refresh",409);return}
 identity,err:=patchtool.ReadProjectIdentity(inputs.ExecutionWorkspacePath)
 if err!=nil||identity.ID!=inputs.ProjectID{http.Error(w,"execution workspace project changed",409);return}
 store,err:=s.agentChatStore()
 if err!=nil{http.Error(w,"conversation unavailable",503);return}
 x,err:=store.Get(run.Spec.ConversationID,owner)
 if err!=nil||x.Archived||x.Workspace!=s.agentOwnerWorkspace()||x.ProjectID!=inputs.ProjectID||x.Revision!=req.ExpectedRevision{
  http.Error(w,"conversation changed; refresh",409);return
 }
 if !s.agentRunDatabaseAvailable(owner,run.Spec,inputs,x,enabled){http.Error(w,"run native tool capability unavailable",403);return}
 if req.Action=="recover"{
  result,e:=manager.DatabaseWriteRecoveryResult(runID,req.AttemptID,req.InputSnapshotID,callID,req.ArgumentsSHA256)
  if e!=nil{http.Error(w,"no exact known receipt; inspect database state; do not replay",409);return}
  history:=append(append([]agentchat.HistoryItem(nil),run.History...),result)
  snapshots,e:=s.agentContextSnapshotStore(owner);if e!=nil{http.Error(w,"snapshot store unavailable",503);return}
  sources:=append(append([]string(nil),inputs.Snapshot.SourceRefs...),agentNativeToolResultSourceRef(callID))
  snapshot,e:=snapshots.CreateWithPolicy(run.Spec.OwnerWorkspaceID,run.Spec.ConversationID,inputs.ProjectID,history,sources,inputs.Snapshot.Policy)
  if e!=nil{http.Error(w,"receipt snapshot could not be saved",409);return}
  if r.Context().Err()!=nil{return}
  updated,e:=manager.ContinueWithDatabaseWriteReceipt(runID,req.AttemptID,req.InputSnapshotID,callID,req.ArgumentsSHA256,snapshot.ID)
  if e!=nil{http.Error(w,"receipt recovery not committed",409);return}
  s.resumeWorkflowForContinuedRun(owner,runID);writeJSON(w,202,map[string]any{"run":updated});return
 }
 positive:=len(req.Selected)>0||len(req.SelectedEffects)>0
 if (req.Action=="prepare"||positive)&&manager.DatabaseWriteReviewRequired(run,agentRunDBOwnerTurn(run,inputs)){
  http.Error(w,"uncertain native database write; inspect database state before granting again",409);return
 }
 permission,err:=agentdb.ParsePermission(call.Arguments)
 if err!=nil{http.Error(w,"invalid saved permission request",409);return}
 combined:=permission.ReviewDeleteEffects!=""
 if !combined&&(len(req.SelectedEffects)!=0||req.EffectGraphDigest!=""){http.Error(w,"unexpected indirect effect selection",400);return}
 if combined&&(req.Action=="prepare"||positive)&&!agentDBIndirectReviewEnabled{http.Error(w,"indirect effect review is not enabled for Run Manager",403);return}
 scope:=agentDBScope(x)
 key:=agentrun.DatabasePermissionChallengeKey(run,callID)
 w.Header().Set("Cache-Control","no-store")
 // Resolve profile using the canonical owner server, not a worktree.
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 target:=agentdb.Target{ProfileID:permission.ProfileID,Database:permission.Database}
 profileName:=""
 var binding agentDBEffectBinding
 if combined&&(req.Action=="prepare"||positive){
  binding,err=s.agentDBDiscoverDeleteEffectsLocked(r.Context(),x,permission)
  if err!=nil{http.Error(w,err.Error(),409);return}
  target,profileName=binding.target,binding.profileName
  if positive&&binding.review.GraphDigest!=req.EffectGraphDigest{agentDatabaseGrants.RetireSourceEffects(scope,target,permission.ReviewDeleteEffects);http.Error(w,"effect review changed; refresh",409);return}
 }else if req.Action=="prepare"||positive{
  resolved,err:=s.agentDBResolve(x,permission.ProfileID,permission.Database)
  if err!=nil{http.Error(w,err.Error(),403);return}
  defer resolved.clear()
  target,profileName=resolved.Target,resolved.Profile.Name
 }
 if req.Action=="prepare"{
  begin:=func()(agentdb.Pending,error){
   if combined{p,e:=agentDatabaseGrants.BeginCombinedReview(scope,target,key,req.ArgumentsSHA256,x.Revision,profileName,permission,binding.review);return p.Pending,e}
   return agentDatabaseGrants.BeginResolvedAtRevision(scope,target,key,permission,x.Revision,profileName)
  }
  pending,err:=begin()
  if err==agentdb.ErrStale{
   // Preserve concurrent live sibling review. A stopped/superseded
   // run's challenge cannot prevent a fresh review forever.
   if old,ok:=agentDatabaseGrants.Pending(scope);ok{
    obsolete:=old.CallID==key
    if strings.HasPrefix(old.CallID,"run-db-")&&old.CallID!=key{
     obsolete=true
     for _,other:=range manager.List(){
      if (other.Status!=agentrun.WaitingTool&&other.Status!=agentrun.Interrupted)||other.Spec.ConversationID!=x.ID{continue}
      if c,ok:=agentrun.PendingDatabasePermission(other);ok&&agentrun.DatabasePermissionChallengeKey(other,c.CallID)==old.CallID{obsolete=false;break}
     }
    }
    if obsolete{
     agentDatabaseGrants.Cancel(scope,old.ID,old.CallID)
     pending,err=begin()
    }
   }
  }
  if err!=nil{http.Error(w,"another permission review is pending or request changed",409);return}
  response:=map[string]any{"challenge":pending.ID,"profile_name":profileName,"review_revision":x.Revision,"request":pending.Request,"attempt_id":run.Spec.AttemptID,"input_snapshot_id":run.Spec.ContextSnapshotID,"arguments_sha256":req.ArgumentsSHA256}
  if combined{response["effect_review"]=binding.review;response["effect_metadata"]=binding.projection}
  writeJSON(w,200,response)
  return
 }
 var result agentchat.HistoryItem
 if combined&&positive{result,err=agentrun.DatabaseCombinedPermissionResult(run,req.Selected,binding.review,req.SelectedEffects,req.OwnerReason)}else{result,err=agentrun.DatabasePermissionResult(run,req.Selected,req.OwnerReason)}
 if err!=nil{http.Error(w,"invalid grant selection or owner reason (max 1500 UTF-8 bytes; bounded receipt)",400);return}
 history:=append(append([]agentchat.HistoryItem(nil),run.History...),result)
 snapshots,err:=s.agentContextSnapshotStore(owner)
 if err!=nil{http.Error(w,"snapshot store unavailable",503);return}
 sources:=append(append([]string(nil),inputs.Snapshot.SourceRefs...),agentNativeToolResultSourceRef(callID))
 snapshot,err:=snapshots.CreateWithPolicy(run.Spec.OwnerWorkspaceID,run.Spec.ConversationID,inputs.ProjectID,history,sources,inputs.Snapshot.Policy)
 if err!=nil{http.Error(w,"database permission continuation snapshot could not be saved",409);return}
 if r.Context().Err()!=nil{return}
 decision:=agentrun.DatabasePermissionDecision{AttemptID:req.AttemptID,InputSnapshotID:req.InputSnapshotID,CallID:callID,ArgumentsSHA256:req.ArgumentsSHA256,Challenge:req.Challenge,Revision:x.Revision,Selected:req.Selected,OwnerReason:req.OwnerReason}
 if combined&&positive{decision.EffectReview=&binding.review;decision.SelectedEffects=req.SelectedEffects}
 updated,err:=manager.ContinueWithDatabasePermissionDecision(runID,snapshot.ID,decision,agentDatabaseGrants,scope,target)
 if err!=nil{http.Error(w,"database permission decision not committed; refresh and review",409);return}
 s.resumeWorkflowForContinuedRun(owner,runID)
 writeJSON(w,202,map[string]any{"run":updated})
}
