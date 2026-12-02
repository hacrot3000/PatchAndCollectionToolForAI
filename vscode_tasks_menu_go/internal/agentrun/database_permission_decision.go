package agentrun

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// DatabasePermissionDecision binds a native approval to the exact waiting
// attempt, canonical input snapshot, conversation revision and live process
// challenge. Only a server-authenticated owner decision may construct this
// request; it is never populated from provider output.
type DatabasePermissionDecision struct {
 AttemptID, InputSnapshotID, CallID, ArgumentsSHA256, Challenge string
 Revision uint64
 Selected []agentdb.Choice
 // Backend-discovered review, never populated from browser/provider graph.
 EffectReview *agentdb.EffectReview
 SelectedEffects []agentdb.EffectChoice
 OwnerReason string
}
type databasePermissionDecision struct{
 DatabasePermissionDecision
 grants *agentdb.Manager
 scope agentdb.Scope
 target agentdb.Target
 challengeKey,challenge string
 revision uint64
 selected []agentdb.Choice
}
var errDatabaseDecision = errors.New("database approval is not bound to the current native run request")

// PendingDatabasePermission returns only a single unclosed, provenance-bound
// native permission call. The server must still authorize the current owner,
// scope, profile and mode before displaying or accepting a challenge.
func PendingDatabasePermission(record Record)(agentchat.HistoryItem,bool){
 pending:=map[string]agentchat.HistoryItem{}
 seen:=map[string]bool{}
 for _,it:=range record.History{
  switch it.Type{
  case "function_call":
   if it.CallID==""||seen[it.CallID]{return agentchat.HistoryItem{},false}
   seen[it.CallID]=true;pending[it.CallID]=it
  case "function_call_output":
   if _,ok:=pending[it.CallID];!ok{return agentchat.HistoryItem{},false}
   delete(pending,it.CallID)
  }
 }
 if len(pending)!=1{return agentchat.HistoryItem{},false}
 for _,c:=range pending{
  if c.Name==agentdb.PermissionTool&&c.OriginRunID==record.Spec.RunID&&c.ProviderID==record.Spec.ProviderID&&c.ModelID==record.Spec.ModelID&&c.ParentTurnID==record.Spec.ParentTurnID{return c,true}
 }
 return agentchat.HistoryItem{},false
}

func databasePermissionResult(record Record,call agentchat.HistoryItem,selected []agentdb.Choice,ownerReason ...string)(agentchat.HistoryItem,error){
 return databasePermissionDecisionResult(record,call,selected,nil,nil,ownerReason...)
}
func databasePermissionDecisionResult(record Record,call agentchat.HistoryItem,selected []agentdb.Choice,review *agentdb.EffectReview,effects []agentdb.EffectChoice,ownerReason ...string)(agentchat.HistoryItem,error){
 req,err:=agentdb.ParsePermission(call.Arguments);if err!=nil{return agentchat.HistoryItem{},err}
 var output string
 if review!=nil{output,err=agentchat.EncodeCombinedDatabasePermissionResult(req,selected,*review,effects,ownerReason...)}else{
  if len(effects)!=0{return agentchat.HistoryItem{},errDatabaseDecision}
  output,err=agentchat.EncodeDatabasePermissionResult(req,selected,ownerReason...)
 }
 if err!=nil{return agentchat.HistoryItem{},err}
 return agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:output,OriginRunID:record.Spec.RunID,ProviderID:record.Spec.ProviderID,ModelID:record.Spec.ModelID,ParentTurnID:record.Spec.ParentTurnID},nil
}

// DatabasePermissionChallengeKey namespaces process-local challenges by
// immutable run provenance, not the provider's possibly repeated call ID.
func DatabasePermissionChallengeKey(record Record,callID string)string{
 raw,_:=json.Marshal([]string{record.Spec.RunID,record.Spec.AttemptID,record.Spec.ContextSnapshotID,callID})
 digest:=sha256.Sum256(raw)
 return "run-db-"+hex.EncodeToString(digest[:])
}

// DatabasePermissionResult prepares the exact canonical result for building
// the successor context snapshot. It does not install rights or queue work.
func DatabasePermissionResult(record Record,selected []agentdb.Choice,ownerReason ...string)(agentchat.HistoryItem,error){
 c,ok:=PendingDatabasePermission(record);if !ok{return agentchat.HistoryItem{},errDatabaseDecision}
 return databasePermissionResult(record,c,selected,ownerReason...)
}

// DatabaseCombinedPermissionResult prepares the exact successor receipt.
func DatabaseCombinedPermissionResult(record Record,selected []agentdb.Choice,review agentdb.EffectReview,effects []agentdb.EffectChoice,ownerReason ...string)(agentchat.HistoryItem,error){
 c,ok:=PendingDatabasePermission(record);if !ok{return agentchat.HistoryItem{},errDatabaseDecision}
 return databasePermissionDecisionResult(record,c,selected,&review,effects,ownerReason...)
}
func(d *databasePermissionDecision)positive()bool{return len(d.selected)>0||len(d.SelectedEffects)>0}

// ContinueWithDatabasePermissionDecision is the only native approval path.
// The server constructs a verified successor snapshot containing precisely the
// result returned by DatabasePermissionResult. The Manager rechecks the live
// attempt under its mutex before committing the owner decision and RAM grant.
func(m *Manager) ContinueWithDatabasePermissionDecision(runID,newSnapshotID string,req DatabasePermissionDecision,grants *agentdb.Manager,scope agentdb.Scope,target agentdb.Target)(Record,error){
 if grants==nil||((len(req.Selected)>0||len(req.SelectedEffects)>0)&&req.Challenge=="")||req.AttemptID==""||req.InputSnapshotID==""||req.CallID==""{return Record{},errDatabaseDecision}
 release,err:=AcquireRunFence(m.dir,runID);if err!=nil{return Record{},err};defer release()
 record,ok:=m.Get(runID);if !ok{return Record{},errDatabaseDecision}
 c,ok:=PendingDatabasePermission(record);if !ok{return Record{},errDatabaseDecision}
 selected:=append([]agentdb.Choice(nil),req.Selected...)
 req.SelectedEffects=append([]agentdb.EffectChoice(nil),req.SelectedEffects...)
 if req.EffectReview!=nil{
  review:=*req.EffectReview;review.Effects=append([]agentdb.EffectChoice(nil),review.Effects...);req.EffectReview=&review
  if len(selected)==0&&len(req.SelectedEffects)==0{return Record{},errDatabaseDecision}
 }
 result,err:=databasePermissionDecisionResult(record,c,selected,req.EffectReview,req.SelectedEffects,req.OwnerReason);if err!=nil{return Record{},err}
 req.Selected=selected
 decision:=&databasePermissionDecision{DatabasePermissionDecision:req,grants:grants,scope:scope,target:target,challengeKey:DatabasePermissionChallengeKey(record,c.CallID),challenge:req.Challenge,revision:req.Revision,selected:selected}
 return m.continueWithToolResults(runID,[]agentchat.HistoryItem{result},newSnapshotID,req.AttemptID,nil,decision)
}

func guardRunDatabasePermissionContinuation(record Record,results []agentchat.HistoryItem,decision *databasePermissionDecision,epoch string,waiting bool)error{
 c,ok:=PendingDatabasePermission(record)
 if decision==nil{
  // Unsupported-mode/tool denial is still allowed, but a generic native
  // result path cannot manufacture an owner decision even in a multi-call
  // response which is ineligible for a legitimate permission challenge.
  calls:=map[string]bool{}
  for _,it:=range record.History{if it.Type=="function_call"&&it.Name==agentdb.PermissionTool{calls[it.CallID]=true}}
  for _,result:=range results{
   if !calls[result.CallID]{continue}
   var obj struct{Status string `json:"status"`}
   if json.Unmarshal([]byte(result.Content),&obj)==nil&&(obj.Status=="GRANTED"||obj.Status=="DENIED"){return errDatabaseDecision}
  }
  return nil
 }
 if !ok||!waiting||(record.Status!=WaitingTool&&record.Status!=Interrupted)||(record.Status==WaitingTool&&record.WorkerEpoch!=epoch)||record.Spec.AttemptID!=decision.AttemptID||
  record.Spec.ContextSnapshotID!=decision.InputSnapshotID||c.CallID!=decision.CallID||
  agentchat.BodyDigest([]byte(c.Arguments))!=decision.ArgumentsSHA256||
  decision.scope.ConversationID!=record.Spec.ConversationID||decision.challengeKey!=DatabasePermissionChallengeKey(record,c.CallID)||decision.grants==nil||len(results)!=1{return errDatabaseDecision}
 req,err:=agentdb.ParsePermission(c.Arguments)
 if err!=nil||req.Database!=decision.target.Database{return errDatabaseDecision}
 if decision.positive(){
  if decision.EffectReview!=nil{
   if !decision.grants.MatchesCombinedPending(decision.scope,decision.target,decision.challenge,decision.challengeKey,decision.ArgumentsSHA256,decision.revision,req,*decision.EffectReview){return errDatabaseDecision}
  }else if len(decision.SelectedEffects)!=0||!decision.grants.MatchesPending(decision.scope,decision.target,decision.challenge,decision.challengeKey,req,decision.revision){return errDatabaseDecision}
 }else if decision.EffectReview!=nil||req.ProfileID!=decision.target.ProfileID{return errDatabaseDecision}
 expected,err:=databasePermissionDecisionResult(record,c,decision.selected,decision.EffectReview,decision.SelectedEffects,decision.OwnerReason)
 if err!=nil||results[0]!=expected{return errDatabaseDecision}
 return nil
}
