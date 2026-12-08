package server

import (
	"context"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentRuntimeNamespaceSameWorkspaceDifferentProjects(t *testing.T) {
	s:=sharedLoginTestServer(t)
	if _,err:=patchtool.EnsureProjectIdentity(s.Workspace);err!=nil{t.Fatal(err)}
	now:=time.Now()
	p,err:=s.Identity.EnsureProject(context.Background(),identity.Project{ID:"runtime-other",Key:"runtime-other",DisplayName:"Other",Enabled:true,CreatedAt:now,UpdatedAt:now})
	if err!=nil{t.Fatal(err)}
	other:=authTestServer()
	other.Workspace=s.Workspace;other.Config=s.Config;other.Config.SharedProjectID=p.Key;other.Identity=s.Identity
	a,b:=s.agentRuntimeNamespace(s.Workspace),other.agentRuntimeNamespace(other.Workspace)
	if a==b||a==s.Workspace||b==s.Workspace{t.Fatal("runtime namespaces not isolated")}
	const owner="user:synthetic"
	const id="same-session"
	x:=agentchat.Session{ID:id,Owner:owner,Workspace:s.Workspace,Status:"requesting_ai"}
	observe,finish:=beginAgentLivePreview(a,owner,id,"request-a",true,now)
	defer finish()
	if err:=observe(agentchat.StreamEvent{Type:"assistant.delta",TextDelta:"private-a"});err!=nil{t.Fatal(err)}
	if v:=agentLivePreviewForSessionInScope(s.Workspace,a,x);v==nil||v.Text!="private-a"{t.Fatal("own preview missing")}
	if v:=agentLivePreviewForSessionInScope(s.Workspace,b,x);v!=nil{t.Fatal("foreign preview visible")}
	agentRetryPublish(a,owner,id,agentRetryProgress{Phase:"sending",Attempt:1})
	defer agentRetryPublish(a,owner,id,agentRetryProgress{Phase:"idle"})
	if agentRetrySnapshot(a,owner,id)==nil||agentRetrySnapshot(b,owner,id)!=nil{t.Fatal("retry state mixed")}
	ca,cancelA:=context.WithCancel(context.Background());defer cancelA()
	cb,cancelB:=context.WithCancel(context.Background());defer cancelB()
	releaseA:=registerAgentRequest(agentRequestKey(a,owner,id),cancelA);defer releaseA()
	releaseB:=registerAgentRequest(agentRequestKey(b,owner,id),cancelB);defer releaseB()
	if !cancelAgentRequest(a,owner,id)||ca.Err()==nil||cb.Err()!=nil{t.Fatal("cross-project cancellation")}
	// An old unregister must not delete a replacement attempt.
	replacement:=registerAgentRequest(agentRequestKey(a,owner,id),func(){})
	defer replacement()
	releaseA()
	if !agentRequestActive(a,owner,id)||!agentRequestActive(b,owner,id){t.Fatal("late cleanup erased active request")}
	wait:=agentNativeWaitContext(context.Background(),a,owner,id)
	setAgentNativeWait(wait,"waiting_for_workspace");defer setAgentNativeWait(wait,"")
	if agentNativeWaitSnapshot(a,owner,id)==""||agentNativeWaitSnapshot(b,owner,id)!=""{t.Fatal("native wait state mixed")}
}
