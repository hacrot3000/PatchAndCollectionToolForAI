package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	sessionpkg "bletonfc/vscode_tasks_menu/internal/session"
)

func TestAgentRunNativePatchRoundTripExecutesOnceAcrossRestart(t *testing.T) {
 historicalAgentModeFixture(t,"legacy")
	s, conversation, provider := prepareRunAPIServer(t, true)
	if err := os.WriteFile(filepath.Join(s.Workspace, ".gitignore"), []byte("patchs/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", ".gitignore"}, {"commit", "-qm", "ignore native Patch queue"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate repository Patch runtime")
	}
	patchEntry := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", "..", "python_patch_entry.py"))
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("actual Patch execution requires python3: %v", err)
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", patchEntry)
	t.Setenv("TASKDECK_PATCH_PYTHON", python)

	project, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	patchSource := fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nimport time\nfrom pathlib import Path\ntime.sleep(2)\nPath('source.txt').write_text('native Patch executed once\\n')\n", project.Key, project.ID)
	executor := &patchRunExecutor{patchPython: patchSource}
	s.AgentRunExecutor = executor
	nativeSessions := sessionpkg.NewManager(1 << 20)
	s.Sessions = nativeSessions
	t.Cleanup(func() { nativeSessions.Shutdown(2 * time.Second) })

	const runID = "native-patch-restart"
	configVersion := agentchat.RunProviderConfigVersion(provider, provider.Models[0])
	worktreeResponse := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
		s.agentRunWorktreeAPI(w, r, "local")
	}, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": conversation.ID, "run_id": runID, "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": configVersion,
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if worktreeResponse.Code != http.StatusCreated {
		t.Fatalf("create execution worktree: HTTP %d: %s", worktreeResponse.Code, worktreeResponse.Body)
	}
	var worktree struct {
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(worktreeResponse.Body.Bytes(), &worktree); err != nil {
		t.Fatal(err)
	}
	registry, err := s.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Resolve(context.Background(), worktree.WorkspaceID, conversation.ID, runID, conversation.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	s.AgentChatPack = func(workspace, _ string) (patchtool.AIPackResult, error) {
		identity, err := patchtool.ReadProjectIdentity(workspace)
		return patchtool.AIPackResult{TextContent: "real native Patch execution context", ProjectIdentity: identity}, err
	}
	snapshotResponse := invokeAI(t, s.agentContextSnapshotAPI, http.MethodPost, "/api/agent/context-snapshots", map[string]any{
		"conversation_id": conversation.ID, "prompt": "apply the reviewed native patch",
		"provider_id": provider.ID, "model_id": provider.Models[0].ID,
		"run_id": runID, "execution_workspace_id": worktree.WorkspaceID,
	})
	if snapshotResponse.Code != http.StatusCreated {
		t.Fatalf("create run snapshot: HTTP %d: %s", snapshotResponse.Code, snapshotResponse.Body)
	}
	var snapshot struct {
		ID                    string   `json:"context_snapshot_id"`
		OwnerWorkspaceID      string   `json:"owner_workspace_id"`
		ExecutionWorkspaceID  string   `json:"execution_workspace_id"`
		ParentTurnID          string   `json:"parent_turn_id"`
		ProviderConfigVersion string   `json:"provider_config_version"`
		CredentialFingerprint string   `json:"credential_fingerprint"`
		ExcludedPendingRunIDs []string `json:"excluded_pending_run_ids"`
		RetryMode             string   `json:"retry_mode"`
	}
	if err := json.Unmarshal(snapshotResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.ExecutionWorkspaceID != worktree.WorkspaceID {
		t.Fatalf("snapshot did not bind the child workspace: %+v", snapshot)
	}
	spec := runSpecFor(s, conversation, provider)
	spec.RunID = runID
	spec.OwnerWorkspaceID = snapshot.OwnerWorkspaceID
	spec.ExecutionWorkspaceID = snapshot.ExecutionWorkspaceID
	spec.ParentTurnID = snapshot.ParentTurnID
	spec.ProviderConfigVersion = snapshot.ProviderConfigVersion
	spec.CredentialFingerprint = snapshot.CredentialFingerprint
	spec.ContextSnapshotID = snapshot.ID
	spec.ExcludedPendingRunIDs = strings.Join(snapshot.ExcludedPendingRunIDs, ",")
	spec.RetryMode = agentchat.RetryMode(snapshot.RetryMode)
	submit := invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": spec, "confirm_external": true})
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit Agent Run: HTTP %d: %s", submit.Code, submit.Body)
	}
	manager := s.agentRunManagers["local"]
	if manager == nil {
		t.Fatal("Agent Run Manager was not initialized")
	}
	waitForAgentRunStatus(t, manager, runID, agentrun.WaitingTool)

	decision := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
		s.agentRunToolDecisionAPI(w, r, "local", runID, "run-patch-call")
	}, http.MethodPost, "/api/agent/runs/"+runID+"/tools/run-patch-call/decision", map[string]any{"action": "approve", "confirm_execution": true})
	if decision.Code != http.StatusOK || !strings.Contains(decision.Body.String(), `"status":"running"`) {
		t.Fatalf("actual native Patch approval was not dispatched: HTTP %d: %s", decision.Code, decision.Body)
	}
	cancelRequest := invokeAI(t, s.agentRunItemAPI, http.MethodPost, "/api/agent/runs/"+runID+"/stop", map[string]any{})
	if cancelRequest.Code != http.StatusOK {
		t.Fatalf("stop Agent Run while native Patch is active: HTTP %d: %s", cancelRequest.Code, cancelRequest.Body)
	}
	waitForAgentRunStatus(t, manager, runID, agentrun.Stopped)

	conversationStore, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	nativeCall, err := conversationStore.Get(conversation.ID, "local")
	if err != nil || len(nativeCall.ToolCalls) != 1 {
		t.Fatalf("native Patch ledger unavailable: %+v %v", nativeCall.ToolCalls, err)
	}
	call := nativeCall.ToolCalls[0]
	if call.Status != "running" || call.PatchSessionID == "" {
		t.Fatalf("approved Patch is not linked to a native session: %+v", call)
	}
	deadline := time.Now().Add(90 * time.Second)
	var final sessionpkg.ProtocolItemState
	for time.Now().Before(deadline) {
		state, stateErr := nativeSessions.ProtocolState(call.PatchSessionID)
		if stateErr == nil {
			for _, item := range state.Items {
				if item.Index == call.SelectedIndex && item.Name == filepath.Base(call.QueuePath) && (item.Status == "PASS" || item.Status == "FAIL" || item.Status == "PREFLIGHT_FAIL" || item.Status == "INCOMPLETE") {
					final = item
					break
				}
			}
		}
		if final.RunID != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if final.RunID == "" {
		state, _ := nativeSessions.ProtocolState(call.PatchSessionID)
		t.Fatalf("actual native Patch produced no final per-item result: %+v", state)
	}
	if final.Status != "PASS" || final.RC == nil || *final.RC != 0 {
		t.Fatalf("actual native Patch failed: %+v", final)
	}
	childSource, err := os.ReadFile(filepath.Join(binding.WorktreePath, "source.txt"))
	if err != nil || string(childSource) != "native Patch executed once\n" {
		t.Fatalf("native Patch did not change the execution worktree: %q %v", childSource, err)
	}
	ownerSource, err := os.ReadFile(filepath.Join(s.Workspace, "source.txt"))
	if err != nil || string(ownerSource) != "source\n" {
		t.Fatalf("native Patch changed the owner workspace: %q %v", ownerSource, err)
	}
	if _, ok := nativeSessions.Metadata(call.PatchSessionID); !ok || executor.calls.Load() != 1 {
		t.Fatalf("approved Patch session or single provider proposal was not preserved: native_session=%v provider_calls=%d", ok, executor.calls.Load())
	}
	queuedPackages, err := os.ReadDir(filepath.Join(binding.WorktreePath, "patchs"))
	if err != nil || len(queuedPackages) != 1 {
		t.Fatalf("expected exactly one native Patch queue package, entries=%d err=%v", len(queuedPackages), err)
	}
	replayedApproval := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
		s.agentRunToolDecisionAPI(w, r, "local", runID, "run-patch-call")
	}, http.MethodPost, "/api/agent/runs/"+runID+"/tools/run-patch-call/decision", map[string]any{"action": "approve", "confirm_execution": true})
	if replayedApproval.Code < 400 || executor.calls.Load() != 1 {
		t.Fatalf("replayed approval started duplicate work: HTTP %d: %s; provider_calls=%d", replayedApproval.Code, replayedApproval.Body, executor.calls.Load())
	}

	manager.Close()
	restarted := &Server{Workspace: s.Workspace, OwnerWorkspace: s.OwnerWorkspace, Config: s.Config,
		Sessions: nativeSessions, ConnectionSecrets: s.ConnectionSecrets, AgentRunExecutor: executor, AgentChatPack: s.AgentChatPack}
	restartManager, err := restarted.agentRunManager("local")
	if err != nil {
		t.Fatal(err)
	}
	if record, ok := restartManager.Get(runID); !ok || record.Status != agentrun.Stopped {
		t.Fatalf("stopped run state was not recovered after restart: %+v, found=%v", record, ok)
	}
	continued := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
		restarted.agentRunToolContinueAPI(w, r, "local", runID)
	}, http.MethodPost, "/api/agent/runs/"+runID+"/tools/run-patch-call/continue", map[string]any{})
	if continued.Code != http.StatusAccepted {
		t.Fatalf("native Patch result did not resume after restart: HTTP %d: %s", continued.Code, continued.Body)
	}
	waitForAgentRunStatus(t, restartManager, runID, agentrun.Completed)
	record, _ := restartManager.Get(runID)
	if executor.calls.Load() != 2 || len(record.History) < 3 || record.History[len(record.History)-1].Type != "function_call_output" || record.History[len(record.History)-1].CallID != "run-patch-call" {
		t.Fatalf("native Patch result was not continued exactly once: calls=%d history=%+v", executor.calls.Load(), record.History)
	}
}

func TestAgentRunNativeFailureCorrectionRetest(t *testing.T) {
	historicalAgentModeFixture(t,"legacy")
	s, conversation, provider := prepareRunAPIServer(t, true)
	s.AgentRunExecutor=nil
	provider.Models[0].ToolCalling=true
	providers,err:=s.agentChatProviders();if err!=nil{t.Fatal(err)}
	if err=providers.Put("local",provider);err!=nil{t.Fatal(err)}
	caps,err:=s.agentChatCapabilities();if err!=nil{t.Fatal(err)}
	if err=caps.Put("local",agentchat.CapabilityRecord{ProviderID:provider.ID,ModelID:provider.Models[0].ID,Fingerprint:agentchat.CapabilityFingerprint(provider,provider.Models[0]),Version:agentchat.CapabilityProbeVersion,Capabilities:map[string]string{agentchat.ProbeToolCalling:agentchat.CapabilityVerified},ProbedAt:time.Now().UTC()});err!=nil{t.Fatal(err)}

	if err:=os.MkdirAll(filepath.Join(s.Workspace,"scripts"),0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(s.Workspace,"scripts","regression.sh"),[]byte("#!/bin/bash\nset -eu\ngrep -qx corrected source.txt\n"),0700);err!=nil{t.Fatal(err)}
	if err := os.WriteFile(filepath.Join(s.Workspace, ".gitignore"), []byte("patchs/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", ".gitignore", "scripts/regression.sh"}, {"commit", "-qm", "ignore native Patch queue"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate repository Patch runtime")
	}
	patchEntry := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", "..", "python_patch_entry.py"))
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("actual Patch execution requires python3: %v", err)
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", patchEntry)
	t.Setenv("TASKDECK_PATCH_PYTHON", python)

	project, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}

	// Real Python runtime, real owner-bound executor. Only AI response is
	// scripted: no live provider credentials or model quality assertion.
	var requests atomic.Int32
	manifest:=testAgentCommandManifest(project,[]string{"bash","scripts/regression.sh"})
	correction:=fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nfrom pathlib import Path\np=Path('source.txt')\nassert p.read_text() == 'source\\n'\np.write_text('corrected\\n')\n",project.Key,project.ID)
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
		n:=requests.Add(1)
		var wire struct{Input []struct{Type,Output,Content string;CallID string `json:"call_id"`} `json:"input"`}
		if err:=json.Unmarshal(payload,&wire);err!=nil{return agentchat.ResponsesResult{},err}
		verify:=func(id,status string){
			count:=0
			for _,it:=range wire.Input{if it.Type=="function_call_output"&&it.CallID==id{
				count++
				var receipt struct{Status string `json:"status"`;RunID string `json:"run_id"`}
				if json.Unmarshal([]byte(it.Output),&receipt)!=nil||receipt.Status!=status||receipt.RunID==""{t.Errorf("invalid %s receipt: %s",id,it.Output)}
			}}
			if count!=1{t.Errorf("%s receipt count=%d",id,count)}
		}
		propose:=func(id,name,code,manifest string)(agentchat.ResponsesResult,error){
			args,err:=json.Marshal(map[string]string{"name":name,"patch_python":code,"patch_manifest":manifest})
			return agentchat.ResponsesResult{ResponseID:"response-"+id,Calls:[]agentchat.FunctionCall{{CallID:id,Name:"taskdeck_submit_patch",Arguments:string(args)}}},err
		}
		switch n{
		case 1:return propose("regression-fail","initial regression","",manifest)
		case 2:
			verify("regression-fail","FAIL")
			if !strings.Contains(string(payload),`retired`){t.Error("provider missing failed predecessor retirement advisory")}
			return propose("correct-source","correct source",correction,"")
		case 3:
			verify("regression-fail","FAIL");verify("correct-source","PASS")
			return propose("regression-retest","retest corrected source","",strings.Replace(manifest,"regression-existing-script","regression-after-correction",1))
		case 4:
			verify("regression-fail","FAIL");verify("correct-source","PASS");verify("regression-retest","PASS")
			return agentchat.ResponsesResult{ResponseID:"done",Text:"Regression passed after correction."},nil
		default:return agentchat.ResponsesResult{},fmt.Errorf("unexpected provider request %d",n)
		}
	}
	nativeSessions := sessionpkg.NewManager(1 << 20)
	s.Sessions = nativeSessions
	t.Cleanup(func() { nativeSessions.Shutdown(2 * time.Second) })

	const runID = "native-failure-correction-retest"
	configVersion := agentchat.RunProviderConfigVersion(provider, provider.Models[0])
	worktreeResponse := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
		s.agentRunWorktreeAPI(w, r, "local")
	}, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": conversation.ID, "run_id": runID, "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": configVersion,
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if worktreeResponse.Code != http.StatusCreated {
		t.Fatalf("create execution worktree: HTTP %d: %s", worktreeResponse.Code, worktreeResponse.Body)
	}
	var worktree struct {
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(worktreeResponse.Body.Bytes(), &worktree); err != nil {
		t.Fatal(err)
	}
	registry, err := s.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Resolve(context.Background(), worktree.WorkspaceID, conversation.ID, runID, conversation.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	s.AgentChatPack = func(workspace, _ string) (patchtool.AIPackResult, error) {
		identity, err := patchtool.ReadProjectIdentity(workspace)
		return patchtool.AIPackResult{TextContent: "real native Patch execution context", ProjectIdentity: identity}, err
	}
	snapshotResponse := invokeAI(t, s.agentContextSnapshotAPI, http.MethodPost, "/api/agent/context-snapshots", map[string]any{
		"conversation_id": conversation.ID, "prompt": "apply the reviewed native patch",
		"provider_id": provider.ID, "model_id": provider.Models[0].ID,
		"run_id": runID, "execution_workspace_id": worktree.WorkspaceID,
	})
	if snapshotResponse.Code != http.StatusCreated {
		t.Fatalf("create run snapshot: HTTP %d: %s", snapshotResponse.Code, snapshotResponse.Body)
	}
	var snapshot struct {
		ID                    string   `json:"context_snapshot_id"`
		OwnerWorkspaceID      string   `json:"owner_workspace_id"`
		ExecutionWorkspaceID  string   `json:"execution_workspace_id"`
		ParentTurnID          string   `json:"parent_turn_id"`
		ProviderConfigVersion string   `json:"provider_config_version"`
		CredentialFingerprint string   `json:"credential_fingerprint"`
		ExcludedPendingRunIDs []string `json:"excluded_pending_run_ids"`
		RetryMode             string   `json:"retry_mode"`
	}
	if err := json.Unmarshal(snapshotResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.ExecutionWorkspaceID != worktree.WorkspaceID {
		t.Fatalf("snapshot did not bind the child workspace: %+v", snapshot)
	}
	spec := runSpecFor(s, conversation, provider)
	spec.RunID = runID
	spec.OwnerWorkspaceID = snapshot.OwnerWorkspaceID
	spec.ExecutionWorkspaceID = snapshot.ExecutionWorkspaceID
	spec.ParentTurnID = snapshot.ParentTurnID
	spec.ProviderConfigVersion = snapshot.ProviderConfigVersion
	spec.CredentialFingerprint = snapshot.CredentialFingerprint
	spec.ContextSnapshotID = snapshot.ID
	spec.ExcludedPendingRunIDs = strings.Join(snapshot.ExcludedPendingRunIDs, ",")
	spec.RetryMode = agentchat.RetryMode(snapshot.RetryMode)
	submit := invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": spec, "confirm_external": true})
	if submit.Code != http.StatusAccepted {
		t.Fatalf("submit Agent Run: HTTP %d: %s", submit.Code, submit.Body)
	}
	manager := s.agentRunManagers["local"]
	if manager == nil {
		t.Fatal("Agent Run Manager was not initialized")
	}
	waitForAgentRunStatus(t, manager, runID, agentrun.WaitingTool)


	defer manager.Close()
	store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
	findCall:=func(id string)agentchat.ToolCallRecord{
		t.Helper()
		x,err:=store.Get(conversation.ID,"local");if err!=nil{t.Fatal(err)}
		for _,c:=range x.ToolCalls{if c.CallID==id{return c}}
		t.Fatalf("missing ledger call %s",id);return agentchat.ToolCallRecord{}
	}
	for i,stage:=range []struct{id,status string}{{"regression-fail","FAIL"},{"correct-source","PASS"},{"regression-retest","PASS"}}{
		// Wait for the actual new proposal, not an earlier WaitingTool state.
		deadline:=time.Now().Add(20*time.Second)
		for time.Now().Before(deadline){
			rec,_:=manager.Get(runID)
			if rec.Status==agentrun.WaitingTool&&len(rec.History)>0&&rec.History[len(rec.History)-1].CallID==stage.id{break}
			time.Sleep(20*time.Millisecond)
		}
		rec,_:=manager.Get(runID)
		if rec.Status!=agentrun.WaitingTool||len(rec.History)==0||rec.History[len(rec.History)-1].CallID!=stage.id{t.Fatalf("missing proposal %s: %s %s",stage.id,rec.Status,rec.LastError)}
		decision:=func(confirm bool)*httptest.ResponseRecorder{
			return invokeAI(t,func(w http.ResponseWriter,r *http.Request){s.agentRunToolDecisionAPI(w,r,"local",runID,stage.id)},http.MethodPost,"/api/agent/runs/"+runID+"/tools/"+stage.id+"/decision",map[string]any{"action":"approve","confirm_execution":confirm})
		}
		if w:=decision(false);w.Code!=403{t.Fatalf("approval bypass: %d",w.Code)}
		if w:=decision(true);w.Code!=200{t.Fatalf("approval %s: %d %s",stage.id,w.Code,w.Body)}
		call:=findCall(stage.id)
		deadline=time.Now().Add(90*time.Second)
		var final sessionpkg.ProtocolItemState
		for time.Now().Before(deadline){
			state,e:=nativeSessions.ProtocolState(call.PatchSessionID)
			if e==nil{for _,item:=range state.Items{
				if item.Index==call.SelectedIndex&&item.Name==filepath.Base(call.QueuePath)&&(item.Status=="PASS"||item.Status=="FAIL"||item.Status=="PREFLIGHT_FAIL"||item.Status=="INCOMPLETE"){final=item;break}
			}}
			if final.RunID!=""{break}
			time.Sleep(100*time.Millisecond)
		}
		if final.RunID==""||final.Status!=stage.status||final.RC==nil||(stage.status=="PASS"&&*final.RC!=0)||(stage.status=="FAIL"&&*final.RC==0){t.Fatalf("native %s: %+v",stage.id,final)}
		// Wait for native process to release its active-operation fence.
		child:=s.agentExecutionServer(binding.WorktreePath)
		deadline=time.Now().Add(10*time.Second)
		for child.agentNativePatchActive(call)&&time.Now().Before(deadline){time.Sleep(50*time.Millisecond)}
		expected:="source\n";if i>0{expected="corrected\n"}
		data,e:=os.ReadFile(filepath.Join(binding.WorktreePath,"source.txt"));if e!=nil||string(data)!=expected{t.Fatalf("source after %s: %q %v",stage.id,data,e)}
		// Exercise the same reconciliation API as the UI monitor; no
		// manual queue retirement, predecessor decision or source edits.
		w:=invokeAI(t,func(w http.ResponseWriter,r *http.Request){s.agentRunToolContinueAPI(w,r,"local",runID)},http.MethodPost,"/api/agent/runs/"+runID+"/tools/"+stage.id+"/continue",map[string]any{})
		if w.Code!=202{t.Fatalf("reconcile %s: %d %s",stage.id,w.Code,w.Body)}
		if i==0{
			failed:=findCall(stage.id)
			if failed.FailedQueueRetirement==nil||failed.FailedQueueRetirement.Status!="retired"{t.Fatalf("predecessor not retired: %+v",failed)}
			if _,err:=os.Stat(filepath.Join(binding.WorktreePath,failed.QueuePath));!os.IsNotExist(err){t.Fatalf("failed package still runnable: %v",err)}
		}
	}
	waitForAgentRunStatus(t,manager,runID,agentrun.Completed)
	if requests.Load()!=4{t.Fatalf("provider requests=%d",requests.Load())}
	ids:=map[string]bool{}
	for _,id:=range []string{"regression-fail","correct-source","regression-retest"}{
		c:=findCall(id)
		if c.FeedbackStatus!="acknowledged"||c.RunID==""||ids[c.RunID]{t.Fatalf("missing exact ACK or duplicate execution: %+v",c)}
		ids[c.RunID]=true
	}
	owner,e:=os.ReadFile(filepath.Join(s.Workspace,"source.txt"));if e!=nil||string(owner)!="source\n"{t.Fatal("owner source changed")}
	manager.Close()
}
