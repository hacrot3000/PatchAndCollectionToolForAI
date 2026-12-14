package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// directLegacyMigrationHub exercises the retained migration helper without
// changing Shared Server's policy that legacy journals are not auto-imported.
func directLegacyMigrationHub(t *testing.T, s *Server, legacy, owner string) (*agentrun.CoordinationHub, error) {
	t.Helper()
	privatePath, err := aiPrivatePath(s.Workspace)
	if err != nil { return nil, err }
	project, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil { return nil, err }
	hubPath := filepath.Join(filepath.Dir(privatePath), "agent-coordination-"+aiWorkspaceHash(s.Workspace)+"-"+aiOwnerHash(owner), "coordination.json")
	if err := s.migrateLegacyCoordinationJournal(legacy, hubPath, owner); err != nil { return nil, err }
	return agentrun.NewCoordinationHub(hubPath, owner, project.ID)
}

// Shared mode must not automatically import an unscoped legacy journal.
// The old bytes remain available for explicit, independently reviewed recovery.
func TestSharedCoordinationDoesNotAutoMigrateLegacy(t *testing.T) {
	s := newAIServerForTest(t)
	s.Config.SharedServerEnabled = true
	s.Config.SharedProjectID = "fixture-project"
	store, err := identity.OpenSQLiteStore(context.Background(), filepath.Join(t.TempDir(), "identity.db"))
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = store.Close() })
	s.Identity = store
	now := time.Now().UTC()
	if _, err := store.EnsureProject(context.Background(), identity.Project{ID: "fixture-project-id", Key: s.Config.SharedProjectID, Enabled: true, CreatedAt: now, UpdatedAt: now}); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(s.Workspace, 0700); err != nil { t.Fatal(err) }
	if _, err := patchtool.EnsureProjectIdentity(s.Workspace); err != nil { t.Fatal(err) }
	privatePath, err := aiPrivatePath(s.Workspace)
	if err != nil { t.Fatal(err) }
	legacy := filepath.Join(filepath.Dir(privatePath), "agent-coordination-"+aiWorkspaceHash(s.Workspace), "coordination.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil { t.Fatal(err) }
	before := []byte(`{"version":1,"peers":{"foreign":{"status":"idle"}}}`)
	if err := os.WriteFile(legacy, before, 0600); err != nil { t.Fatal(err) }
	alice, err := s.agentCoordinationHub("user:alice")
	if err != nil { t.Fatal(err) }
	bob, err := s.agentCoordinationHub("user:bob")
	if err != nil { t.Fatal(err) }
	for _, hub := range []*agentrun.CoordinationHub{alice, bob} {
		peers, err := hub.Peers("")
		if err != nil { t.Fatal(err) }
		if len(peers) != 0 { t.Fatalf("legacy peer leaked: %+v", peers) }
	}
	if _, err := alice.UpsertPeer(agentrun.Peer{ConversationID: "alice-only", Status: agentrun.PeerIdle}); err != nil { t.Fatal(err) }
	peers, err := bob.Peers("")
	if err != nil { t.Fatal(err) }
	if len(peers) != 0 { t.Fatalf("alice peer leaked to bob: %+v", peers) }
	aliceAgain, err := s.agentCoordinationHub("user:alice")
	if err != nil { t.Fatal(err) }
	peers, err = aliceAgain.Peers("")
	if err != nil || len(peers) != 1 || peers[0].ConversationID != "alice-only" { t.Fatalf("alice peer not persisted: %+v %v", peers, err) }
	after, err := os.ReadFile(legacy)
	if err != nil || !bytes.Equal(after, before) { t.Fatalf("legacy journal changed or disappeared: %v", err) }
}

func TestSharedCoordinationAPIDoesNotExposeLegacyJournal(t *testing.T) {
	s, conversations, groups, legacyPath := agentLegacyCoordinationFixture(t)
	before, err := os.ReadFile(legacyPath)
	if err != nil { t.Fatal(err) }
	req := httptest.NewRequest(http.MethodGet, "/api/agent/coordination?group_id="+groups["user:alice"].ID+"&conversation_id="+conversations["user:alice"].ID, nil)
	principal := identity.Principal{UserID: identity.ID("alice"), ProjectID: identity.ID(groups["user:alice"].ProjectID), Permissions: map[string]bool{identity.PermissionSettingsRead: true}}
	req = req.WithContext(context.WithValue(req.Context(), sharedPrincipalContextKey{}, principal))
	rec := httptest.NewRecorder()
	s.agentCoordinationAPI(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("coordination API: HTTP %d %s", rec.Code, rec.Body) }
	if strings.Contains(rec.Body.String(), "alice message") || strings.Contains(rec.Body.String(), "bob.api") { t.Fatal("legacy record exposed through shared API") }
	after, err := os.ReadFile(legacyPath)
	if err != nil || !bytes.Equal(after, before) { t.Fatalf("legacy journal changed: %v", err) }
}
