package server

import (
 "encoding/json"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Synthetic review call, never a provider function call. The exact preceding
// assistant envelope stays in history; canonical validation binds both.
func(s *Server) appendCommandRequestText(x *agentchat.Session,result agentchat.ResponsesResult,project patchtool.ProjectIdentity)bool{
 if x==nil||!result.CommandRequestTextAdvertised||len(result.Calls)!=0||!s.commandRequestEnabled(*x)||x.Status!="completed"||agentchat.StandaloneStatusCheckTurn(*x){return false}
 identity,req,err:=commandrequest.ParseText(result.Text)
 if err!=nil||identity.Key!=project.Key||identity.ID!=project.ID||project.ID!=x.ProjectID{return false}
 if len(x.History)==0||x.History[len(x.History)-1].Type!="assistant"||x.History[len(x.History)-1].Content!=result.Text{return false}
 raw,err:=json.Marshal(req);if err!=nil{return false}
 callID:="taskdeck_cer_text_"+agentchat.BodyDigest([]byte(x.ID+"\x00"+result.ResponseID+"\x00"+string(raw)))[:32]
 for _,h:=range x.History{if h.CallID==callID{return false}}
 x.History=append(x.History,result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{Type:"function_call",Name:commandrequest.ToolName,CallID:callID,Arguments:string(raw)}))
 x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:callID,Name:commandrequest.ToolName,Status:"pending",ModelTurnID:result.ResponseID,ArgumentsSHA256:agentchat.BodyDigest(raw),TextFallback:true})
 x.Status="waiting_tool"
 x.AppendEvent("command_review_pending",x.Status,callID,"text_proposal")
 return true
}
