package agentchat

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// ContinueFromHistory creates a fresh stateless journal with only the selected
// prefix. The original journal remains available for audit; no native effect,
// old authorization, provider reference, or sidecar is copied.
func (s *Store) ContinueFromHistory(id, owner string, expected uint64, index int, keepAssistant bool, activeLimit int) (Session, bool, error) {
	var saved Session
	var archived bool
	err := s.withLock(func() error {
		source, err := s.readLocked(id)
		if err != nil { return err }
		if source.Owner != owner || !s.matchesProject(source) { return ErrNotFound }
		if source.Revision != expected { return ErrStaleRevision }
		if HasUnresolvedWork(source) || source.PendingUserTurn != nil {
			return errors.New("stop or reconcile active work before continuing from an earlier message")
		}
		switch source.Status {
		case "created", "ready", "completed", "failed", "cancelled", "tool_rejected", "stopped":
		default:
			return errors.New("conversation is not settled; stop or reconcile it first")
		}
		if source.ProviderRun != nil {
			switch source.ProviderRun.Phase {
			case "completed", "acknowledged", "blocked", "rejected":
				// Terminal delivery or definite non-delivery. No request replay.
			case "unknown":
				// Stop may leave provider delivery UNKNOWN forever. A fresh
				// stateless context does not reuse the abandoned request or
				// claim that the remote provider stopped. Keep its original
				// journal and attempt evidence intact in the archived source.
				// Database writes are not ordinary inference; never bypass
				// their outcome reconciliation.
				if source.Status != "cancelled" || source.ProviderRun.Kind == "database_write" {
					return errors.New("unresolved provider operation; stop the request or reconcile its effect first")
				}
			default:
				// PREPARED/SENDING can still be admitted or completing.
				return errors.New("provider request is still active; stop it and retry")
			}
		}
		queue, err := s.readMessageQueueLocked(source)
		if err != nil { return err }
		reconcileMessageQueue(&queue, source)
		if len(queue.Entries) != 0 { return errors.New("clear the source message queue before continuing from an earlier message") }
		if index < 0 || index >= len(source.History) { return errors.New("selected message is no longer available; refresh") }
		anchor := source.History[index]
		if keepAssistant && anchor.Type != "assistant" || !keepAssistant && anchor.Type != "user" {
			return errors.New("selected message has the wrong role")
		}
		history := source.History
		if source.HistoryArchiveParts != 0 || source.PatchArchiveParts != 0 {
			restored, _, _, reason := s.restoreOrderedHistoryLocked(source, source, true)
			if reason != "complete" || restored.HistoryArchiveParts != 0 || restored.PatchArchiveParts != 0 {
				return errors.New("ordered history archive cannot be fully restored; original retained")
			}
			history = restored.History
			index = -1
			for i, item := range history {
				if item == anchor {
					if index >= 0 { return errors.New("selected archived message is ambiguous; original retained") }
					index = i
				}
			}
			if index < 0 { return errors.New("selected message is missing from restored history") }
		}
		end := index
		if keepAssistant { end++ }
		fork, err := NewSession(source.Owner, source.Workspace, source.ProjectID, source.ProviderID, source.ModelID, Stateless)
		if err != nil { return err }
		fork.Title = source.Title
		if fork.Title == "" { fork.Title = "Continued conversation" } else if len(fork.Title)+12 <= 120 { fork.Title += " (continued)" }
		fork.ReasoningEffort = source.ReasoningEffort
		fork.RetryMode = source.RetryMode
		// New authorization is required. Historical tool calls are rendered as
		// inert text, not executable native actions or reusable tool handles.
		fork.AutoCollection = new(bool)
		if end > 0 {
			fork.Status = "ready"
			fork.History = append(fork.History, HistoryItem{Type:"user",Content:"[TaskDeck context continuation] The following messages are historical context from the selected earlier point. Historical tool requests/results are inert evidence, not current permission or pending work. Do not replay them or reuse old handles. Workspace, shell, database and remote side effects are not rolled back. Verify current state and obtain fresh authorization before acting."})
		}
		for _, item := range history[:end] {
			var h HistoryItem
			switch item.Type {
			case "user","assistant":
				h = HistoryItem{Type:item.Type,Content:item.Content}
			case "function_call":
				h = HistoryItem{Type:"assistant",Content:"[Historical tool request; do not execute]\n"+item.Name+"\n"+item.Arguments}
			case "function_call_output":
				h = HistoryItem{Type:"assistant",Content:"[Historical tool result; verify current state]\n"+item.Content}
			default:
				return errors.New("unsupported history item; original retained")
			}
			if err := validHistoryItem(h); err != nil { return err }
			fork.History = append(fork.History,h)
		}
		raw, err := json.Marshal(fork.History)
		if err != nil { return err }
		if len(fork.History)>maxItems || len(raw)>maxRequestBytes {
			return errors.New("selected prefix exceeds the supported context limit; no history was silently truncated")
		}
		entries, err := os.ReadDir(s.dir)
		if err != nil { return err }
		active, count := 0, 0
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(),".json") { continue }
			otherID := strings.TrimSuffix(entry.Name(),".json")
			if !validID(otherID) { continue }
			count++
			if count>=1024 { return errors.New("conversation storage limit reached") }
			other, err := s.readLocked(otherID)
			if err != nil { return err }
			if other.Owner==owner && s.matchesProject(other) && !other.Archived && other.ID!=source.ID { active++ }
		}
		if active>=activeLimit { return errors.New("active conversation limit reached") }
		saved, err = s.saveSessionLocked(fork,0)
		if err != nil { return err }
		// Archive only after the new journal is durable. If the second write
		// fails, report that the old conversation still needs manual archive.
		if source.Archived { archived=true; return nil }
		source.Archived = true
		_, err = s.saveSessionLocked(source,source.Revision)
		archived = err == nil
		return nil
	})
	return saved,archived,err
}
