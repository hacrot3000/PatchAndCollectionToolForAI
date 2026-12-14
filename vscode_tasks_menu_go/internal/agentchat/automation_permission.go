package agentchat

import (
 "encoding/json"
 "errors"
 "strings"
 "unicode/utf8"
)

const AutomationPermissionToolName = "taskdeck_automation_permission"
const AutomationPermissionInstructions = "When a needed automation permission is OFF, call taskdeck_automation_permission with permissions (collection, collect_execute, patch) and reason in the owner's language. Request only missing rights actually needed. collection permits reads; collect_execute permits eligible local commands (also needs collection); patch permits automatic native PATCH/UCE approval. No implicit grants between them. Wait for the real owner decision, then continue the same task using only live granted settings. Denial is not permanent: ask again only on a genuinely new need or owner reconsideration, explaining what changed. Never repeat unchanged denial, use ask_user as authorization, bypass approval, or replay executed/UNKNOWN work. These settings apply to this conversation until revoked. Sensitive source masking is a manual owner-only setting: never request its change through this tool, ask_user, or another permission request."

type AutomationPermissionRequest struct {
 Permissions []string `json:"permissions"`
 Reason string `json:"reason"`
}
type AutomationPermissionResult struct {
 Status string `json:"status"`
 Granted []string `json:"granted"`
 Scope string `json:"scope"`
 OwnerReason string `json:"owner_reason,omitempty"`
}
func ParseAutomationPermission(raw string)(AutomationPermissionRequest,error){
 var req AutomationPermissionRequest
 if len(raw)>4096||askUserDecode(raw,&req)!=nil||!askUserText(req.Reason,1200)||len(req.Permissions)<1||len(req.Permissions)>3{return req,errors.New("provide 1-3 distinct permissions and a reason")}
 seen:=map[string]bool{}
 for _,p:=range req.Permissions{
  if (p!="collection"&&p!="collect_execute"&&p!="patch")||seen[p]{return req,errors.New("invalid or duplicate automation permission")}
  seen[p]=true
 }
 return req,nil
}
func EncodeAutomationPermissionResult(req AutomationPermissionRequest,selected []string,reason string)(string,error){
 raw,err:=json.Marshal(req);if err!=nil{return "",err}
 if _,err=ParseAutomationPermission(string(raw));err!=nil{return "",err}
 reason=strings.TrimSpace(reason)
 if !utf8.ValidString(reason)||strings.ContainsRune(reason,0)||len(reason)>1500{return "",ErrInvalidSession}
 allowed:=map[string]bool{};for _,p:=range req.Permissions{allowed[p]=true}
 seen:=map[string]bool{};for _,p:=range selected{if !allowed[p]||seen[p]{return "",ErrInvalidSession};seen[p]=true}
 result:=AutomationPermissionResult{Status:"DENIED",Granted:[]string{},Scope:"conversation_until_revoked",OwnerReason:reason}
 for _,p:=range req.Permissions{if seen[p]{result.Granted=append(result.Granted,p)}}
 if len(result.Granted)>0{result.Status="GRANTED"}
 out,err:=json.Marshal(result);return string(out),err
}
func AutomationPermissionToolSchema()map[string]any{
 return map[string]any{"type":"function","name":AutomationPermissionToolName,"description":AutomationPermissionInstructions,"strict":false,"parameters":map[string]any{"type":"object","additionalProperties":false,"required":[]string{"permissions","reason"},"properties":map[string]any{"permissions":map[string]any{"type":"array","minItems":1,"maxItems":3,"uniqueItems":true,"items":map[string]any{"type":"string","enum":[]string{"collection","collect_execute","patch"}}},"reason":map[string]any{"type":"string","maxLength":1200}}}}
}
func ValidAutomationPermissionRecord(call ToolCallRecord,history []HistoryItem)bool{
 if call.Name!=AutomationPermissionToolName||call.AgentRunID!=""||call.TextFallback||
  call.QueuePath!=""||call.PackageSHA256!=""||call.PackageSize!=0||call.PatchSessionID!=""||
  call.NativeStartedAt!=nil||call.AutoRunOnce||call.SendAfterRetry||call.PromptID!=""||call.SelectedIndex!=0||call.RunID!=""||
  call.ExpectedHead!=""||call.ExpectedBranch!=""||call.WorkspaceStatusSHA256!=""||call.GitIsRepo||
  call.ApprovalExpiresAt!=nil||call.ManualRetryOnly||len(call.Attempts)!=0||call.FailedQueueRetirement!=nil{return false}
 var source *HistoryItem
 for i:=range history{it:=&history[i];if it.Type=="function_call"&&it.CallID==call.CallID{
  if source!=nil||it.Name!=AutomationPermissionToolName||it.OriginRunID!=""||BodyDigest([]byte(it.Arguments))!=call.ArgumentsSHA256{return false};source=it
 }}
 if source==nil{return false}
 req,err:=ParseAutomationPermission(source.Arguments);if err!=nil{return false}
 if call.Status=="pending"{return call.Result==""&&!call.FeedbackSent&&call.FeedbackStatus==""}
 if call.Status!="done"{return false}
 var result AutomationPermissionResult
 if askUserDecode(call.Result,&result)!=nil{return false}
 encoded,err:=EncodeAutomationPermissionResult(req,result.Granted,result.OwnerReason)
 return err==nil&&encoded==call.Result
}

// CommitAutomationPermission atomically records the exact owner decision and
// updates only selected conversation settings under the journal lock. Menu
// changes increment AutomationRevision, so stale cards cannot regrant a revocation.
func(s *Store) CommitAutomationPermission(id,owner,workspace,projectID,callID,digest string,revision,automationRevision uint64,selected []string,reason string)(Session,error){
 var saved Session
 err:=s.withLock(func()error{
  x,err:=s.readLocked(id);if err!=nil{return err}
  if owner!="local"||x.Owner!=owner||x.Workspace!=workspace||x.ProjectID!=projectID||!s.matchesProject(x)||x.Archived||x.Status!="waiting_tool"||x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||x.Revision!=revision||x.AutomationRevision!=automationRevision||len(x.History)==0{return ErrStaleRevision}
  source:=x.History[len(x.History)-1]
  if source.Type!="function_call"||source.CallID!=callID||source.Name!=AutomationPermissionToolName{return ErrStaleRevision}
  idx:=-1
  for i,c:=range x.ToolCalls{if c.CallID==callID{if idx>=0{return ErrInvalidSession};idx=i}}
  if idx<0||x.ToolCalls[idx].Status!="pending"||x.ToolCalls[idx].ArgumentsSHA256!=digest||!ValidAutomationPermissionRecord(x.ToolCalls[idx],x.History){return ErrStaleRevision}
  for _,h:=range x.History{if h.Type=="function_call_output"&&h.CallID==callID{return ErrStaleRevision}}
  req,err:=ParseAutomationPermission(source.Arguments);if err!=nil{return err}
  result,err:=EncodeAutomationPermissionResult(req,selected,reason);if err!=nil{return err}
  if len(selected)>0{
   if x.AutomationRevision==^uint64(0){return ErrInvalidSession}
   x.AutomationRevision++
   for _,p:=range selected{switch p{
   case "collection": on:=true;x.AutoCollection=&on
   case "collect_execute":x.AutoExecuteCollection=true;x.CollectApprovalRevision=x.AutomationRevision;x.StandingCollectAll=true;x.CollectCommandApprovals=nil
   case "patch":x.AutoPatch=true
   }}
  }
  x.ToolCalls[idx].Status="done";x.ToolCalls[idx].Result=result
  x.AppendEvent("automation_permission_decided","waiting_tool",callID,"owner decision recorded")
  saved,err=s.saveSessionLocked(x,revision)
  return err
 })
 return saved,err
}
