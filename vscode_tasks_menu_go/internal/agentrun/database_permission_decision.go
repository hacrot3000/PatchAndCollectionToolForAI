package agentrun

import (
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
}
type databasePermissionDecision struct{
 DatabasePermissionDecision
 grants *agentdb.Manager
 scope agentdb.Scope
 target agentdb.Target
 callID,challenge string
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

func databasePermissionResult(record Record,call agentchat.HistoryItem,selected []agentdb.Choice)(agentchat.HistoryItem,error){
 req,err:=agentdb.ParsePermission(call.Arguments);if err!=nil{return agentchat.HistoryItem{},err}
 output,err:=agentchat.EncodeDatabasePermissionResult(req,selected);if err!=nil{return agentchat.HistoryItem{},err}
 return agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:output,OriginRunID:record.Spec.RunID,ProviderID:record.Spec.ProviderID,ModelID:record.Spec.ModelID,ParentTurnID:record.Spec.ParentTurnID},nil
}

// DatabasePermissionResult prepares the exact canonical result for building
// the successor context snapshot. It does not install rights or queue work.
func DatabasePermissionResult(record Record,selected []agentdb.Choice)(agentchat.HistoryItem,error){
 c,ok:=PendingDatabasePermission(record);if !ok{return agentchat.HistoryItem{},errDatabaseDecision}
 return databasePermissionResult(record,c,selected)
}

// ContinueWithDatabasePermissionDecision is the only native approval path.
// The server constructs a verified successor snapshot containing precisely the
// result returned by DatabasePermissionResult. The Manager rechecks the live
// attempt under its mutex before committing the owner decision and RAM grant.
func(m *Manager) ContinueWithDatabasePermissionDecision(runID,newSnapshotID string,req DatabasePermissionDecision,grants *agentdb.Manager,scope agentdb.Scope,target agentdb.Target)(Record,error){
 if grants==nil||req.Challenge==""||req.AttemptID==""||req.InputSnapshotID==""||req.CallID==""{return Record{},errDatabaseDecision}
 record,ok:=m.Get(runID);if !ok{return Record{},errDatabaseDecision}
 c,ok:=PendingDatabasePermission(record);if !ok{return Record{},errDatabaseDecision}
 selected:=append([]agentdb.Choice(nil),req.Selected...)
 result,err:=databasePermissionResult(record,c,selected);if err!=nil{return Record{},err}
 req.Selected=selected
 decision:=&databasePermissionDecision{DatabasePermissionDecision:req,grants:grants,scope:scope,target:target,callID:req.CallID,challenge:req.Challenge,revision:req.Revision,selected:selected}
 return m.continueWithToolResults(runID,[]agentchat.HistoryItem{result},newSnapshotID,req.AttemptID,nil,decision)
}

func guardRunDatabasePermissionContinuation(record Record,results []agentchat.HistoryItem,decision *databasePermissionDecision,epoch string,waiting bool)error{
 c,ok:=PendingDatabasePermission(record)
 if decision==nil{
  if !ok{return nil}
  // Unsupported-mode/tool denial is still allowed, but even a generic
  // native-result path cannot manufacture a GRANTED decision receipt.
  for _,result:=range results{
   if result.CallID!=c.CallID{continue}
   var obj struct{Status string `json:"status"`}
   if json.Unmarshal([]byte(result.Content),&obj)==nil&&(obj.Status=="GRANTED"||obj.Status=="DENIED"){return errDatabaseDecision}
  }
  return nil
 }
 if !ok||!waiting||record.WorkerEpoch!=epoch||record.Spec.AttemptID!=decision.AttemptID||
  record.Spec.ContextSnapshotID!=decision.InputSnapshotID||c.CallID!=decision.CallID||
  agentchat.BodyDigest([]byte(c.Arguments))!=decision.ArgumentsSHA256||
  decision.scope.ConversationID!=record.Spec.ConversationID||decision.grants==nil||len(results)!=1{return errDatabaseDecision}
 req,err:=agentdb.ParsePermission(c.Arguments)
 if err!=nil||req.ProfileID!=decision.target.ProfileID||req.Database!=decision.target.Database{return errDatabaseDecision}
 expected,err:=databasePermissionResult(record,c,decision.selected)
 if err!=nil||results[0]!=expected{return errDatabaseDecision}
 return nil
}
