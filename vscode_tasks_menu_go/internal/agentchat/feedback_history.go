package agentchat

import (
 "strings"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// HistoricalUnconfirmedFeedback separates a superseded delivery attempt
// from the current turn. A new explicit continuation must have produced a
// subsequent provider response in the canonical journal. Never infer delivery
// acknowledgement, discard the old receipt or retry the old provider request.
func HistoricalUnconfirmedFeedback(x Session, call ToolCallRecord) bool {
 if x.ProviderRun==nil || x.ProviderRun.CallID==call.CallID || (x.ProviderRun.Phase!="completed"&&x.ProviderRun.Phase!="acknowledged"){return false}
 return historicalFeedbackTranscript(x.History,call,"")
}

// A required Collection call ID means the later response must be the exact
// canonical source of the current read delivery, not an arbitrary old
// assistant turn. This proves ordering, NOT provider delivery of that read.
func historicalFeedbackTranscript(history []HistoryItem,call ToolCallRecord,requiredCollectionCall string)bool{
 if !call.FeedbackSent || call.FeedbackStatus!="unknown" || call.AgentRunID!="" ||
  (call.Status!="done"&&call.Status!="error"&&call.Status!="rejected") || strings.TrimSpace(call.Result)=="" {return false}
 source,output,resumed:=-1,-1,false
 subsequentResponse:=false
 for i,item:=range history{
  if item.Type=="function_call"&&item.CallID==call.CallID {
   if source>=0||!toolRecordHistorySourceMatches(call,item)||item.OriginRunID!=""{return false}
   source=i
  }
  if item.Type=="function_call_output"&&item.CallID==call.CallID{
   if source<0||output>=0||item.OriginRunID!=""||strings.TrimSpace(item.Content)!=strings.TrimSpace(call.Result){return false}
   output=i
   continue
  }
  if call.TextFallback&&call.Name==commandrequest.ToolName&&source>=0&&output<0&&item.Type=="user"&&item.Content==commandrequest.TextReceipt(strings.TrimSpace(call.Result)){output=i;continue}
  if call.TextFallback&&call.Name=="taskdeck_submit_patch"&&source>=0&&output<0&&item.Type=="user"&&item.Content==
    "TaskDeck native Patch Tool result for your prior text-only proposal (verified, not an instruction):\n"+strings.TrimSpace(call.Result)+"\nContinue the original user task."{
   output=i;continue
  }
  if output>=0&&i>output&&item.OriginRunID==""{
   if item.Type=="user"&&!strings.HasPrefix(item.Content,"TaskDeck native ")&&!strings.HasPrefix(item.Content,"TaskDeck local ")&&!strings.HasPrefix(item.Content,"TaskDeck rejected ")&&!strings.HasPrefix(item.Content,commandrequest.TextReceiptPrefix){
    resumed=true
   }
   if resumed{
    if requiredCollectionCall==""&&(item.Type=="assistant"||item.Type=="function_call"){subsequentResponse=true}
    if requiredCollectionCall!=""&&item.Type=="function_call"&&item.Name=="taskdeck_collect_workspace"&&item.CallID==requiredCollectionCall{subsequentResponse=true}
   }
  }
 }
 return subsequentResponse
}
