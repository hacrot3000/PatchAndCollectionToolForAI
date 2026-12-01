package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// These tests exercise the REAL Legacy native Collection pipeline through the
// provider boundary and the AgentCollectionCall seam. Unlike the lower-level
// agentchat Store journal tests, they assert counter deltas, canonical receipt
// identity, provider transport counts and native execution counts.
// No process kill, shell or external provider is used; interruption is modeled
// by a provider transport error that leaves the observation durable at UNKNOWN.

func clp20NativeReceipt(identity patchtool.ProjectIdentity, run, digest string) string {
	raw, _ := json.Marshal(map[string]any{
		"source": "native_patch_tool_collect", "project": identity,
		"native_session_id": "native-" + run, "run_id": run,
		"status": "PASS", "native_status": "PASS", "rc": 0,
		"evidence_verified": true, "text_excerpt_truncated": false,
		"text_excerpt": "canonical observation",
		"native_full_file_reads": []map[string]any{{
			"path": "src/a.go", "action_index": 1, "total_lines": 10,
			"report_sha256": digest,
		}},
	})
	return string(raw)
}

func clp20Guard(t *testing.T, s *Server, id string) (g struct{ NativeReads, NewEvidence, DuplicateEvidence uint64 }, ok bool) {
	t.Helper()
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	guard, present := x.ReadCollectionGuard()
	if !present {
		return g, false
	}
	g.NativeReads = guard.Counters.NativeReads
	g.NewEvidence = guard.Counters.NewEvidence
	g.DuplicateEvidence = guard.Counters.DuplicateEvidence
	return g, true
}

// W1: transport failure BEFORE a native Collection call must execute zero
// native reads and commit zero observations. A later recovery may not invent
// an observation or rerun an action that never ran.
func TestCLP20PipelineW1PreNativeInterruptionNoExecution(t *testing.T) {
	s, id := newAgentConversationFixture(t, "stateless")
	reads, calls := 0, 0
	s.AgentCollectionCall = func(_ string, _ patchtool.ProjectIdentity, _ []byte) string {
		reads++
		t.Fatal("native execution attempted before the pre-native boundary")
		return ""
	}
	s.AgentChatCall = func(context.Context, agentchat.ProviderConfig, string, []byte) (agentchat.ResponsesResult, error) {
		calls++
		return agentchat.ResponsesResult{}, &agentchat.ProviderError{Code: "RESPONSE_HEADER_TIMEOUT", Retryable: true, Ambiguous: true}
	}
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Inspect src/a.go", "confirm_external": true, "expected_revision": 1})
	if w.Code < 400 || reads != 0 || calls != 1 {
		t.Fatalf("pre-native interruption: HTTP=%d reads=%d calls=%d %s", w.Code, reads, calls, w.Body)
	}
	g, ok := clp20Guard(t, s, id)
	if !ok || g.NativeReads != 0 || g.NewEvidence != 0 || g.DuplicateEvidence != 0 {
		t.Fatalf("observation committed without native execution: ok=%t %+v", ok, g)
	}
	s.agentReconcilePendingOnStartup(context.Background())
	if reads != 0 || calls != 1 {
		t.Fatalf("startup replayed a never-executed native action: reads=%d calls=%d", reads, calls)
	}
}

// W2: native execution succeeds but the provider result is interrupted before
// the model can use it. The exact receipt must be durable at an UNKNOWN
// checkpoint; startup must not replay the native read or the provider request.
func TestCLP20PipelineW2NativeReceiptThenInterruptionUnknown(t *testing.T) {
	s, id := newAgentConversationFixture(t, "stateless")
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	reads, calls := 0, 0
	receipt := ""
	s.AgentCollectionCall = func(_ string, ident patchtool.ProjectIdentity, _ []byte) string {
		reads++
		receipt = clp20NativeReceipt(ident, "w2-native-1", strings.Repeat("a", 64))
		return receipt
	}
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		calls++
		if calls == 1 {
			return agentchat.ResponsesResult{Calls: []agentchat.FunctionCall{{
				CallID: "w2-read", Name: "taskdeck_collect_workspace", Arguments: `{"actions":[{"type":"file","path":"src/a.go"}]}`,
			}}}, nil
		}
		var wire struct{ Input []map[string]any }
		if json.Unmarshal(payload, &wire) != nil {
			t.Fatal("invalid provider payload")
		}
		n := 0
		for _, it := range wire.Input {
			if it["type"] == "function_call_output" && it["call_id"] == "w2-read" {
				n++
				if it["output"] != expectedAgentProviderToolOutput("taskdeck_collect_workspace", receipt) {
					t.Fatal("provider output changed from the compact receipt projection")
				}
			}
		}
		if n != 1 {
			t.Fatalf("native receipt count %d", n)
		}
		// The provider call is still active and owns the turn lease. Startup
		// reconciliation must not classify it as a crashed UNKNOWN request.
		store, err := s.agentChatStore()
		if err != nil {
			t.Fatal(err)
		}
		before, err := store.Get(id, "local")
		if err != nil {
			t.Fatal(err)
		}
		s.agentReconcileOneStartupSession(context.Background(), store, id)
		after, err := store.Get(id, "local")
		if err != nil {
			t.Fatal(err)
		}
		if before.ProviderRun == nil || after.ProviderRun == nil || before.ProviderRun.Phase != "sending" || after.ProviderRun.Phase != "sending" || after.Revision != before.Revision || after.Status != before.Status {
			t.Fatal("startup reconciliation altered live collection delivery")
		}
		outputs := 0
		for _, item := range after.History {
			if item.Type == "function_call_output" && item.CallID == "w2-read" {
				outputs++
				if item.Content != receipt {
					t.Fatal("live reconciliation altered receipt")
				}
			}
		}
		if outputs != 1 || calls != 2 || reads != 1 {
			t.Fatalf("live reconciliation: receipts=%d provider calls=%d reads=%d", outputs, calls, reads)
		}
		return agentchat.ResponsesResult{}, &agentchat.ProviderError{Code: "RESPONSE_HEADER_TIMEOUT", Retryable: true, Ambiguous: true}
	}
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Inspect src/a.go", "confirm_external": true, "expected_revision": 1})
	if w.Code < 400 || reads != 1 || calls != 2 || receipt == "" {
		t.Fatalf("W2 interruption: HTTP=%d reads=%d calls=%d %s", w.Code, reads, calls, w.Body)
	}
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != "failed" || saved.ProviderRun == nil || saved.ProviderRun.Kind != "collection" ||
		saved.ProviderRun.Phase != "unknown" || len(saved.History) == 0 || saved.History[len(saved.History)-1].Content != receipt {
		t.Fatal("exact native receipt not durable at UNKNOWN checkpoint")
	}
	var nativeReplays, providerReplays atomic.Int32
	restarted := &Server{Workspace: s.Workspace, Config: s.Config, ConnectionSecrets: s.ConnectionSecrets, AgentCollectionCall: func(string, patchtool.ProjectIdentity, []byte) string {
		nativeReplays.Add(1)
		return ""
	}}
	restarted.AgentChatCall = func(context.Context, agentchat.ProviderConfig, string, []byte) (agentchat.ResponsesResult, error) {
		providerReplays.Add(1)
		return agentchat.ResponsesResult{}, errors.New("unexpected provider replay")
	}
	beforeGuard, beforePresent := clp20Guard(t, s, id)
	if !beforePresent || beforeGuard.NativeReads != 1 {
		t.Fatalf("W2 missing committed native observation: present=%t guard=%+v", beforePresent, beforeGuard)
	}
	// Concurrent startup passes must retain the ambiguous receipt without egress.
	start := make(chan struct{})
	var reconcile sync.WaitGroup
	for i := 0; i < 2; i++ {
		reconcile.Add(1)
		go func() {
			defer reconcile.Done()
			<-start
			restarted.agentReconcileOneStartupSession(context.Background(), store, id)
		}()
	}
	close(start)
	reconcile.Wait()
	restarted.agentReconcilePendingOnStartup(context.Background())
	if n, p := nativeReplays.Load(), providerReplays.Load(); n != 0 || p != 0 {
		t.Fatalf("startup replayed native=%d provider=%d", n, p)
	}
	reopened, err := restarted.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	after, err := reopened.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if after.ProviderRun == nil || after.ProviderRun.Phase != "unknown" || len(after.History) == 0 || after.History[len(after.History)-1].Content != receipt {
		t.Fatal("startup changed the canonical UNKNOWN observation")
	}
	if after.Status != saved.Status || after.ProviderRun.ID != saved.ProviderRun.ID || after.ProviderRun.Kind != saved.ProviderRun.Kind || len(after.History) != len(saved.History) {
		t.Fatal("startup changed UNKNOWN run identity or history length")
	}
	if after.ProviderRun.CallID != saved.ProviderRun.CallID || after.ProviderRun.PayloadSHA256 != saved.ProviderRun.PayloadSHA256 || after.ProviderRun.ProviderFingerprint != saved.ProviderRun.ProviderFingerprint {
		t.Fatal("startup changed UNKNOWN request binding")
	}
	outputs := 0
	for i, item := range after.History {
		if item != saved.History[i] {
			t.Fatal("startup changed canonical history")
		}
		if item.Type == "function_call_output" && item.CallID == "w2-read" {
			outputs++
			if item.Content != receipt {
				t.Fatal("startup changed native receipt")
			}
		}
	}
	if outputs != 1 || calls != 2 || reads != 1 {
		t.Fatalf("startup receipt count=%d calls=%d reads=%d", outputs, calls, reads)
	}
	afterGuard, afterPresent := clp20Guard(t, restarted, id)
	if !afterPresent || afterGuard != beforeGuard {
		t.Fatalf("startup changed observation counters: before=%+v after=%+v", beforeGuard, afterGuard)
	}
	_ = identity
}

// W3: exercise the real Collection reducer and durable observation commit.
// Assert exact counter deltas for a novel receipt followed by a duplicate.
func TestCLP20PipelineW3ReducerExactCounterDelta(t *testing.T) {
	s, id := newAgentConversationFixture(t, "stateless")
	reads, calls := 0, 0
	receipts := map[string]string{}
	s.AgentCollectionCall = func(_ string, ident patchtool.ProjectIdentity, _ []byte) string {
		reads++
		v := clp20NativeReceipt(ident, fmt.Sprintf("w3-native-%d", reads), strings.Repeat("a", 64))
		receipts[fmt.Sprintf("w3-read-%d", reads)] = v
		return v
	}
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		calls++
		if calls <= 2 {
			return agentchat.ResponsesResult{Calls: []agentchat.FunctionCall{{
				CallID: fmt.Sprintf("w3-read-%d", calls), Name: "taskdeck_collect_workspace", Arguments: `{"actions":[{"type":"file","path":"src/a.go"}]}`,
			}}}, nil
		}
		var wire struct{ Input []map[string]any }
		if json.Unmarshal(payload, &wire) != nil {
			t.Fatal("invalid payload")
		}
		for _, it := range wire.Input {
			if it["type"] == "function_call_output" {
				key, _ := it["call_id"].(string)
				if want, ok := receipts[key]; ok && it["output"] != expectedAgentProviderToolOutput("taskdeck_collect_workspace", want) {
					t.Fatal("provider receipt projection changed")
				}
			}
		}
		return agentchat.ResponsesResult{ResponseID: "done", Text: "Observation verified."}, nil
	}
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Read the file twice", "confirm_external": true, "expected_revision": 1})
	if w.Code != 200 || reads != 2 || calls != 3 {
		t.Fatalf("W3 flow: HTTP=%d reads=%d calls=%d %s", w.Code, reads, calls, w.Body)
	}
	// Inspect committed canonical history independently of provider payload
	// truncation: each logical call must retain exactly its own mock receipt.
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, item := range saved.History {
		if item.Type != "function_call_output" {
			continue
		}
		want, exists := receipts[item.CallID]
		if !exists {
			continue
		}
		seen[item.CallID]++
		if item.Content != want {
			t.Fatalf("committed receipt changed for %s", item.CallID)
		}
	}
	for _, callID := range []string{"w3-read-1", "w3-read-2"} {
		if receipts[callID] == "" || seen[callID] != 1 {
			t.Fatalf("committed receipt count for %s: %d", callID, seen[callID])
		}
	}
	g, ok := clp20Guard(t, s, id)
	if !ok || g.NativeReads != 2 || g.NewEvidence != 1 || g.DuplicateEvidence != 1 {
		t.Fatalf("reducer did not commit exact delta: ok=%t %+v", ok, g)
	}
}

// W7: competing journal saves after one mock Collection observation must
// preserve its canonical receipt and counter. This does not race native
// reconciliation itself; that production path needs separate coverage.
func TestCLP20PipelineW7ConcurrentReconcileOneWinner(t *testing.T) {
	s, id := newAgentConversationFixture(t, "stateless")
	var mu sync.Mutex
	reads, calls, accepted := 0, 0, 0
	receipt := ""
	s.AgentCollectionCall = func(_ string, ident patchtool.ProjectIdentity, _ []byte) string {
		mu.Lock()
		defer mu.Unlock()
		reads++
		receipt = clp20NativeReceipt(ident, "w7-native-1", strings.Repeat("a", 64))
		return receipt
	}
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		mu.Lock()
		calls++
		attempt := calls
		mu.Unlock()
		if attempt == 1 {
			return agentchat.ResponsesResult{Calls: []agentchat.FunctionCall{{
				CallID: "w7-read", Name: "taskdeck_collect_workspace", Arguments: `{"actions":[{"type":"file","path":"src/a.go"}]}`,
			}}}, nil
		}
		return agentchat.ResponsesResult{ResponseID: "done", Text: "Verified."}, nil
	}
	// First turn performs the real native read exactly once.
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Inspect src/a.go", "confirm_external": true, "expected_revision": 1})
	if w.Code != 200 || reads != 1 {
		t.Fatalf("W7 setup: HTTP=%d reads=%d %s", w.Code, reads, w.Body)
	}
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() { <-start; _, e := store.Save(first, first.Revision); done <- e }()
	go func() { <-start; _, e := store.Save(second, second.Revision); done <- e }()
	close(start)
	stale := 0
	for i := 0; i < 2; i++ {
		e := <-done
		if e == nil {
			accepted++
		} else if errors.Is(e, agentchat.ErrStaleRevision) {
			stale++
		} else {
			t.Fatal(e)
		}
	}
	if accepted != 1 || stale != 1 {
		t.Fatalf("CAS winners=%d stale=%d", accepted, stale)
	}
	if _, err = store.Save(first, first.Revision); !errors.Is(err, agentchat.ErrStaleRevision) {
		t.Fatalf("stale snapshot replay accepted: %v", err)
	}
	saved, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	outputs := 0
	for _, item := range saved.History {
		if item.Type == "function_call_output" && item.CallID == "w7-read" {
			outputs++
			if item.Content != receipt {
				t.Fatal("native receipt changed")
			}
		}
	}
	if outputs != 1 {
		t.Fatalf("native receipt count=%d", outputs)
	}
	// Race actual startup reconciliation only after the completed mock read.
	// A terminal session is not eligible for egress or another observation.
	var reconcilers sync.WaitGroup
	for i := 0; i < 2; i++ {
		reconcilers.Add(1)
		go func() { defer reconcilers.Done(); s.agentReconcileOneStartupSession(context.Background(), store, id) }()
	}
	reconcilers.Wait()
	after, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != saved.Revision {
		t.Fatal("startup reconciliation rewrote terminal observation")
	}
	mu.Lock()
	observedReads, observedCalls := reads, calls
	mu.Unlock()
	if observedReads != 1 || observedCalls != 2 {
		t.Fatalf("startup replayed work: reads=%d calls=%d", observedReads, observedCalls)
	}
	outputs = 0
	for _, item := range after.History {
		if item.Type == "function_call_output" && item.CallID == "w7-read" {
			outputs++
			if item.Content != receipt {
				t.Fatal("reconcile changed receipt")
			}
		}
	}
	if outputs != 1 {
		t.Fatalf("post-reconcile receipt count=%d", outputs)
	}
	g, ok := clp20Guard(t, s, id)
	if !ok || g.NativeReads != 1 || g.NewEvidence != 1 {
		t.Fatalf("W7 guard after concurrent CAS: ok=%t %+v", ok, g)
	}
}

// Stop -> restart -> explicit owner continuation must not replay the original
// ambiguous request or execute native collection a second time.
func TestCLP20PipelineStopRestartExplicitOwnerResume(t *testing.T) {
	s, id := newAgentConversationFixture(t, "stateless")
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	receipt := ""
	s.AgentCollectionCall = func(_ string, ident patchtool.ProjectIdentity, _ []byte) string {
		reads++
		receipt = clp20NativeReceipt(ident, "stop-native-1", strings.Repeat("a", 64))
		return receipt
	}
	calls := 0
	s.AgentChatCall = func(ctx context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		calls++
		if calls == 1 {
			return agentchat.ResponsesResult{Calls: []agentchat.FunctionCall{{
				CallID: "stop-read", Name: "taskdeck_collect_workspace", Arguments: `{"actions":[{"type":"file","path":"src/a.go"}]}`,
			}}}, nil
		}
		stop := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/cancel", map[string]any{})
		if stop.Code != 200 || !strings.Contains(stop.Body.String(), `"cancelled":true`) {
			t.Fatalf("Stop API failed: %d %s", stop.Code, stop.Body)
		}
		<-ctx.Done()
		return agentchat.ResponsesResult{}, ctx.Err()
	}
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Inspect src/a.go", "confirm_external": true, "expected_revision": 1})
	if w.Code < 400 || reads != 1 || calls != 2 {
		t.Fatalf("stop setup: HTTP=%d reads=%d calls=%d", w.Code, reads, calls)
	}
	_ = identity
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != "cancelled" || saved.ProviderRun == nil || saved.ProviderRun.Phase != "unknown" {
		t.Fatal("cancelled UNKNOWN fence not durable after Stop")
	}
	restarted := &Server{Workspace: s.Workspace, Config: s.Config, ConnectionSecrets: s.ConnectionSecrets, AgentChatPack: s.AgentChatPack}
	restarted.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		calls++
		var wire struct{ Input []map[string]any }
		if json.Unmarshal(payload, &wire) != nil {
			t.Fatal("invalid resume payload")
		}
		matches := 0
		for _, it := range wire.Input {
			if it["type"] == "function_call_output" && it["call_id"] == "stop-read" {
				matches++
				if it["output"] != expectedAgentProviderToolOutput("taskdeck_collect_workspace", receipt) {
					t.Fatal("explicit resume changed the compact UNKNOWN receipt projection")
				}
			}
		}
		// This is a new owner turn, not explicit checkpoint resume: historical
		// context may be compacted, but a retained receipt must not be duplicated.
		if matches > 1 {
			t.Fatalf("historical receipt duplicated %d times", matches)
		}
		return agentchat.ResponsesResult{ResponseID: "resume", Text: "New owner-authorized continuation."}, nil
	}
	restarted.AgentCollectionCall = func(string, patchtool.ProjectIdentity, []byte) string {
		t.Fatal("explicit resume replayed native execution")
		return ""
	}
	restarted.agentReconcilePendingOnStartup(context.Background())
	reopened, err := restarted.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	before, err := reopened.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("startup replayed ambiguous provider request")
	}
	guardBefore, guardPresent := clp20Guard(t, restarted, id)
	w = invokeAI(t, restarted.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Resume original task from the verified receipt", "confirm_external": true,
			"expected_revision": before.Revision, "request_id": "r27-explicit-resume", "resume_collection_run_id": saved.ProviderRun.ID})
	if w.Code != 409 || calls != 2 || reads != 1 {
		t.Fatalf("stopped checkpoint resume not refused: HTTP=%d calls=%d reads=%d %s", w.Code, calls, reads, w.Body)
	}
	refused, err := reopened.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if refused.Revision != before.Revision || refused.Status != "cancelled" || refused.ProviderRun == nil || refused.ProviderRun.ID != saved.ProviderRun.ID || refused.ProviderRun.Phase != "unknown" || len(refused.History) != len(before.History) {
		t.Fatal("refused checkpoint resume changed stopped journal")
	}
	for i := range before.History {
		if refused.History[i] != before.History[i] {
			t.Fatal("refused checkpoint resume changed history")
		}
	}
	guardAfter, presentAfter := clp20Guard(t, restarted, id)
	if guardPresent != presentAfter || guardBefore != guardAfter {
		t.Fatal("refused checkpoint resume changed native observation counters")
	}
	// Stop revokes automatic checkpoint recovery. A fresh explicit owner Send
	// authorizes a new turn, not replay of the UNKNOWN provider delivery.
	w = invokeAI(t, restarted.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages",
		map[string]any{"message": "Resume original task from the verified receipt", "confirm_external": true,
			"expected_revision": before.Revision, "request_id": "r27-new-owner-turn"})
	if w.Code != 200 || calls != 3 || reads != 1 {
		t.Fatalf("new owner turn: HTTP=%d calls=%d reads=%d %s", w.Code, calls, reads, w.Body)
	}
	final, err := reopened.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(final.History) < len(before.History) || final.History[len(before.History)-1].Content != receipt {
		t.Fatal("explicit resume discarded the canonical ambiguous receipt")
	}
	if final.ProviderRun == nil || final.ProviderRun.ID == "" || final.ProviderRun.ID == saved.ProviderRun.ID || final.ProviderRun.Kind != "message" || final.ProviderRun.Phase != "completed" {
		t.Fatal("new owner turn did not complete a distinct provider run")
	}
}
