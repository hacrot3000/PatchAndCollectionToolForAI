package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/session"
)

type broadcastRequest struct {
	Action      string            `json:"action"`
	Mode        string            `json:"mode,omitempty"`
	GroupID     string            `json:"group_id,omitempty"`
	Name        string            `json:"name,omitempty"`
	Preset      string            `json:"preset,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	SessionID   string            `json:"session_id,omitempty"`
	SourceID    string            `json:"source_id,omitempty"`
	Data        string            `json:"data,omitempty"`
	ExpectedMode string           `json:"expected_mode,omitempty"`
	ExpectedGroupID string        `json:"expected_group_id,omitempty"`
	SplitTargetIDs []string        `json:"split_target_ids,omitempty"`
}

func (s *Server) broadcastStateAPI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		state, err := loadBroadcastState(s.Workspace)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, state)
	case http.MethodPost:
		var req broadcastRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		switch strings.TrimSpace(req.Action) {
		case "set_mode":
			s.broadcastSetMode(w, req)
		case "create_group":
			s.broadcastCreateGroup(w, req)
		case "update_group":
			s.broadcastUpdateGroup(w, req)
		case "delete_group":
			s.broadcastDeleteGroup(w, req)
		case "assign":
			s.broadcastAssign(w, req)
		case "input":
			s.broadcastInput(w, req)
		default:
			http.Error(w, "unknown broadcast action", http.StatusBadRequest)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) broadcastSetMode(w http.ResponseWriter, req broadcastRequest) {
	mode := strings.TrimSpace(req.Mode)
	if !validBroadcastMode(mode) {
		http.Error(w, "invalid broadcast mode", http.StatusBadRequest)
		return
	}
	state, err := mutateBroadcastState(s.Workspace, func(state *broadcastState) error {
		state.Mode = mode
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) broadcastCreateGroup(w http.ResponseWriter, req broadcastRequest) {
	name := normalizeBroadcastGroupName(req.Name)
	preset := strings.TrimSpace(req.Preset)
	if name == "" {
		http.Error(w, "group name is required", http.StatusBadRequest)
		return
	}
	if !validBroadcastPreset(preset) {
		http.Error(w, "invalid group color preset", http.StatusBadRequest)
		return
	}
	if err := validateProjectProfileEnvironment(req.Environment); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	environment := normalizeProjectProfileEnvironment(req.Environment)
	id, err := newBroadcastGroupID()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	state, err := mutateBroadcastState(s.Workspace, func(state *broadcastState) error {
		state.Groups = append(state.Groups, broadcastGroup{ID: id, Name: name, Preset: preset, Environment: environment})
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, state)
}

func (s *Server) broadcastUpdateGroup(w http.ResponseWriter, req broadcastRequest) {
	id := strings.TrimSpace(req.GroupID)
	name := normalizeBroadcastGroupName(req.Name)
	preset := strings.TrimSpace(req.Preset)
	if id == "" || name == "" {
		http.Error(w, "group id and name are required", http.StatusBadRequest)
		return
	}
	if !validBroadcastPreset(preset) {
		http.Error(w, "invalid group color preset", http.StatusBadRequest)
		return
	}
	if req.Environment != nil {
		if err := validateProjectProfileEnvironment(req.Environment); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	state, err := mutateBroadcastState(s.Workspace, func(state *broadcastState) error {
		group, ok := findBroadcastGroup(state, id)
		if !ok {
			return errBroadcastGroupNotFound
		}
		group.Name, group.Preset = name, preset
		if req.Environment != nil {
			group.Environment = normalizeProjectProfileEnvironment(req.Environment)
		}
		return nil
	})
	if err != nil {
		if err == errBroadcastGroupNotFound {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) broadcastDeleteGroup(w http.ResponseWriter, req broadcastRequest) {
	id := strings.TrimSpace(req.GroupID)
	if id == "" {
		http.Error(w, "group id is required", http.StatusBadRequest)
		return
	}
	state, err := mutateBroadcastState(s.Workspace, func(state *broadcastState) error {
		found := false
		groups := state.Groups[:0]
		for _, group := range state.Groups {
			if group.ID == id {
				found = true
				continue
			}
			groups = append(groups, group)
		}
		if !found {
			return errBroadcastGroupNotFound
		}
		state.Groups = groups
		for sessionID, groupID := range state.Assignments {
			if groupID == id {
				delete(state.Assignments, sessionID)
			}
		}
		return nil
	})
	if err != nil {
		if err == errBroadcastGroupNotFound {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) broadcastAssign(w http.ResponseWriter, req broadcastRequest) {
	sessionID := strings.TrimSpace(req.SessionID)
	groupID := strings.TrimSpace(req.GroupID)
	if sessionID == "" {
		http.Error(w, "session id is required", http.StatusBadRequest)
		return
	}
	if _, ok := s.Sessions.Metadata(sessionID); !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	state, err := mutateBroadcastState(s.Workspace, func(state *broadcastState) error {
		if groupID == "" {
			delete(state.Assignments, sessionID)
			return nil
		}
		if _, ok := findBroadcastGroup(state, groupID); !ok {
			return errBroadcastGroupNotFound
		}
		state.Assignments[sessionID] = groupID
		return nil
	})
	if err != nil {
		if err == errBroadcastGroupNotFound {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) broadcastInput(w http.ResponseWriter, req broadcastRequest) {
	sourceID := strings.TrimSpace(req.SourceID)
	if sourceID == "" {
		http.Error(w, "source session id is required", http.StatusBadRequest)
		return
	}
	source, ok := s.Sessions.Metadata(sourceID)
	if !ok {
		http.Error(w, "source session not found", http.StatusNotFound)
		return
	}
	if source.Status != "running" || req.Data == "" {
		writeJSON(w, http.StatusOK, map[string]any{"delivered": 0})
		return
	}
	state, err := loadBroadcastState(s.Workspace)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// A queued browser keystroke must not be reinterpreted under a newer mode
	// or group assignment. Older clients may omit the expectation fields.
	if req.ExpectedMode != "" && (!validBroadcastMode(req.ExpectedMode) ||
		req.ExpectedMode != state.Mode || (state.Mode == broadcastModeGroup && req.ExpectedGroupID != state.Assignments[sourceID])) {
		http.Error(w, "broadcast mode or group changed; input not forwarded", http.StatusConflict)
		return
	}
	if state.Mode == broadcastModeNone {
		writeJSON(w, http.StatusOK, map[string]any{"delivered": 0})
		return
	}

	// Split trees belong to the controlling browser. Never expand its explicit
	// peer snapshot to All or a named group, even for old clients.
	var splitTargets map[string]bool
	if state.Mode == broadcastModeSplit {
		if s.Config.SharedServerEnabled || req.ExpectedMode != broadcastModeSplit || len(req.SplitTargetIDs) == 0 || len(req.SplitTargetIDs) > 128 {
			http.Error(w, "explicit split peers required", http.StatusBadRequest)
			return
		}
		splitTargets = make(map[string]bool, len(req.SplitTargetIDs))
		for _, id := range req.SplitTargetIDs {
			if id == "" || id != strings.TrimSpace(id) || id == sourceID || splitTargets[id] {
				http.Error(w, "invalid split peer", http.StatusBadRequest)
				return
			}
			meta, ok := s.Sessions.Metadata(id)
			if !ok || meta.Status != "running" {
				http.Error(w, "split peer no longer running; input not forwarded", http.StatusConflict)
				return
			}
			splitTargets[id] = true
		}
	} else if len(req.SplitTargetIDs) != 0 {
		http.Error(w, "split peers outside split mode", http.StatusConflict)
		return
	}

	sourceGroup := ""
	if state.Mode == broadcastModeGroup {
		group, assigned := broadcastGroupForSession(state, sourceID)
		sourceGroup = group.ID
		if !assigned {
			writeJSON(w, http.StatusOK, map[string]any{"delivered": 0})
			return
		}
	}

	delivered := 0
	failed := make([]string, 0)
	for _, meta := range s.Sessions.List() {
		if meta.ID == sourceID || meta.Status != "running" {
			continue
		}
		if state.Mode == broadcastModeSplit && !splitTargets[meta.ID] {
			continue
		}
		if state.Mode == broadcastModeGroup && state.Assignments[meta.ID] != sourceGroup {
			continue
		}
		if err := s.Sessions.Input(meta.ID, []byte(req.Data)); err != nil {
			failed = append(failed, meta.ID)
			continue
		}
		delivered++
	}
	writeJSON(w, http.StatusOK, map[string]any{"delivered": delivered, "failed": failed})
}

var errBroadcastGroupNotFound = broadcastStateError("broadcast group not found")

type broadcastStateError string

func (e broadcastStateError) Error() string { return string(e) }

func broadcastGroupForSession(state broadcastState, sessionID string) (broadcastGroup, bool) {
	groupID := state.Assignments[sessionID]
	if groupID == "" {
		return broadcastGroup{}, false
	}
	for _, group := range state.Groups {
		if group.ID == groupID {
			return group, true
		}
	}
	return broadcastGroup{}, false
}

func broadcastLiveSessions(items []session.Metadata) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, meta := range items {
		out[meta.ID] = meta.Status == "running"
	}
	return out
}
