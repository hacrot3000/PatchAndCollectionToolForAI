package agentchat

import (
 "encoding/json"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// Permission results are historical user decisions, not execution grants.
// A separate process-memory registry is always authoritative at DB egress.
type DatabasePermissionResult struct{
 Status string `json:"status"`
 Granted map[string][]agentdb.Operation `json:"granted"`
 Scope string `json:"scope"`
 OwnerReason string `json:"owner_reason,omitempty"`
 EffectDecision *DatabaseEffectDecision `json:"effect_decision,omitempty"`
}

// Audit only: Selected contains zero-based indices into the exact reviewed
// effect list. No persisted receipt reconstructs RAM permissions.
type DatabaseEffectDecision struct{
 Review agentdb.EffectReview `json:"review"`
 Selected []int `json:"selected"`
}
func EncodeDatabasePermissionResult(req agentdb.PermissionRequest,choices []agentdb.Choice,ownerReason ...string)(string,error){
 return encodeDatabasePermissionResult(req,choices,nil,nil,ownerReason...)
}
func EncodeCombinedDatabasePermissionResult(req agentdb.PermissionRequest,choices []agentdb.Choice,review agentdb.EffectReview,selected []agentdb.EffectChoice,ownerReason ...string)(string,error){
 return encodeDatabasePermissionResult(req,choices,&review,selected,ownerReason...)
}
func encodeDatabasePermissionResult(req agentdb.PermissionRequest,choices []agentdb.Choice,review *agentdb.EffectReview,selected []agentdb.EffectChoice,ownerReason ...string)(string,error){
 if len(ownerReason)>1{return "",ErrInvalidSession}
 reason:=""
 if len(ownerReason)==1{reason=strings.TrimSpace(ownerReason[0]);if !utf8.ValidString(reason)||len(reason)>1500{return "",ErrInvalidSession}}
 if err:=req.Validate();err!=nil{return "",err}
 allowed:=map[agentdb.Choice]bool{}
 for _,t:=range req.Tables{for _,op:=range t.Operations{allowed[agentdb.Choice{Table:t.Table,Operation:op}]=true}}
 seen:=map[agentdb.Choice]bool{}
 for _,c:=range choices{if !allowed[c]||seen[c]{return "",agentdb.ErrDenied};seen[c]=true}
 out:=DatabasePermissionResult{Status:"DENIED",Granted:map[string][]agentdb.Operation{},Scope:"conversation_until_daemon_restart",OwnerReason:reason}
 if review==nil{
  // A flagged request cannot be positively acknowledged by the old
  // direct-only path; denial remains available after restart/profile loss.
  if len(selected)!=0||(req.ReviewDeleteEffects!=""&&len(choices)!=0){return "",agentdb.ErrDenied}
 }else{
  if !agentdb.ValidateCombinedEffectReview(req,*review){return "",agentdb.ErrDenied}
  requested:=map[agentdb.EffectChoice]bool{}
  for _,e:=range review.Effects{requested[e]=true}
  checked:=map[agentdb.EffectChoice]bool{}
  for _,e:=range selected{if !requested[e]||checked[e]{return "",agentdb.ErrDenied};checked[e]=true}
  decision:=&DatabaseEffectDecision{Review:*review,Selected:[]int{}}
  for i,e:=range review.Effects{if checked[e]{decision.Selected=append(decision.Selected,i)}}
  out.EffectDecision=decision
 }
 if len(choices)>0||len(selected)>0{out.Status="GRANTED"}
 for _,t:=range req.Tables{for _,op:=range t.Operations{if seen[agentdb.Choice{Table:t.Table,Operation:op}]{out.Granted[t.Table]=append(out.Granted[t.Table],op)}}}
 raw,err:=json.Marshal(out)
 if err!=nil||len(raw)>4096{return "",ErrInvalidSession}
 return string(raw),nil
}
func ValidDatabasePermissionRecord(call ToolCallRecord,history []HistoryItem)bool{
 if call.Name!=agentdb.PermissionTool||call.AgentRunID!=""||call.TextFallback||
  call.QueuePath!=""||call.PackageSHA256!=""||call.PackageSize!=0||call.PatchSessionID!=""||
  call.NativeStartedAt!=nil||call.AutoRunOnce||call.SendAfterRetry||call.PromptID!=""||call.SelectedIndex!=0||call.RunID!=""||
  call.ExpectedHead!=""||call.ExpectedBranch!=""||call.WorkspaceStatusSHA256!=""||call.GitIsRepo||
  call.ApprovalExpiresAt!=nil||call.ManualRetryOnly||len(call.Attempts)!=0||call.FailedQueueRetirement!=nil{return false}
 var source *HistoryItem
 for i:=range history{it:=&history[i];if it.Type=="function_call"&&it.CallID==call.CallID{
  if source!=nil||it.Name!=agentdb.PermissionTool||it.OriginRunID!=""||BodyDigest([]byte(it.Arguments))!=call.ArgumentsSHA256{return false};source=it
 }}
 if source==nil{return false}
 req,err:=agentdb.ParsePermission(source.Arguments);if err!=nil{return false}
 if call.Status=="pending"{return call.Result==""&&!call.FeedbackSent&&call.FeedbackStatus==""}
 if call.Status!="done"{return false}
 var result DatabasePermissionResult
 if askUserDecode(call.Result,&result)!=nil{return false}
 var choices []agentdb.Choice
 for table,ops:=range result.Granted{for _,op:=range ops{choices=append(choices,agentdb.Choice{Table:table,Operation:op})}}
 var expected string
 if decision:=result.EffectDecision;decision!=nil{
  if decision.Selected==nil{return false}
  var selected []agentdb.EffectChoice
  for _,i:=range decision.Selected{if i<0||i>=len(decision.Review.Effects){return false};selected=append(selected,decision.Review.Effects[i])}
  expected,err=EncodeCombinedDatabasePermissionResult(req,choices,decision.Review,selected,result.OwnerReason)
 }else{expected,err=EncodeDatabasePermissionResult(req,choices,result.OwnerReason)}
 return err==nil&&expected==call.Result
}

// Only user-decision tools, never arbitrary non-Patch model output, may use
// the normal once-only provider feedback delivery path.
func ValidUserDecisionRecord(call ToolCallRecord,history []HistoryItem)bool{
 return call.Status=="done"&&(ValidAskUserRecord(call,history)||ValidDatabasePermissionRecord(call,history)||ValidAutomationPermissionRecord(call,history)||ValidCommandRequestRecord(call,history))
}
