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
func (s *Store) ContinueFromHistory(id, owner string, expected uint64, index int, keepAssistant bool, activeLimit int, allowPartialArchive ...bool) (Session, bool, error) {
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
				if (source.Status != "cancelled" && !(source.Status=="failed" && source.ProviderRun.Kind=="message")) || source.ProviderRun.Kind == "database_write" {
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
		partialReason := ""
		if source.HistoryArchiveParts != 0 || source.PatchArchiveParts != 0 {
			restored, _, _, reason := s.restoreOrderedHistoryBoundedLocked(source, source, true, 16384, 64<<20, &index)
			if reason != "complete" || restored.HistoryArchiveParts != 0 || restored.PatchArchiveParts != 0 {
				if reason=="complete"{reason="archive_incomplete"}
				if len(allowPartialArchive)!=1 || !allowPartialArchive[0] {
					return errors.New("ordered history archive cannot be fully restored: "+reason+"; original retained")
				}
				// Explicit owner opt-in: only the verified reconstruction plus
				// retained canonical rows. Never guess legacy archive ordering.
				partialReason=reason
			}
			history = restored.History
			if index<0 || index>=len(history) || history[index]!=anchor {
				return errors.New("selected message is missing from restored history")
			}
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
		if partialReason!="" {
			fork.History=append(fork.History,HistoryItem{Type:"assistant",Content:"[TaskDeck archive notice] Some older history could not be restored in verified chronological order ("+partialReason+"). The original conversation retains that history. This continuation contains only verified available messages up to the selected point."})
		}
		names:=make(map[string]string)
		for _, item := range history[:end] {
			if item.Type=="function_call"{names[item.CallID]=item.Name}
		}
		for _, item := range history[:end] {
			h,err:=continuationHistoryItem(item,names)
			if err != nil { return err }
			fork.History = append(fork.History,h)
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
		// Re-journal the selected prefix in the existing ordered archive format.
		// This is storage only: no summarization or provider context compaction.
		if err=s.archiveContinuationPrefixLocked(&fork);err!=nil{return err}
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


// archiveContinuationPrefixLocked stages exact inert historical messages for
// a new session, in small ordered segments. Preserve the leading context
// notice and original goal, and leave a recent active window. The normal
// provider archive restore policy remains unchanged.
func(s *Store) archiveContinuationPrefixLocked(x *Session)error{
 for {
  raw,err:=json.Marshal(x.History)
  if err!=nil{return err}
  if len(x.History)<=maxItems && len(raw)<=2<<20{return nil}
  // Keep the leading notice/goal and at least the final selected message.
  keep:=2
  if len(x.History)<=keep+1{return errors.New("selected context exceeds journal capacity")}
  // The archive decoder bounds PrefixCount to the normal journal size.
  end:=keep
  bytes:=0
  for end<len(x.History)-1 && end<keep+128{
   itemRaw,e:=json.Marshal(x.History[end]);if e!=nil{return e}
   if end>keep && bytes+len(itemRaw)>1<<20{break}
   bytes+=len(itemRaw);end++
  }
  items:=append([]HistoryItem(nil),x.History[keep:end]...)
  payload,e:=json.Marshal(items);if e!=nil{return e}
  positions:=make([]int,len(items))
  for i:=range positions{positions[i]=keep+i}
  zero:=uint64(0)
  rec:=historyArchiveSegment{Format:"taskdeck-agent-collection-history-v1",SessionID:x.ID,Sequence:x.HistoryArchiveParts+1,ItemCount:len(items),SHA256:BodyDigest(payload),Items:items,
   Order:&historyArchiveOrder{PrefixCount:end,Positions:positions,RetainedSHA256:collectionHistoryOrderDigest(x.History[:keep]),OtherParts:&zero}}
  rec.OrderSHA256=collectionArchiveOrderChecksum(rec)
  data,e:=json.Marshal(rec);if e!=nil{return e}
  if len(data)>4<<20{return errors.New("context continuation archive segment too large")}
  if e=s.writeContinuationArchiveLocked(x.ID,rec.Sequence,data);e!=nil{return e}
  next:=append([]HistoryItem(nil),x.History[:keep]...)
  x.History=append(next,x.History[end:]...)
  x.HistoryArchiveParts=rec.Sequence
  x.ArchivedHistoryItems+=uint64(len(items))
 }
}
func(s *Store) writeContinuationArchiveLocked(id string,sequence uint64,data []byte)error{
 f,e:=os.CreateTemp(s.dir,".agent-continuation-archive-*");if e!=nil{return e}
 defer os.Remove(f.Name())
 defer f.Close()
 if e=f.Chmod(0600);e!=nil{return e}
 if _,e=f.Write(data);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 return os.Rename(f.Name(),s.historyArchivePath(id,sequence))
}


// Copy display/provenance metadata without copying active request identities,
// old run bindings, or executable tool calls. Historical JSON stays byte
// exact. The original remains the authoritative execution ledger.
func continuationHistoryItem(item HistoryItem,names map[string]string)(HistoryItem,error){
 h:=item
 h.HistoricalContext=true
 h.OriginRunID=""
 h.ParentTurnID=""
 h.ExcludedPendingRunIDs=""
 h.UserRequestID=""
 h.CallID=""
 h.Name=""
 h.Arguments=""
 switch item.Type{
 case "user","assistant":
  // Already-continued conversations retain their local display metadata.
 case "function_call":
  h.Type="assistant"
  h.HistoricalToolName=item.Name
  h.Content="[Historical tool request; do not execute]\n"+item.Name+"\n"+item.Arguments
 case "function_call_output":
  h.Type="assistant"
  h.HistoricalToolName=names[item.CallID]
  h.Content="[Historical tool result; verify current state]\n"+item.Content
 default:return HistoryItem{},errors.New("unsupported history item; original retained")
 }
 return h,validHistoryItem(h)
}
