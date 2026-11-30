package agentrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

type testExecutor struct {
	started   chan string
	slotHeld  chan bool
	release   <-chan struct{}
	err       error
	active    atomic.Int32
	peak      atomic.Int32
	mu        sync.Mutex
	cancelled map[string]bool
}

func (e *testExecutor) Execute(ctx context.Context, spec agentchat.RunSpec, _ []agentchat.HistoryItem, _ agentchat.EventSink) error {
	active := e.active.Add(1)
	for {
		peak := e.peak.Load()
		if active <= peak || e.peak.CompareAndSwap(peak, active) {
			break
		}
	}
	defer e.active.Add(-1)
	if e.started != nil {
		e.started <- spec.RunID
	}
	if e.slotHeld != nil {
		e.slotHeld <- GlobalSlotHeld(ctx)
	}
	if e.release == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-e.release:
		return e.err
	}
}

func (e *testExecutor) Cancel(_ context.Context, spec agentchat.RunSpec) error {
	e.mu.Lock()
	if e.cancelled == nil {
		e.cancelled = map[string]bool{}
	}
	e.cancelled[spec.RunID] = true
	e.mu.Unlock()
	return nil
}

func testSpec(t *testing.T, id string) agentchat.RunSpec {
	t.Helper()
	spec := agentchat.RunSpec{
		RunID: id, ConversationID: "conversation-" + id,
		OwnerWorkspaceID: "owner", ExecutionWorkspaceID: "execution-" + id,
		ProviderID: "provider-a", ModelID: "model-a", ProviderConfigVersion: "v1",
		ContextSnapshotID: "snapshot-" + id, AttemptID: "attempt-1", IdempotencyKey: "idem-" + id,
	}
	if err := spec.Validate(); err != nil {
		t.Fatal(err)
	}
	return spec
}

func awaitStatus(t *testing.T, managers []*Manager, ids []string, want Status) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		all := true
		for i, manager := range managers {
			record, ok := manager.Get(ids[i])
			if !ok || record.Status != want {
				all = false
				break
			}
		}
		if all {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("runs did not reach %s", want)
}

func TestGlobalConcurrencyNeverExceedsFiveAcrossManagers(t *testing.T) {
	resetRunSlots()
	release := make(chan struct{})
	executor := &testExecutor{started: make(chan string, 8), release: release}
	root := t.TempDir()
	m1, err := NewManager(filepath.Join(root, "one"), 5, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer m1.Close()
	m2, err := NewManager(filepath.Join(root, "two"), 5, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	managers := []*Manager{m1, m2, m1, m2, m1, m2, m1}
	ids := make([]string, len(managers))
	for i, manager := range managers {
		ids[i] = "run-" + string(rune('a'+i))
		if _, err := manager.Submit(testSpec(t, ids[i]), nil); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < MaxConcurrentRuns; i++ {
		select {
		case <-executor.started:
		case <-time.After(3 * time.Second):
			t.Fatal("expected five active runs")
		}
	}
	if got := executor.active.Load(); got != MaxConcurrentRuns {
		t.Fatalf("active=%d, want %d", got, MaxConcurrentRuns)
	}
	select {
	case id := <-executor.started:
		t.Fatalf("sixth run %s started before a slot was released", id)
	default:
	}
	close(release)
	for _, manager := range managers {
		manager.Close()
	}
	if got := executor.peak.Load(); got > MaxConcurrentRuns {
		t.Fatalf("peak concurrency=%d exceeds limit %d", got, MaxConcurrentRuns)
	}
}

func TestManagerMarksGlobalSlotForNestedAgentChatAdmission(t *testing.T) {
	resetRunSlots()
	executor := &testExecutor{slotHeld: make(chan bool, 1)}
	manager, err := NewManager(filepath.Join(t.TempDir(), "runs"), 1, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	spec := testSpec(t, "run-slot-marker")
	if _, err := manager.Submit(spec, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case held := <-executor.slotHeld:
		if !held {
			t.Fatal("run executor context did not carry its already-held global slot")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run executor did not start")
	}
}

func TestStopOnlyCancelsSelectedRun(t *testing.T) {
	resetRunSlots()
	executor := &testExecutor{started: make(chan string, 2)}
	manager, err := NewManager(filepath.Join(t.TempDir(), "runs"), 2, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	for _, id := range []string{"run-a", "run-b"} {
		if _, err := manager.Submit(testSpec(t, id), nil); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case id := <-executor.started:
			seen[id] = true
		case <-time.After(3 * time.Second):
			t.Fatal("runs did not start")
		}
	}
	if err := manager.Stop(context.Background(), "run-a"); err != nil {
		t.Fatal(err)
	}
	executor.mu.Lock()
	stoppedA, stoppedB := executor.cancelled["run-a"], executor.cancelled["run-b"]
	executor.mu.Unlock()
	if !stoppedA || stoppedB {
		t.Fatalf("cancel scope A=%v B=%v", stoppedA, stoppedB)
	}
	if record, _ := manager.Get("run-b"); record.Status != Running {
		t.Fatalf("run B state=%s, want running", record.Status)
	}
}

func TestQueuedRunRestoresAndExecutesSafeWork(t *testing.T) {
	resetRunSlots()
	dir := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	spec := testSpec(t, "run-queued-restart")
	seed := &Manager{dir: dir}
	queued := Record{Spec: spec, Status: Queued, Attempt: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := seed.saveLocked(queued); err != nil {
		t.Fatal(err)
	}
	executor := &testExecutor{started: make(chan string, 1)}
	manager, err := NewManager(dir, 1, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	select {
	case runID := <-executor.started:
		if runID != spec.RunID {
			t.Fatalf("started run %q", runID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("safe queued work did not resume after restart")
	}
	if record, ok := manager.Get(spec.RunID); !ok || record.Status != Running || record.WorkerEpoch == "" {
		t.Fatal("queued metadata was not restored into the current worker epoch")
	}
}

func TestRestartMarksInFlightInterruptedAndRetryKeepsBinding(t *testing.T) {
 for _, initial := range []Status{Running, WaitingTool} {
  t.Run(string(initial), func(t *testing.T) {
	resetRunSlots()
	dir := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	spec := testSpec(t, "run-restart")
	original := Record{Spec: spec, Status: initial, Attempt: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), History: []agentchat.HistoryItem{{Type:"function_call_output",CallID:"read-1",Content:"native-receipt-marker"}}}
	seed := &Manager{dir: dir}
	if err := seed.saveLocked(original); err != nil {
		t.Fatal(err)
	}
	// Read-only recovery must expose interruption without changing the journal
	// or losing the receipt and snapshot binding before manager startup.
	view, err := ReadRecords(dir)
	if err != nil { t.Fatal(err) }
	if len(view) != 1 || view[0].Status != Interrupted || view[0].RetrySafe || view[0].Spec.ContextSnapshotID != spec.ContextSnapshotID || len(view[0].History) != 1 || view[0].History[0] != original.History[0] {
		t.Fatal("read-only interrupted projection lost receipt or binding")
	}
	durable, err := readRunRecords(dir)
	if err != nil { t.Fatal(err) }
	if len(durable) != 1 || durable[0].Status != initial || durable[0].Spec.ContextSnapshotID != spec.ContextSnapshotID || len(durable[0].History) != 1 || durable[0].History[0] != original.History[0] {
		t.Fatal("read-only interrupted projection changed durable journal")
	}
	// A queued sentinel synchronizes with the single worker after startup.
	sentinel := testSpec(t, "run-restart-sentinel")
	if err := seed.saveLocked(Record{Spec: sentinel, Status: Queued, Attempt: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil { t.Fatal(err) }
	release := make(chan struct{})
	executor := &testExecutor{started: make(chan string, 2), release: release}
	manager, err := NewManager(dir, 1, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	loaded, ok := manager.Get(spec.RunID)
	if !ok || loaded.Status != Interrupted {
		t.Fatalf("loaded status=%s, want interrupted", loaded.Status)
	}
	if loaded.Spec.ContextSnapshotID != spec.ContextSnapshotID || len(loaded.History)!=1 || loaded.History[0] != original.History[0] || loaded.RetrySafe { t.Fatal("restart lost snapshot/receipt or marked uncertain run retry-safe") }
	// Verify the interrupted transition and exact receipt were persisted, not
	// merely updated in the manager's in-memory projection.
	reopened, err := readRunRecords(dir)
	if err != nil { t.Fatal(err) }
	found := 0
	for _, record := range reopened {
		if record.Spec.RunID != spec.RunID { continue }
		found++
		if record.Status != Interrupted || record.RetrySafe || record.Spec.ContextSnapshotID != spec.ContextSnapshotID || len(record.History) != 1 || record.History[0] != original.History[0] {
			t.Fatal("persisted interrupted journal lost receipt or safety binding")
		}
	}
	if found != 1 { t.Fatalf("persisted interrupted run count=%d", found) }
	select {
	case started := <-executor.started:
		if started != sentinel.RunID { t.Fatalf("unexpected run reached executor: %s", started) }
	case <-time.After(2 * time.Second): t.Fatal("queued sentinel did not reach worker")
	}
	// The sentinel holds the only worker; startup scheduling has completed.
	manager.mu.RLock()
	_, scheduled := manager.scheduled[spec.RunID]
	manager.mu.RUnlock()
	if scheduled { t.Fatal("interrupted run was scheduled during startup") }
	if _, err := manager.Retry(spec.RunID); err == nil {
		t.Fatal("uncertain interrupted run was retried without review")
	}
	if _, err := manager.ResumeAfterReview(spec.RunID, false); err == nil {
		t.Fatal("uncertain run resumed without explicit side-effect review")
	}
	// A late automatic completion from the pre-restart attempt cannot
	// resurrect an interrupted run, even with a well-formed result.
	late := []agentchat.HistoryItem{{Type: "function_call_output", CallID: "read-1", Content: "late-result"}}
	for _, attempt := range []string{spec.AttemptID, "stale-attempt"} {
		if attempt == "" { t.Fatal("automatic continuation fixture requires a nonempty attempt ID") }
		if _, err := manager.continueWithToolResults(spec.RunID, late, "late-snapshot", attempt, nil); err == nil {
			t.Fatalf("automatic continuation resurrected interrupted run for attempt %q", attempt)
		}
	}
	// Refused recovery must leave the interrupted journal and receipt intact.
	denied, ok := manager.Get(spec.RunID)
	if !ok || denied.Status != Interrupted || denied.RetrySafe || denied.Attempt != loaded.Attempt || denied.Spec.AttemptID != loaded.Spec.AttemptID || denied.Spec.ContextSnapshotID != loaded.Spec.ContextSnapshotID || len(denied.History) != 1 || denied.History[0] != original.History[0] {
		t.Fatal("denied retry changed interrupted run or receipt")
	}
	retried, err := manager.ResumeAfterReview(spec.RunID, true)
	if err != nil {
		t.Fatal(err)
	}
	if retried.Spec.OwnerWorkspaceID != spec.OwnerWorkspaceID || retried.Spec.ExecutionWorkspaceID != spec.ExecutionWorkspaceID || retried.Spec.ProviderID != spec.ProviderID || retried.Spec.ModelID != spec.ModelID || retried.Spec.ContextSnapshotID != spec.ContextSnapshotID {
		t.Fatal("retry changed immutable run binding")
	}
	if retried.Spec.AttemptID == spec.AttemptID || retried.Spec.IdempotencyKey == spec.IdempotencyKey || retried.Attempt != 2 {
		t.Fatal("retry did not create a new attempt identity")
	}
	close(release)
	select {
	case started := <-executor.started:
		if started != spec.RunID { t.Fatalf("reviewed retry started unexpected run: %s", started) }
	case <-time.After(2 * time.Second):
		t.Fatal("reviewed retry did not reach worker after sentinel release")
	}
  })
 }
}

func TestRetryRequiresSafeFailureClassification(t *testing.T) {
	resetRunSlots()
	release := make(chan struct{})
	close(release)
	executor := &testExecutor{release: release, err: RetrySafeError{Err: errors.New("validation failed before provider egress")}}
	manager, err := NewManager(filepath.Join(t.TempDir(), "runs"), 1, executor)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	spec := testSpec(t, "run-retry-safe")
	if _, err := manager.Submit(spec, nil); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, []*Manager{manager}, []string{spec.RunID}, Failed)
	record, _ := manager.Get(spec.RunID)
	if !record.RetrySafe || record.LastError == "validation failed before provider egress" {
		t.Fatal("retryability or error redaction was not persisted safely")
	}
	if retried, err := manager.Retry(spec.RunID); err != nil || retried.Attempt != 2 {
		t.Fatalf("safe retry failed: %+v %v", retried, err)
	}
}

func resetRunSlots() {
	for {
		select {
		case <-globalRunSlots:
		default:
			return
		}
	}
}
