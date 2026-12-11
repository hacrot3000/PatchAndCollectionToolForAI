package agentchat

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// Private sidecar under the canonical Agent Store lock. Raw console and
// unsubmitted notes must never be copied into Session/History, exported in
// shared conversations, or used in automatic provider feedback.
const maxCommandRequestJournalBytes = 48 << 20
// Reserve a full bounded request slot before the first execution. Do not
// evict unresolved receipts to make room for a new request.
const maxCommandRequestJournals = 12

type CommandRequestJournal struct {
	ArgumentsSHA256 string `json:"arguments_sha256"`
	Ledger commandrequest.Ledger `json:"ledger"`
	SealedResult json.RawMessage `json:"sealed_result,omitempty"`
}

func (s *Store) legacyCommandRequestPath(id,callID string)string{
	return filepath.Join(s.dir,"command-request-"+BodyDigest([]byte(id+"\x00"+callID))+".json")
}

func (s *Store) commandRequestPath(id,callID string) string {
	return filepath.Join(s.dir,id+".cer."+BodyDigest([]byte(id+"\x00"+callID))+".json")
}

// Verify the unique current pending call against the canonical transcript,
// not a caller-supplied proposal. The server adapter still must enforce
// authenticated identity, workspace generation and live executor permissions.
func (s *Store) commandRequestSessionLocked(id,owner,callID string)(Session,commandrequest.Request,string,error){
	var req commandrequest.Request
	x,err:=s.readLocked(id)
	if err!=nil{return x,req,"",err}
	if x.Owner!=owner||!s.matchesProject(x)||x.Archived||x.Status!="waiting_tool"||x.ProviderRun==nil||x.ProviderRun.Phase!="completed"{
		return x,req,"",ErrNotFound
	}
	var call *ToolCallRecord
	for i:=range x.ToolCalls {
		c:=&x.ToolCalls[i]
		if c.CallID==callID {
			if call!=nil{return x,req,"",ErrInvalidSession}
			call=c
		}
	}
	if call==nil||call.Name!=commandrequest.ToolName||call.Status!="pending"||call.Result!=""||call.FeedbackSent||call.FeedbackStatus!=""||call.AgentRunID!=""{
		return x,req,"",ErrInvalidSession
	}
	if len(x.History)==0{return x,req,"",ErrInvalidSession}
	source:=x.History[len(x.History)-1]
	if source.Type!="function_call"||source.CallID!=callID||source.Name!=commandrequest.ToolName||BodyDigest([]byte(source.Arguments))!=call.ArgumentsSHA256{
		return x,req,"",ErrInvalidSession
	}
	if !ValidCommandRequestRecord(*call,x.History){return x,req,"",ErrInvalidSession}
	if call.TextFallback{
		if len(x.History)<2{return x,req,"",ErrInvalidSession}
		p,_,e:=commandrequest.ParseText(x.History[len(x.History)-2].Content)
		if e!=nil||p.ID!=x.ProjectID{return x,req,"",ErrInvalidSession}
	}
	req,err=commandrequest.Parse(source.Arguments)
	return x,req,call.ArgumentsSHA256,err
}

func commandRequestJournalValid(j CommandRequestJournal,x Session,req commandrequest.Request,digest,callID string)bool{
	l:=j.Ledger
	if j.ArgumentsSHA256!=digest||l.Revision==0||l.Title!=req.Title||l.Reason!=req.Reason||len(l.Entries)!=len(req.Blocks){return false}
	for i,e:=range l.Entries {
		if e.Original!=req.Blocks[i]||e.Block.ID!=e.Original.ID||e.Block.Target!=e.Original.Target||e.Block.Validate()!=nil||
			e.Scope.Validate()!=nil||e.Scope.Owner!=x.Owner||e.Scope.Workspace!=x.Workspace||e.Scope.ProjectID!=x.ProjectID||e.Scope.SessionID!=x.ID||e.Scope.CallID!=callID||e.Scope.RunID!=""||e.Scope.AttemptID!=""||e.Scope.SnapshotID!=""{return false}
		if i>0&&e.Scope.Generation!=l.Entries[0].Scope.Generation{return false}
		if e.Archive!=nil&&e.Archive.Validate()!=nil{return false}
		switch e.Status {
		case commandrequest.Pending,commandrequest.Rejected:
			if e.ApprovalDigest!=""||!e.StartedAt.IsZero(){return false}
		case commandrequest.Running,commandrequest.Success,commandrequest.Failed,commandrequest.Cancelled,commandrequest.Unknown,commandrequest.NotStarted:
			d,err:=commandrequest.ApprovalDigest(e.Scope,e.Block)
			if err!=nil||d!=e.ApprovalDigest||e.StartedAt.IsZero(){return false}
		default:return false
		}
	}
	if l.SubmissionDigest==""{return len(j.SealedResult)==0}
	if len(j.SealedResult)==0||BodyDigest(j.SealedResult)!=l.SubmissionDigest{return false}
	var p commandrequest.Submission
	if json.Unmarshal(j.SealedResult,&p)!=nil||!commandrequest.ValidSubmission(req,p){return false}
	preview,err:=l.Preview(p.UserNote);if err!=nil{return false}
	b,_,err:=commandrequest.SubmissionBytes(preview)
	return err==nil&&string(b)==string(j.SealedResult)
}

func(s *Store) commandRequestCapacityLocked()error{
	entries,err:=os.ReadDir(s.dir);if err!=nil{return err}
	count:=0
	for _,e:=range entries{
		if strings.Contains(e.Name(),".cer.")&&strings.HasSuffix(e.Name(),".json"){
			// A completed canonical admission is the durable copy of the
			// exact outbound bytes. Recover a sidecar left by a crash between
			// canonical admission and private cleanup. Never evict pending,
			// unknown or unmatched evidence merely to make quota available.
			if s.reclaimAdmittedCommandRequestLocked(e.Name()){continue}
			count++
		}
	}
	if count>=maxCommandRequestJournals{return errors.New("private command request quota reached; delete resolved conversations before new requests")}
	return nil
}

func(s *Store) reclaimAdmittedCommandRequestLocked(name string)bool{
	id,hash,ok:=strings.Cut(strings.TrimSuffix(name,".json"),".cer.")
	if !ok||!validID(id)||len(hash)!=64{return false}
	x,err:=s.readLocked(id)
	if err!=nil||!s.matchesProject(x){return false}
	for _,call:=range x.ToolCalls{
		if call.Name!=commandrequest.ToolName||call.Status!="done"||
			!ValidCommandRequestRecord(call,x.History)||filepath.Base(s.commandRequestPath(id,call.CallID))!=name{continue}
		j,err:=s.readCommandRequestLocked(id,call.CallID)
		if err!=nil||j.Ledger.SubmissionDigest==""||j.ArgumentsSHA256!=call.ArgumentsSHA256||
			BodyDigest(j.SealedResult)!=j.Ledger.SubmissionDigest||string(j.SealedResult)!=call.Result{return false}
		// Revalidate every binding against the original proposal before
		// removing private raw console or persisted masking literals.
		for _,h:=range x.History{
			if h.Type!="function_call"||h.CallID!=call.CallID{continue}
			req,err:=commandrequest.Parse(h.Arguments)
			if err!=nil||!commandRequestJournalValid(j,x,req,call.ArgumentsSHA256,call.CallID){return false}
			if err=s.syncDirectory();err!=nil{return false}
			if err=os.Remove(s.commandRequestPath(id,call.CallID));err!=nil{return false}
			// Cleanup is optional; a failed directory sync can leave the
			// already-admitted private copy after a crash, never a replay.
			_ = s.syncDirectory()
			return true
		}
	}
	return false
}

func(s *Store) readCommandRequestLocked(id,callID string)(CommandRequestJournal,error){
	var j CommandRequestJournal
	p:=s.commandRequestPath(id,callID)
	info,err:=os.Lstat(p)
	if err!=nil{return j,err}
	if !info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()>maxCommandRequestJournalBytes{return j,ErrInvalidSession}
	f,err:=os.Open(p)
	if err!=nil{return j,err}
	defer f.Close()
	d:=json.NewDecoder(io.LimitReader(f,maxCommandRequestJournalBytes+1))
	d.DisallowUnknownFields()
	if err=d.Decode(&j);err!=nil{return j,err}
	var extra any
	if d.Decode(&extra)!=io.EOF{return j,ErrInvalidSession}
	return j,nil
}

func(s *Store) writeCommandRequestLocked(id,callID string,j CommandRequestJournal)error{
	raw,err:=json.Marshal(j)
	if err!=nil{return err}
	if len(raw)>maxCommandRequestJournalBytes{return ErrSessionSizeLimit}
	f,err:=os.CreateTemp(s.dir,".command-request-*")
	if err!=nil{return err}
	defer os.Remove(f.Name())
	defer f.Close()
	if err=f.Chmod(0600);err!=nil{return err}
	if _,err=f.Write(raw);err!=nil{return err}
	if err=f.Sync();err!=nil{return err}
	if err=f.Close();err!=nil{return err}
	if err=os.Rename(f.Name(),s.commandRequestPath(id,callID));err!=nil{return err}
	if err=s.syncDirectory();err!=nil{return ErrJournalDurabilityUnknown}
	return nil
}

// InitCommandRequest is idempotent only for the same canonical pending
// proposal. Never replace a preexisting sidecar (even a corrupt one).
func(s *Store) InitCommandRequest(id,owner,callID string,scopes []commandrequest.Scope)(CommandRequestJournal,error){
	var out CommandRequestJournal
	err:=s.withLock(func()error{
		x,req,digest,err:=s.commandRequestSessionLocked(id,owner,callID)
		if err!=nil{return err}
		j,err:=s.readCommandRequestLocked(id,callID)
		if err==nil{
			if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
			out=j
			return nil
		}
		if !errors.Is(err,os.ErrNotExist){return err}
		// A previous build may have created an owner-approved journal using
		// the old hash-only path. Never initialize a second execution ledger.
		legacy:=s.legacyCommandRequestPath(id,callID)
		if _,legacyErr:=os.Lstat(legacy);legacyErr==nil{
			if err=os.Rename(legacy,s.commandRequestPath(id,callID));err!=nil{return err}
			if err=s.syncDirectory();err!=nil{return ErrJournalDurabilityUnknown}
			j,err=s.readCommandRequestLocked(id,callID)
			if err!=nil{return err}
			if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
			out=j;return nil
		}else if !errors.Is(legacyErr,os.ErrNotExist){return legacyErr}
		if err=s.commandRequestCapacityLocked();err!=nil{return err}
		l,err:=commandrequest.NewLedger(req,scopes)
		if err!=nil{return err}
		j=CommandRequestJournal{ArgumentsSHA256:digest,Ledger:*l}
		if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
		if err=s.writeCommandRequestLocked(id,callID,j);err!=nil{return err}
		out=j;return nil
	})
	return out,err
}

func(s *Store) ReadCommandRequest(id,owner,callID string)(CommandRequestJournal,error){
	var out CommandRequestJournal
	err:=s.withLock(func()error{
		x,req,digest,err:=s.commandRequestSessionLocked(id,owner,callID)
		if err!=nil{return err}
		j,err:=s.readCommandRequestLocked(id,callID)
		if err!=nil{return err}
		if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
		out=j;return nil
	})
	return out,err
}

// MutateCommandRequest serializes the trusted server-side ledger transition
// using the existing cross-process Store lock. The callback must be a pure
// bounded transition: NEVER launch a process or contact a provider here.
// On any error (including durability unknown), the caller must not spawn or
// send. A sealed result is retained verbatim for later canonical admission.
func(s *Store) MutateCommandRequest(id,owner,callID string,expected uint64,mutate func(*commandrequest.Ledger)([]byte,error))(CommandRequestJournal,error){
	var out CommandRequestJournal
	err:=s.withLock(func()error{
		x,req,digest,err:=s.commandRequestSessionLocked(id,owner,callID)
		if err!=nil{return err}
		j,err:=s.readCommandRequestLocked(id,callID)
		if err!=nil{return err}
		if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
		if j.Ledger.Revision!=expected||j.Ledger.SubmissionDigest!=""{return ErrStaleRevision}
		scopes:=make([]commandrequest.Scope,len(j.Ledger.Entries))
		for i,e:=range j.Ledger.Entries{scopes[i]=e.Scope}
		payload,err:=mutate(&j.Ledger)
		if err!=nil{return err}
		if j.Ledger.Revision!=expected+1||len(scopes)!=len(j.Ledger.Entries){return ErrInvalidSession}
		for i,e:=range j.Ledger.Entries{if e.Scope!=scopes[i]{return ErrInvalidSession}}
		if len(payload)>0{j.SealedResult=append(json.RawMessage(nil),payload...)}
		if !commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
		if err=s.writeCommandRequestLocked(id,callID,j);err!=nil{return err}
		out=j;return nil
	})
	return out,err
}


// AdmitCommandRequestResult copies only the exact owner-sealed result into
// canonical history admission. The caller must hold the conversation turn
// lease, recheck live owner/project/workspace and explicit external sharing
// confirmation. It must not call provider egress when this transaction fails.
// Retrying this method cannot spawn any shell or mutate the private receipt.
func(s *Store) AdmitCommandRequestResult(id,owner,callID,submissionDigest string,expectedSessionRevision uint64)(Session,error){
	var saved Session
	err:=s.withLock(func()error{
		x,req,digest,err:=s.commandRequestSessionLocked(id,owner,callID)
		if err!=nil{return err}
		if x.Revision!=expectedSessionRevision{return ErrStaleRevision}
		j,err:=s.readCommandRequestLocked(id,callID)
		if err!=nil{return err}
		if submissionDigest==""||j.Ledger.SubmissionDigest!=submissionDigest||
			!commandRequestJournalValid(j,x,req,digest,callID){return ErrInvalidSession}
		// Flush a prior ambiguous sidecar directory rename before admitting
		// the exact result. Never infer permission from browser result text.
		if err=s.syncDirectory();err!=nil{return err}
		for i:=range x.ToolCalls{
			if x.ToolCalls[i].CallID!=callID{continue}
			x.ToolCalls[i].Status="done"
			x.ToolCalls[i].Result=string(j.SealedResult)
			if !ValidCommandRequestRecord(x.ToolCalls[i],x.History){return ErrInvalidSession}
			x.AppendEvent("command_result_reviewed","waiting_tool",callID,"explicit_send")
			saved,err=s.saveSessionLocked(x,x.Revision)
			if err!=nil{return err}
			// At this point the canonical journal owns the exact sealed
			// result; provider reconciliation uses that copy, not raw output.
			// Best-effort cleanup must not turn a successful CAS into a
			// failed admission. Quota recovery handles crash leftovers.
			s.reclaimAdmittedCommandRequestLocked(filepath.Base(s.commandRequestPath(id,callID)))
			return nil
		}
		return ErrInvalidSession
	})
	return saved,err
}
