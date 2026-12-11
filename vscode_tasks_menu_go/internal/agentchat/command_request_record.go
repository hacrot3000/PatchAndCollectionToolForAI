package agentchat

import (
	"encoding/json"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// ValidCommandRequestRecord checks canonical proposal/result binding. This
// is structural validation only, not an authorization or proof of execution.
// Only the private journal admission path may create a completed record.
func ValidCommandRequestRecord(call ToolCallRecord,history []HistoryItem)bool{
	if call.Name!=commandrequest.ToolName||call.AgentRunID!=""||
		call.QueuePath!=""||call.PackageSHA256!=""||call.PackageSize!=0||call.PatchSessionID!=""||
		call.NativeStartedAt!=nil||call.AutoRunOnce||call.SendAfterRetry||call.PromptID!=""||call.SelectedIndex!=0||call.RunID!=""||
		call.ExpectedHead!=""||call.ExpectedBranch!=""||call.WorkspaceStatusSHA256!=""||call.GitIsRepo||
		call.ApprovalExpiresAt!=nil||call.ManualRetryOnly||len(call.Attempts)!=0||call.FailedQueueRetirement!=nil{return false}
	var source *HistoryItem
	index:=-1
	for i:=range history{
		h:=&history[i]
		if h.Type=="function_call"&&h.CallID==call.CallID{
			if source!=nil||h.Name!=call.Name||h.OriginRunID!=""||BodyDigest([]byte(h.Arguments))!=call.ArgumentsSHA256{return false}
			source=h;index=i
		}
	}
	if source==nil{return false}
	req,err:=commandrequest.Parse(source.Arguments)
	if err!=nil{return false}
	if call.TextFallback{
		if index<1||history[index-1].Type!="assistant"||history[index-1].OriginRunID!=""{return false}
		_,proposal,err:=commandrequest.ParseText(history[index-1].Content)
		if err!=nil{return false}
		b,err:=json.Marshal(proposal)
		if err!=nil||string(b)!=source.Arguments{return false}
	}
	if call.Status=="pending"{return call.Result==""&&!call.FeedbackSent&&call.FeedbackStatus==""}
	if call.Status!="done"||len(call.Result)>commandrequest.MaxSubmissionBytes{return false}
	var p commandrequest.Submission
	if json.Unmarshal([]byte(call.Result),&p)!=nil||!commandrequest.ValidSubmission(req,p){return false}
	raw,_,err:=commandrequest.SubmissionBytes(p)
	return err==nil&&string(raw)==call.Result
}

// CommandRequestAwaitingOwner marks unresolved CER evidence independently of
// the generic session status label. Do not hide or discard this request.
func CommandRequestAwaitingOwner(x Session)bool{
	for _,c:=range x.ToolCalls{
		if c.Name==commandrequest.ToolName&&(c.Status=="pending"||c.Status=="done"&&!c.FeedbackSent&&c.FeedbackStatus==""){return true}
	}
	return false
}
