//go:build linux && executor_smoke

package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
)

var executorSmokeSessionItem = regexp.MustCompile(`^/api/sessions/[0-9a-f]{24}(/ws)?$`)

// ExecutorSmokeHandler exercises the real Shared Server auth and task/session
// handlers on a deliberately narrow, test-only HTTPS surface. It does not
// register portal callbacks, schedules, agents, or other background loops.
func (s *Server) ExecutorSmokeHandler() http.Handler {
	deny := func(w http.ResponseWriter) {
		http.Error(w, "route disabled in executor smoke", http.StatusForbidden)
	}
	gate := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/health":
			s.health(w, r)
		case r.URL.RawQuery != "":
			deny(w)
		case r.Method == http.MethodGet && r.URL.Path == "/api/tasks":
			s.tasks(w, r)
		case r.Method == http.MethodGet && executorSmokeSessionItem.MatchString(r.URL.Path):
			s.sessionItem(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/api/sessions":
			defer r.Body.Close()
			var req struct {
				Kind string `json:"kind"`
				TaskID int `json:"task_id"`
			}
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF ||
				!((req.Kind == "task" && req.TaskID > 0) || (req.Kind == "terminal" && req.TaskID == 0)) {
				deny(w)
				return
			}
			body, _ := json.Marshal(req)
			r.Body = io.NopCloser(bytes.NewReader(body))
			s.sessionsRoot(w, r)
		default:
			deny(w)
		}
	})
	return securityHeaders(s.sharedAuth(s.sharedAuthorize(s.sameOriginMutations(gate))), true)
}
