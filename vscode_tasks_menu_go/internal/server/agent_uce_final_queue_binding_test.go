package server

import (
	"errors"
 "context"
	"os"
	"path/filepath"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestOMPUCEFinalQueueApprovalBinding(t *testing.T) {
	s, id, _, _ := providerToolRunFixture(t, "omp-final-queue-binding")
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		t.Helper()
		items, err := os.ReadDir(filepath.Join(s.Workspace, "patchs"))
		if os.IsNotExist(err) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, item := range items {
			if !item.IsDir() && filepath.Ext(item.Name()) == ".zip" {
				n++
			}
		}
		return n
	}
	p, err := uce.Parse("c \"new.go\"\n+package p")
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.agentResolveUCEProposal("local", id, p)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := s.agentValidateUCEAdmission("local", id, "ops-call", p, identity)
	if err != nil {
		t.Fatal(err)
	}
	before := count()
	if _, err = s.agentQueueUCE(context.Background(),"local", id, "ops-call", "ops", p, res, identity, uce.DigestString("different")); !errors.Is(err, errUCEApprovalPayloadChanged) {
		t.Fatalf("changed OPS approval not refused: %v", err)
	}
	if count() != before {
		t.Fatal("mismatched OPS reached native queue")
	}
	queued, err := s.agentQueueUCE(context.Background(),"local", id, "ops-call", "ops", p, res, identity, approved)
	if err != nil || queued.Receipt.SHA256 != approved || count() != before+1 {
		t.Fatalf("exact OPS package not queued: %+v %v", queued.Receipt, err)
	}
	reg, scope, err := s.agentUCERegistry("local", id)
	if err != nil {
		t.Fatal(err)
	}
	x, err := reg.RegisterCommandProfile(scope, uce.CommandProfile{Argv: []string{"bash", "scripts/regression.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	command, err := uce.Parse("run " + x.String())
	if err != nil {
		t.Fatal(err)
	}
	manifestSHA, err := s.agentValidateUCEAdmission("local", id, "cmd-call", command, identity)
	if err != nil {
		t.Fatal(err)
	}
	before = count()
	if _, err = s.agentQueueUCECommand(context.Background(),"local", id, "cmd-call", "cmd", command, identity, ""); !errors.Is(err, errUCEApprovalPayloadChanged) {
		t.Fatalf("missing command approval not refused: %v", err)
	}
	if count() != before {
		t.Fatal("unapproved command reached native queue")
	}
	cmd, err := s.agentQueueUCECommand(context.Background(),"local", id, "cmd-call", "cmd", command, identity, manifestSHA)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.Workspace, filepath.FromSlash(cmd.Receipt.QueuePath)))
	if err != nil || uce.DigestString(string(raw)) != cmd.Receipt.SHA256 ||
		cmd.Receipt.SHA256 == manifestSHA || count() != before+1 {
		t.Fatalf("command archive receipt incorrectly bound: %+v %v", cmd.Receipt, err)
	}
}
