package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	gitJobOutputLimit = 2 << 20
	maxGitJobs = 100
)

type gitJob struct {
	mu sync.Mutex

	ID         string
	RepoID     string
	Action     string
	Command    string
	State      string
	Output     string
	lineStart  int  // start of the in-flight progress row in Output
	rewriteRow bool // a CR rewinds the cursor; defer replacement for CRLF
	Error      string
	Truncated  bool
	StartedAt  time.Time
	FinishedAt time.Time
	Result     map[string]any

	cancel context.CancelFunc
}

func newGitJobID() string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("git-%d", time.Now().UnixNano())
}

func (j *gitJob) appendOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	// Git writes progress frames as "stage: 25%\rstage: 26%\r".
	// Keep one mutable row rather than appending every intermediate frame.
	// A CR followed by LF is an ordinary Windows line ending and must not
	// erase the finished row, even if both bytes arrive in separate writes.
	for len(data) > 0 {
		separator := bytes.IndexAny(data, "\r\n")
		part := data
		if separator >= 0 {
			part = data[:separator]
		}
		if len(part) > 0 {
			if j.rewriteRow {
				j.Output = j.Output[:j.lineStart]
				j.rewriteRow = false
			}
			remaining := gitJobOutputLimit - len(j.Output)
			if remaining < len(part) {
				j.Truncated = true
				if remaining > 0 {
					part = part[:remaining]
				} else {
					part = nil
				}
			}
			j.Output += string(part)
		}
		if separator < 0 {
			break
		}
		switch data[separator] {
		case '\r':
			j.rewriteRow = true
		case '\n':
			// If the previous byte was CR, retain the row and commit it.
			j.rewriteRow = false
			if len(j.Output) < gitJobOutputLimit {
				j.Output += "\n"
			} else {
				j.Truncated = true
			}
			j.lineStart = len(j.Output)
		}
		data = data[separator+1:]
	}
}

func (j *gitJob) snapshot() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	payload := map[string]any{
		"id":         j.ID,
		"repo_id":    j.RepoID,
		"action":     j.Action,
		"command":    j.Command,
		"state":      j.State,
		"output":     j.Output,
		"truncated":  j.Truncated,
		"started_at": j.StartedAt.UTC().Format(time.RFC3339Nano),
	}
	if !j.FinishedAt.IsZero() {
		payload["finished_at"] = j.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	if j.Error != "" {
		payload["error"] = j.Error
	}
	for key, value := range j.Result {
		payload[key] = value
	}
	return payload
}

type gitJobWriter struct{ job *gitJob }

func (w gitJobWriter) Write(p []byte) (int, error) {
	w.job.appendOutput(p)
	return len(p), nil
}

func (s *Server) registerGitJob(job *gitJob) {
	s.gitJobsMu.Lock()
	if s.gitJobs == nil {
		s.gitJobs = map[string]*gitJob{}
	}
	s.gitJobs[job.ID] = job
	if len(s.gitJobs) > maxGitJobs {
		type candidate struct{ id string; started time.Time }
		removable := make([]candidate, 0, len(s.gitJobs))
		for id, existing := range s.gitJobs {
			if existing == nil || id == job.ID { continue }
			existing.mu.Lock()
			state, started := existing.State, existing.StartedAt
			existing.mu.Unlock()
			if state != "running" { removable = append(removable, candidate{id:id,started:started}) }
		}
		sort.Slice(removable, func(i,j int) bool { return removable[i].started.Before(removable[j].started) })
		for len(s.gitJobs) > maxGitJobs && len(removable) > 0 {
			delete(s.gitJobs, removable[0].id)
			removable = removable[1:]
		}
	}
	s.gitJobsMu.Unlock()
}

func (s *Server) listGitJobs() []map[string]any {
	s.gitJobsMu.Lock()
	jobs := make([]*gitJob, 0, len(s.gitJobs))
	for _, job := range s.gitJobs { if job != nil { jobs = append(jobs, job) } }
	s.gitJobsMu.Unlock()
	sort.Slice(jobs, func(i,j int) bool {
		jobs[i].mu.Lock(); left := jobs[i].StartedAt; jobs[i].mu.Unlock()
		jobs[j].mu.Lock(); right := jobs[j].StartedAt; jobs[j].mu.Unlock()
		return left.After(right)
	})
	out := make([]map[string]any, 0, len(jobs))
	for _, job := range jobs { out = append(out, job.snapshot()) }
	return out
}

func (s *Server) findGitJob(id string) (*gitJob, bool) {
	s.gitJobsMu.Lock()
	defer s.gitJobsMu.Unlock()
	job, ok := s.gitJobs[id]
	return job, ok
}

func gitAsyncActionAllowed(action string) bool {
	switch strings.TrimSpace(action) {
	case "fetch", "pull", "push", "merge", "delete_remote_branch", "submodule_init", "submodule_update", "submodule_checkout_expected", "submodule_update_recursive", "submodule_sync":
		return true
	default:
		return false
	}
}

func gitAsyncArgs(action string, args []string) []string {
	out := append([]string(nil), args...)
	switch action {
	case "fetch", "pull", "push":
		for _, arg := range out {
			if arg == "--progress" || arg == "--no-progress" {
				return out
			}
		}
		if len(out) > 0 {
			out = append(out[:1], append([]string{"--progress"}, out[1:]...)...)
		}
	}
	return out
}

func gitCommandDisplay(args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "git")
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\r\n'\"\\$\x60") {
			parts = append(parts, quoteGitDisplayArg(arg))
		} else {
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}

func quoteGitDisplayArg(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func (s *Server) startGitCommandJob(repo gitRepository, action string, args []string, timeout time.Duration, afterFinish ...func()) (*gitJob, error) {
	if !gitAsyncActionAllowed(action) {
		return nil, fmt.Errorf("Git action %s does not support background jobs", action)
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	job := &gitJob{
		ID: newGitJobID(), RepoID: repo.ID, Action: action,
		Command: gitCommandDisplay(args), State: "running",
		StartedAt: time.Now(), cancel: cancel,
	}
	s.registerGitJob(job)
	go func() {
		if len(afterFinish) > 0 && afterFinish[0] != nil {
			defer afterFinish[0]()
		}
		s.runGitCommandJob(ctx, repo, job, gitAsyncArgs(action, args))
	}()
	return job, nil
}

func (s *Server) runGitCommandJob(ctx context.Context, repo gitRepository, job *gitJob, args []string) {
	defer job.cancel()
	command := exec.Command("git", args...)
	command.Dir = repo.Root
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "LC_ALL=C")
	prepareGitJobProcess(command)
	writer := gitJobWriter{job: job}
	command.Stdout = writer
	command.Stderr = writer

	if err := command.Start(); err != nil {
		job.mu.Lock()
		job.State = "failed"
		job.Error = err.Error()
		job.FinishedAt = time.Now()
		job.Result = map[string]any{"ok": false, "failure_code": classifyGitFailure(job.Action, job.Output, err.Error())}
		job.mu.Unlock()
		return
	}

	wait := make(chan error, 1)
	go func() { wait <- command.Wait() }()

	var err error
	select {
	case err = <-wait:
	case <-ctx.Done():
		terminateGitJobProcess(command)
		select {
		case err = <-wait:
		case <-time.After(4 * time.Second):
			killGitJobProcess(command)
			err = <-wait
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("git operation timed out")
		} else {
			err = fmt.Errorf("git operation canceled")
		}
	}

	job.mu.Lock()
	output := strings.TrimSpace(job.Output)
	truncated := job.Truncated
	job.mu.Unlock()

	repoCtx := withGitRepository(context.Background(), repo)
	job.mu.Lock()
	defer job.mu.Unlock()
	job.FinishedAt = time.Now()
	if err == nil {
		job.State = "success"
		job.Result = map[string]any{"ok": true, "action": job.Action}
		return
	}
	if strings.Contains(err.Error(), "canceled") {
		job.State = "canceled"
		job.Error = "git operation canceled"
		job.Result = map[string]any{"ok": false, "action": job.Action, "failure_code": "canceled"}
		return
	}
	job.State = "failed"
	job.Error = err.Error()
	payload := s.gitFailurePayload(repoCtx, job.Action, output, err.Error(), truncated)
	delete(payload, "output")
	delete(payload, "truncated")
	job.Result = payload
}

func (s *Server) gitJobsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusOK, map[string]any{"jobs": s.listGitJobs()})
		return
	}
	job, ok := s.findGitJob(id)
	if !ok {
		http.Error(w, "Git job not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, job.snapshot())
}

func (s *Server) gitJobsControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Action) != "cancel" {
		http.Error(w, "unsupported Git job control action", http.StatusBadRequest)
		return
	}
	job, ok := s.findGitJob(strings.TrimSpace(req.ID))
	if !ok {
		http.Error(w, "Git job not found", http.StatusNotFound)
		return
	}
	job.mu.Lock()
	if job.State != "running" {
		state := job.State
		job.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": job.ID, "state": state})
		return
	}
	cancel := job.cancel
	job.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "id": job.ID, "state": "canceling"})
}
