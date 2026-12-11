package server

import (
	"encoding/json"
	"os"
	"runtime"
	"sort"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// Explicit experimental opt-in until the complete integration and shared
// execution broker have been verified. The review endpoint still resolves
// persisted calls when the opt-in is removed, but no new execution is allowed.
func(s *Server) commandRequestEnabled(x agentchat.Session)bool{
	return os.Getenv("TASKDECK_COMMAND_REQUEST")=="1"&&(runtime.GOOS=="linux"||runtime.GOOS=="darwin")&&
		x.Owner=="local"&&!s.Config.SharedServerEnabled&&!x.Archived&&
		x.Workspace==s.Workspace&&x.Workspace==s.agentOwnerWorkspace()&&
		!s.agentConversationRequiresRunContinuation(x.Owner,x.ID)
}

func(s *Server) commandRequestConfigure(x agentchat.Session,c *agentchat.RequestConfig,tools bool){
	c.EnableCommandRequestTool=tools&&s.commandRequestEnabled(x)
	c.CommandRequestTargets=nil
	if !c.EnableCommandRequestTool{return}
	store,err:=s.sshProfileStore()
	if err!=nil{return}
	profiles,err:=store.Load()
	if err!=nil{return}
	sort.Slice(profiles,func(i,j int)bool{return profiles[i].ID<profiles[j].ID})
	for _,p:=range profiles{
		if len(c.CommandRequestTargets)>=32{break}
		c.CommandRequestTargets=append(c.CommandRequestTargets,commandrequest.TargetDescription{ProfileID:p.ID,Name:p.Name})
	}
}

// Actual wire proof, not the mutable current provider/model selection. Both
// Responses and Chat Completions encodings are recognized. A malformed or
// duplicate declaration fails closed.
func commandRequestAdvertised(payload []byte)bool{
	var wire struct{Tools []struct{
		Type string `json:"type"`
		Name string `json:"name"`
		Function *struct{Name string `json:"name"`} `json:"function"`
	} `json:"tools"`}
	if json.Unmarshal(payload,&wire)!=nil{return false}
	count:=0
	for _,t:=range wire.Tools{
		if t.Type!="function"{continue}
		if t.Name==commandrequest.ToolName&&t.Function==nil{count++}
		if t.Name==""&&t.Function!=nil&&t.Function.Name==commandrequest.ToolName{count++}
	}
	return count==1
}
