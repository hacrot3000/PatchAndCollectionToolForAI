package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/session"
	"bletonfc/vscode_tasks_menu/internal/tasks"
)

type broadcastTestService struct {
	session.Service
	metas  map[string]session.Metadata
	inputs map[string][]string
}

func newBroadcastTestService() *broadcastTestService {
	return &broadcastTestService{
		metas: map[string]session.Metadata{
			"1": {ID: "1", TaskID: 0, Label: "Terminal 1", Status: "running"},
			"2": {ID: "2", TaskID: 42, Label: "Task 2", Status: "running"},
			"3": {ID: "3", TaskID: 0, Label: "Terminal 3", Status: "running"},
			"4": {ID: "4", TaskID: 0, Label: "Terminal 4", Status: "running"},
			"5": {ID: "5", TaskID: 0, Label: "Terminal 5", Status: "running"},
			"6": {ID: "6", TaskID: 0, Label: "Terminal 6", Status: "exited"},
		},
		inputs: map[string][]string{},
	}
}

func (s *broadcastTestService) List() []session.Metadata {
	out := make([]session.Metadata, 0, len(s.metas))
	for _, meta := range s.metas {
		out = append(out, meta)
	}
	return out
}

func (s *broadcastTestService) Metadata(id string) (session.Metadata, bool) {
	meta, ok := s.metas[id]
	return meta, ok
}

func (s *broadcastTestService) Input(id string, data []byte) error {
	s.inputs[id] = append(s.inputs[id], string(data))
	return nil
}

func (s *broadcastTestService) Start(tasks.Execution) (session.Metadata, error) {
	panic("unexpected Start")
}

func postBroadcast(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/broadcast", strings.NewReader(body))
	rr := httptest.NewRecorder()
	srv.broadcastStateAPI(rr, req)
	return rr
}

func decodeBroadcastState(t *testing.T, rr *httptest.ResponseRecorder) broadcastState {
	t.Helper()
	var state broadcastState
	if err := json.Unmarshal(rr.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode broadcast state: %v body=%s", err, rr.Body.String())
	}
	return state
}

func createBroadcastGroupForTest(t *testing.T, srv *Server, name, preset string) string {
	t.Helper()
	rr := postBroadcast(t, srv, `{"action":"create_group","name":"`+name+`","preset":"`+preset+`"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create group status=%d body=%s", rr.Code, rr.Body.String())
	}
	state := decodeBroadcastState(t, rr)
	if len(state.Groups) == 0 {
		t.Fatal("group not created")
	}
	return state.Groups[len(state.Groups)-1].ID
}

func assignBroadcastGroupForTest(t *testing.T, srv *Server, sessionID, groupID string) {
	t.Helper()
	rr := postBroadcast(t, srv, `{"action":"assign","session_id":"`+sessionID+`","group_id":"`+groupID+`"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("assign session=%s status=%d body=%s", sessionID, rr.Code, rr.Body.String())
	}
}

func setBroadcastModeForTest(t *testing.T, srv *Server, mode string) {
	t.Helper()
	rr := postBroadcast(t, srv, `{"action":"set_mode","mode":"`+mode+`"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("set mode=%s status=%d body=%s", mode, rr.Code, rr.Body.String())
	}
}

func resetBroadcastInputs(service *broadcastTestService) {
	service.inputs = map[string][]string{}
}

func TestBroadcastModesAndGroups(t *testing.T) {
	workspace := t.TempDir()
	service := newBroadcastTestService()
	srv := &Server{Workspace: workspace, Sessions: service}

	groupA := createBroadcastGroupForTest(t, srv, "Group A", "ocean")
	groupB := createBroadcastGroupForTest(t, srv, "Group B", "forest")
	assignBroadcastGroupForTest(t, srv, "1", groupA)
	assignBroadcastGroupForTest(t, srv, "2", groupA)
	assignBroadcastGroupForTest(t, srv, "3", groupB)
	assignBroadcastGroupForTest(t, srv, "4", groupB)

	setBroadcastModeForTest(t, srv, broadcastModeAll)
	rr := postBroadcast(t, srv, `{"action":"input","source_id":"1","data":"Y"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("broadcast all status=%d body=%s", rr.Code, rr.Body.String())
	}
	if len(service.inputs["1"]) != 0 {
		t.Fatal("source session received duplicate broadcast input")
	}
	for _, id := range []string{"2", "3", "4", "5"} {
		if got := strings.Join(service.inputs[id], ""); got != "Y" {
			t.Fatalf("broadcast all session %s got %q want Y", id, got)
		}
	}
	if len(service.inputs["6"]) != 0 {
		t.Fatal("exited session received broadcast input")
	}

	resetBroadcastInputs(service)
	setBroadcastModeForTest(t, srv, broadcastModeGroup)
	rr = postBroadcast(t, srv, `{"action":"input","source_id":"1","data":"Y"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("broadcast group A status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := strings.Join(service.inputs["2"], ""); got != "Y" {
		t.Fatalf("group peer got %q want Y", got)
	}
	for _, id := range []string{"1", "3", "4", "5", "6"} {
		if len(service.inputs[id]) != 0 {
			t.Fatalf("non-peer session %s received group input %#v", id, service.inputs[id])
		}
	}

	resetBroadcastInputs(service)
	rr = postBroadcast(t, srv, `{"action":"input","source_id":"3","data":"\r"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("broadcast group B Enter status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := strings.Join(service.inputs["4"], ""); got != "\r" {
		t.Fatalf("group B peer got raw input %q want carriage return", got)
	}
	for _, id := range []string{"1", "2", "3", "5", "6"} {
		if len(service.inputs[id]) != 0 {
			t.Fatalf("session %s unexpectedly received group B Enter", id)
		}
	}

	resetBroadcastInputs(service)
	rr = postBroadcast(t, srv, `{"action":"input","source_id":"5","data":"N"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("ungrouped source status=%d body=%s", rr.Code, rr.Body.String())
	}
	if len(service.inputs) != 0 {
		t.Fatalf("ungrouped source broadcast to peers: %#v", service.inputs)
	}

	resetBroadcastInputs(service)
	setBroadcastModeForTest(t, srv, broadcastModeNone)
	rr = postBroadcast(t, srv, `{"action":"input","source_id":"1","data":"Z"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("broadcast none status=%d body=%s", rr.Code, rr.Body.String())
	}
	if len(service.inputs) != 0 {
		t.Fatalf("broadcast none delivered input: %#v", service.inputs)
	}
}

func TestBroadcastStatePersistsAndGroupRemovalCleansAssignments(t *testing.T) {
	workspace := t.TempDir()
	service := newBroadcastTestService()
	srv := &Server{Workspace: workspace, Sessions: service}
	groupID := createBroadcastGroupForTest(t, srv, "Operators", "violet")
	assignBroadcastGroupForTest(t, srv, "1", groupID)
	setBroadcastModeForTest(t, srv, broadcastModeGroup)

	stat, err := os.Stat(broadcastStatePath(workspace))
	if err != nil {
		t.Fatal(err)
	}
	if stat.Mode().Perm() != 0o600 {
		t.Fatalf("broadcast state mode=%o want 600", stat.Mode().Perm())
	}

	replacement := &Server{Workspace: workspace, Sessions: service}
	get := httptest.NewRequest(http.MethodGet, "/api/broadcast", nil)
	getRR := httptest.NewRecorder()
	replacement.broadcastStateAPI(getRR, get)
	if getRR.Code != http.StatusOK {
		t.Fatalf("reload state status=%d body=%s", getRR.Code, getRR.Body.String())
	}
	state := decodeBroadcastState(t, getRR)
	if state.Mode != broadcastModeGroup || state.Assignments["1"] != groupID {
		t.Fatalf("broadcast state not restored: %#v", state)
	}

	rr := postBroadcast(t, replacement, `{"action":"delete_group","group_id":"`+groupID+`"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("delete group status=%d body=%s", rr.Code, rr.Body.String())
	}
	state = decodeBroadcastState(t, rr)
	if len(state.Groups) != 0 || state.Assignments["1"] != "" {
		t.Fatalf("delete group did not clean assignment: %#v", state)
	}
}

func TestBroadcastStateSurvivesRuntimeDirectoryReplacement(t *testing.T) {
	workspace := t.TempDir()
	service := newBroadcastTestService()
	srv := &Server{Workspace: workspace, Sessions: service}
	groupID := createBroadcastGroupForTest(t, srv, "Persistent", "cyan")
	assignBroadcastGroupForTest(t, srv, "1", groupID)
	setBroadcastModeForTest(t, srv, broadcastModeGroup)

	if _, err := os.Stat(broadcastStatePath(workspace)); err != nil {
		t.Fatalf("project broadcast state missing: %v", err)
	}
	if err := os.RemoveAll(filepath.Dir(legacyBroadcastStatePath(workspace))); err != nil {
		t.Fatal(err)
	}

	replacement := &Server{Workspace: workspace, Sessions: service}
	get := httptest.NewRequest(http.MethodGet, "/api/broadcast", nil)
	rr := httptest.NewRecorder()
	replacement.broadcastStateAPI(rr, get)
	if rr.Code != http.StatusOK {
		t.Fatalf("broadcast reload after runtime-dir replacement status=%d body=%s", rr.Code, rr.Body.String())
	}
	state := decodeBroadcastState(t, rr)
	if state.Mode != broadcastModeGroup || len(state.Groups) != 1 || state.Groups[0].ID != groupID || state.Assignments["1"] != groupID {
		t.Fatalf("project broadcast state did not survive runtime-dir replacement: %#v", state)
	}
}

func TestBroadcastStateMigratesLegacyRuntimeFile(t *testing.T) {
	workspace := t.TempDir()
	legacy := legacyBroadcastStatePath(workspace)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	legacyState := broadcastState{
		Version: broadcastStateVersion,
		Mode: broadcastModeGroup,
		Groups: []broadcastGroup{{ID: "legacy-group", Name: "Legacy", Preset: "ocean"}},
		Assignments: map[string]string{"1": "legacy-group"},
	}
	data, err := json.Marshal(legacyState)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, data, 0o600); err != nil {
		t.Fatal(err)
	}

	state, err := loadBroadcastState(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if state.Mode != broadcastModeGroup || len(state.Groups) != 1 || state.Assignments["1"] != "legacy-group" {
		t.Fatalf("legacy broadcast state not migrated: %#v", state)
	}
	info, err := os.Stat(broadcastStatePath(workspace))
	if err != nil {
		t.Fatalf("migrated project broadcast state missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("migrated broadcast state mode=%o want 600", info.Mode().Perm())
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy runtime broadcast state should remain available for immediate rollback: %v", err)
	}
}


func TestBroadcastGroupEnvironmentCreateUpdateAndValidate(t *testing.T) {
	workspace := t.TempDir()
	srv := &Server{Workspace: workspace, Sessions: newBroadcastTestService()}

	rr := postBroadcast(t, srv, `{"action":"create_group","name":"Build","preset":"amber","environment":{"TARGET":"gateway","FEATURE_FLAG":"1"}}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create group env status=%d body=%s", rr.Code, rr.Body.String())
	}
	state := decodeBroadcastState(t, rr)
	if len(state.Groups) != 1 {
		t.Fatalf("group count=%d want 1", len(state.Groups))
	}
	group := state.Groups[0]
	if group.Environment["TARGET"] != "gateway" || group.Environment["FEATURE_FLAG"] != "1" {
		t.Fatalf("group environment=%#v", group.Environment)
	}

	// An older client that omits environment while renaming/recoloring must not
	// accidentally erase the stored group environment.
	rr = postBroadcast(t, srv, `{"action":"update_group","group_id":"`+group.ID+`","name":"Build 2","preset":"forest"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("update group without env status=%d body=%s", rr.Code, rr.Body.String())
	}
	state = decodeBroadcastState(t, rr)
	if state.Groups[0].Environment["TARGET"] != "gateway" {
		t.Fatalf("environment erased by legacy update: %#v", state.Groups[0].Environment)
	}

	// An explicit empty object clears the environment.
	rr = postBroadcast(t, srv, `{"action":"update_group","group_id":"`+group.ID+`","name":"Build 2","preset":"forest","environment":{}}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("clear group env status=%d body=%s", rr.Code, rr.Body.String())
	}
	state = decodeBroadcastState(t, rr)
	if len(state.Groups[0].Environment) != 0 {
		t.Fatalf("environment not cleared: %#v", state.Groups[0].Environment)
	}

	rr = postBroadcast(t, srv, `{"action":"update_group","group_id":"`+group.ID+`","name":"Build 2","preset":"forest","environment":{"BAD-NAME":"x"}}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid env key status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestBroadcastRejectsInvalidPreset(t *testing.T) {
	srv := &Server{Workspace: t.TempDir(), Sessions: newBroadcastTestService()}
	rr := postBroadcast(t, srv, `{"action":"create_group","name":"Unsafe","preset":"custom-css"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid preset status=%d body=%s", rr.Code, rr.Body.String())
	}
}


func TestBroadcastNewTerminalAndStaleGroupInput(t *testing.T) {
 workspace := t.TempDir()
 service := newBroadcastTestService()
 srv := &Server{Workspace: workspace, Sessions: service}
 live := createBroadcastGroupForTest(t, srv, "LIVE", "forest")
 local := createBroadcastGroupForTest(t, srv, "Local", "slate")
 assignBroadcastGroupForTest(t, srv, "1", live)
 assignBroadcastGroupForTest(t, srv, "2", live)
 assignBroadcastGroupForTest(t, srv, "3", local)
 setBroadcastModeForTest(t, srv, broadcastModeGroup)

 // Newly created sessions have no implicit assignment, even when LIVE
 // already exists and group broadcasting is enabled.
 service.metas["new"] = session.Metadata{ID:"new",Status:"running"}
 rr := httptest.NewRecorder()
 srv.broadcastStateAPI(rr, httptest.NewRequest(http.MethodGet, "/api/broadcast", nil))
 if rr.Code != http.StatusOK {t.Fatalf("get state: %d",rr.Code)}
 if state := decodeBroadcastState(t,rr);state.Assignments["new"]!="" {t.Fatal("new terminal inherited a group")}
 assignBroadcastGroupForTest(t,srv,"new",local)
 rr = postBroadcast(t,srv,`{"action":"input","source_id":"new","data":"x","expected_mode":"group","expected_group_id":"`+local+`"}`)
 if rr.Code!=http.StatusOK||strings.Join(service.inputs["3"],"")!="x"||len(service.inputs["1"])!=0||len(service.inputs["2"])!=0 {
  t.Fatalf("new terminal broadcast crossed groups: %d %#v",rr.Code,service.inputs)
 }
 resetBroadcastInputs(service)
 assignBroadcastGroupForTest(t,srv,"new",live)
 rr=postBroadcast(t,srv,`{"action":"input","source_id":"new","data":"x","expected_mode":"group","expected_group_id":"`+local+`"}`)
 if rr.Code!=http.StatusConflict||len(service.inputs)!=0{t.Fatalf("stale group input forwarded: %d %#v",rr.Code,service.inputs)}
 setBroadcastModeForTest(t,srv,broadcastModeAll)
 rr=postBroadcast(t,srv,`{"action":"input","source_id":"new","data":"x","expected_mode":"group","expected_group_id":"`+live+`"}`)
 if rr.Code!=http.StatusConflict||len(service.inputs)!=0{t.Fatalf("stale mode input forwarded: %d %#v",rr.Code,service.inputs)}
 setBroadcastModeForTest(t,srv,broadcastModeGroup)
 assignBroadcastGroupForTest(t,srv,"new","")
 rr=postBroadcast(t,srv,`{"action":"input","source_id":"new","data":"x","expected_mode":"group","expected_group_id":"`+live+`"}`)
 if rr.Code!=http.StatusConflict||len(service.inputs)!=0{t.Fatalf("removed membership still forwards: %d %#v",rr.Code,service.inputs)}
}


func TestBroadcastSplitExplicitPeersOnly(t *testing.T) {
 service := newBroadcastTestService()
 srv := &Server{Workspace:t.TempDir(),Sessions:service}
 live := createBroadcastGroupForTest(t,srv,"LIVE","forest")
 assignBroadcastGroupForTest(t,srv,"1",live)
 assignBroadcastGroupForTest(t,srv,"4",live)
 setBroadcastModeForTest(t,srv,broadcastModeSplit)
 rr := postBroadcast(t,srv,`{"action":"input","source_id":"1","expected_mode":"split","split_target_ids":["2","3"],"data":"x"}`)
 if rr.Code!=http.StatusOK || len(service.inputs)!=2 || strings.Join(service.inputs["2"],"")!="x" || strings.Join(service.inputs["3"],"")!="x" {
  t.Fatalf("split input escaped explicit peer set: %d %#v",rr.Code,service.inputs)
 }
 for _, peers := range []string{`[]`,`["1","2"]`,`["2","2"]`,`["2","6"]`,`["2","missing"]`} {
  resetBroadcastInputs(service)
  rr=postBroadcast(t,srv,`{"action":"input","source_id":"1","expected_mode":"split","split_target_ids":`+peers+`,"data":"x"}`)
  if rr.Code<400 || len(service.inputs)!=0 {t.Fatalf("invalid peers %s forwarded: %d %#v",peers,rr.Code,service.inputs)}
 }
 resetBroadcastInputs(service)
 rr=postBroadcast(t,srv,`{"action":"input","source_id":"1","data":"x"}`)
 if rr.Code<400||len(service.inputs)!=0 {t.Fatal("legacy input must not fall back to All in split mode")}
 setBroadcastModeForTest(t,srv,broadcastModeAll)
 rr=postBroadcast(t,srv,`{"action":"input","source_id":"1","expected_mode":"split","split_target_ids":["2"],"data":"x"}`)
 if rr.Code!=http.StatusConflict||len(service.inputs)!=0 {t.Fatal("stale split input forwarded after mode change")}
}
