package server

import (
	"encoding/json"
	"os"
	"runtime"
	"sort"
	"strings"
	"bletonfc/vscode_tasks_menu/internal/patchtool"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// Explicit experimental opt-in until the complete integration and shared
// execution broker have been verified. The review endpoint still resolves
// persisted calls when the opt-in is removed, but no new execution is allowed.
func(s *Server) commandRequestEnabled(x agentchat.Session)bool{
	if s.Config.SharedServerEnabled{return x.Workspace==s.Workspace&&x.Workspace==s.agentOwnerWorkspace()&&!s.agentConversationRequiresRunContinuation(x.Owner,x.ID)&&s.sharedCEREnabled(x,x.Workspace)}
	return os.Getenv("TASKDECK_COMMAND_REQUEST")=="1"&&(runtime.GOOS=="linux"||runtime.GOOS=="darwin")&&
		x.Owner=="local"&&!s.Config.SharedServerEnabled&&!x.Archived&&
		x.Workspace==s.Workspace&&x.Workspace==s.agentOwnerWorkspace()&&
		!s.agentConversationRequiresRunContinuation(x.Owner,x.ID)
}

func(s *Server) commandRequestConfigure(x agentchat.Session,c *agentchat.RequestConfig,tools bool){
	// A provider switch can reuse old instructions. Remove prior generated
	// text guidance before selecting the current lane.
	lines:=strings.Split(c.Instructions,"\n")
	kept:=lines[:0]
	for _,line:=range lines{if !strings.HasPrefix(line,commandrequest.TextGuidancePrefix){kept=append(kept,line)}}
	c.Instructions=strings.Join(kept,"\n")
	c.EnableCommandRequestTool=false
	c.CommandRequestTargets=nil
	if !s.commandRequestEnabled(x)||agentchat.StandaloneStatusCheckTurn(x){return}
	for _,it:=range c.Next{if it.Type=="user"&&agentchat.IsStandaloneStatusCheckMessage(it.Content){return}}
	c.EnableCommandRequestTool=tools
	if s.Config.SharedServerEnabled{c.CommandRequestTargets=s.sharedCERCatalog(x,x.Workspace)}else{c.CommandRequestTargets=s.commandRequestCatalog()}
	if !tools{
		if project,err:=patchtool.ReadProjectIdentity(x.Workspace);err==nil&&project.ID==x.ProjectID{
			c.Instructions+="\n"+commandrequest.TextGuidance(commandrequest.TextProject{Key:project.Key,ID:project.ID},c.CommandRequestTargets)+"\n"
		}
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


// Only a trusted instruction line on the actual outgoing no-tools wire
// authorizes a standalone text proposal. User/model history is not examined.
func commandRequestTextAdvertised(payload []byte)bool{
 var wire struct{
  Instructions string `json:"instructions"`
  Tools []json.RawMessage `json:"tools"`
 }
 if json.Unmarshal(payload,&wire)!=nil||len(wire.Tools)!=0{return false}
 count:=0
 for _,line:=range strings.Split(wire.Instructions,"\n"){if strings.HasPrefix(line,commandrequest.TextGuidancePrefix){count++}}
 return count==1
}

func(s *Server) commandRequestCatalog()[]commandrequest.TargetDescription{
 if s.Config.SharedServerEnabled{return nil}
 var targets []commandrequest.TargetDescription
	if store,err:=s.sshProfileStore();err==nil{
		if profiles,err:=store.Load();err==nil{
			sort.Slice(profiles,func(i,j int)bool{return profiles[i].ID<profiles[j].ID})
			for _,p:=range profiles{
				if len(targets)>=32{break}
				targets=append(targets,commandrequest.TargetDescription{ProfileID:p.ID,Name:p.Name})
			}
		}
	}
 return targets
}
