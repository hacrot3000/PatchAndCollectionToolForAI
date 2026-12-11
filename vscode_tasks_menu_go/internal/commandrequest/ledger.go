package commandrequest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
	"strings"
	"time"
)

// MaxSubmissionBytes matches the canonical Agent Chat per-history-item ceiling.
const MaxSubmissionBytes = (512 << 10) - 256 // leave space for text-only receipt envelope

type Status string

const (
	Pending Status = "pending"
	Running Status = "running"
	Success Status = "success"
	Failed Status = "failed"
	Rejected Status = "rejected"
	Cancelled Status = "cancelled"
	NotStarted Status = "not_started"
	Unknown Status = "unknown"
)

type Entry struct {
	Original Block `json:"original"`
	Block Block `json:"block"`
	Scope Scope `json:"scope"`
	Status Status `json:"status"`
	ApprovalDigest string `json:"approval_digest,omitempty"`
	StartedAt time.Time `json:"started_at"`
	EndedAt time.Time `json:"ended_at"`
	ExitCode *int `json:"exit_code,omitempty"`
	Console *ConsoleResult `json:"console,omitempty"`
	Archive *ConsoleArchive `json:"archive,omitempty"`
	ResultRedacted bool `json:"result_redacted,omitempty"`
	ResultOmitted bool `json:"result_omitted,omitempty"`
	Note string `json:"note,omitempty"`
	UnknownAcknowledged bool `json:"unknown_acknowledged,omitempty"`
	Diagnostic string `json:"diagnostic,omitempty"`
	ReviewedCapture *Capture `json:"reviewed_capture,omitempty"`
	Redactions []string `json:"redactions,omitempty"` // private literals; never provider or browser output
}

type Ledger struct {
	Title string `json:"title"`
	Reason string `json:"reason"`
	Entries []Entry `json:"entries"`
	Revision uint64 `json:"revision"`
	SubmissionDigest string `json:"submission_digest,omitempty"`
}

func sameRequest(a,b Scope) bool {
	a.TargetRevision=""
	b.TargetRevision=""
	a.TargetLabel=""
	b.TargetLabel=""
	return a==b
}

// NewLedger accepts only server-resolved scopes, one per block. Keep this
// ledger within the canonical owner/session journal, never in shared transcript
// state. All mutations require a live authorization check by the caller.
func NewLedger(r Request, scopes []Scope) (*Ledger,error) {
	if err:=r.Validate();err!=nil{return nil,err}
	if len(scopes)!=len(r.Blocks){return nil,errors.New("missing resolved target scopes")}
	l:=&Ledger{Title:r.Title,Reason:r.Reason,Revision:1}
	for i,b:=range r.Blocks {
		if err:=scopes[i].Validate();err!=nil{return nil,err}
		if !sameRequest(scopes[0],scopes[i]){return nil,errors.New("mixed request scope")}
		l.Entries=append(l.Entries,Entry{Original:b,Block:b,Scope:scopes[i],Status:Pending})
	}
	return l,nil
}

func (l *Ledger) entry(id string,live Scope,rev uint64)(*Entry,error){
	if l.Revision!=rev||l.SubmissionDigest!=""{return nil,errors.New("stale or submitted request")}
	for i:=range l.Entries {
		e:=&l.Entries[i]
		if e.Block.ID==id {
			if live!=e.Scope{return nil,errors.New("execution scope changed")}
			return e,nil
		}
	}
	return nil,errors.New("block not found")
}

// Edit changes only the pending script/capture/timeout, never its ID or target.
// Changing target requires a new proposal with a new resolved scope.
func(l *Ledger) Edit(id string,live Scope,rev uint64,b Block)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	if e.Status!=Pending||b.ID!=id||b.Target!=e.Block.Target{return errors.New("cannot edit this block or target")}
	if err=b.Validate();err!=nil{return err}
	e.Block=b;l.Revision++;return nil
}

// Begin consumes the one-shot approval and marks RUNNING. The exact resulting
// journal MUST be durably committed with revision CAS BEFORE launching a
// process. On persistence failure do not execute. Repeated Begin is rejected.
func(l *Ledger) Begin(id string,live Scope,rev uint64,reviewedDigest string,now time.Time)(Block,error){
	e,err:=l.entry(id,live,rev);if err!=nil{return Block{},err}
	if e.Status!=Pending{return Block{},errors.New("block is not pending")}
	for _,other:=range l.Entries {if other.Status==Running || other.Status==Unknown&&!other.UnknownAcknowledged{return Block{},errors.New("another block is active or unresolved")}}
	digest,err:=ApprovalDigest(live,e.Block)
	if err!=nil||reviewedDigest!=digest{return Block{},errors.New("reviewed script or scope changed")}
	e.ApprovalDigest=digest;e.Status=Running;e.StartedAt=now.UTC();l.Revision++
	return e.Block,nil
}

func(l *Ledger) Reject(id string,live Scope,rev uint64,note string,now time.Time)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	if e.Status!=Pending{return errors.New("only pending blocks can be rejected")}
	if note!=""&&!validText(note,MaxNoteBytes){return errors.New("invalid note")}
	e.Status=Rejected;e.Note=note;e.EndedAt=now.UTC();l.Revision++;return nil
}

// Finish is an executor-only transition; never accept a client-supplied exit
// status as evidence. An ambiguous remote timeout/disconnect is Unknown, not
// Failed or Cancelled. No result transition permits executing again.
func(l *Ledger) Finish(id string,live Scope,rev uint64,status Status,exit *int,console *ConsoleResult,now time.Time)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	if e.Status!=Running{return errors.New("block is not running")}
	switch status {
	case Success:
		if exit==nil||*exit!=0{return errors.New("success requires exit zero")}
	case Failed:
		if exit==nil||*exit==0{return errors.New("failure requires nonzero exit")}
	case Cancelled,Unknown,NotStarted:
		if exit!=nil{return errors.New("uncertain or cancelled execution cannot claim an exit status")}
	default:return errors.New("invalid terminal status")
	}
	if console!=nil {
		if len(console.Console)>2*MaxConsoleBytes||console.ReturnedLines<0||console.TotalLines<int64(console.ReturnedLines)||console.TotalBytes<0{return errors.New("invalid console result")}
		c:=*console;e.Console=&c
	}
	if exit!=nil {v:=*exit;e.ExitCode=&v}
	e.Status=status;e.EndedAt=now.UTC();l.Revision++;return nil
}

// FinishReceipt persists the private capture windows alongside the initial
// projection. Changing the outbound console later never grants execution.
func(l *Ledger) FinishReceipt(id string,live Scope,rev uint64,r ExecutionReceipt)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	if err=r.Archive.Validate();err!=nil{return err}
	projection,err:=r.Archive.Project(e.Block.Capture);if err!=nil{return err}
	if projection!=r.Console{return errors.New("receipt projection mismatch")}
	if err=l.Finish(id,live,rev,r.Status,r.ExitCode,&projection,r.EndedAt);err!=nil{return err}
	a:=r.Archive
	a.Head=append([]ConsoleLine(nil),a.Head...)
	a.Tail=append([]ConsoleLine(nil),a.Tail...)
	e.Archive=&a
	e.Diagnostic=r.Diagnostic
	return nil
}

// ReviewConsole derives output from the retained archive. Redaction is
// omission-only: selected literal strings are replaced by a fixed marker.
// No arbitrary synthetic output can be represented as executor evidence.
// A nil archive cannot be used to invent a new result.
func(l *Ledger) ReviewConsole(id string,live Scope,rev uint64,spec Capture,redact []string,omit bool,note string)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	switch e.Status{
	case Success,Failed,Cancelled,NotStarted,Unknown:
	default:return errors.New("block has no completed console")
	}
	if e.Archive==nil{return errors.New("console archive unavailable")}
	if note!=""&&!validText(note,MaxNoteBytes){return errors.New("invalid note")}
	if redact==nil{redact=e.Redactions}
	if len(redact)>64{return errors.New("too many redactions")}
	total:=0
	for _,v:=range redact{total+=len(v)}
	if total>16<<10{return errors.New("redaction rules exceed private budget")}
	p,err:=e.Archive.Project(spec);if err!=nil{return err}
	redacted:=false
	for _,literal:=range redact{
		if literal==""||len(literal)>4096||!utf8.ValidString(literal)||strings.ContainsAny(literal,"\x00\r\n"){return errors.New("invalid redaction")}
		if strings.Contains(p.Console,literal){
			p.Console=strings.ReplaceAll(p.Console,literal,"[REDACTED]")
			redacted=true
		}
		if len(p.Console)>2*MaxConsoleBytes{return errors.New("redacted console exceeds limit")}
	}
	e.Console=&p;e.ResultRedacted=redacted;e.ResultOmitted=omit;e.Note=note
	e.ReviewedCapture=&spec
	e.Redactions=append([]string(nil),redact...)
	l.Revision++;return nil
}

// Recover is for restart reconciliation only, not a retry path. Without an
// authoritative receipt a previously RUNNING process has unknown outcome.
func(l *Ledger) Recover(now time.Time)bool{
	changed:=false
	for i:=range l.Entries{
		e:=&l.Entries[i]
		if e.Status==Running{e.Status=Unknown;e.Diagnostic="orphaned_execution";e.EndedAt=now.UTC();changed=true}
	}
	if changed{l.Revision++}
	return changed
}

func(l *Ledger) AcknowledgeUnknown(id string,live Scope,rev uint64,note string)error{
	e,err:=l.entry(id,live,rev);if err!=nil{return err}
	if e.Status!=Unknown||!validText(note,MaxNoteBytes){return errors.New("unknown outcome requires explicit acknowledgment and note")}
	e.UnknownAcknowledged=true;e.Note=note;l.Revision++;return nil
}

type Result struct {
	ID string `json:"id"`
	Target Target `json:"target"`
	Status Status `json:"status"`
	ExecutedScript string `json:"executed_script,omitempty"`
	ReviewedScript string `json:"reviewed_script,omitempty"`
	StopOnError bool `json:"stop_on_error,omitempty"`
	ExitCode *int `json:"exit_code,omitempty"`
	DurationMS int64 `json:"duration_ms,omitempty"`
	Console *ConsoleResult `json:"capture,omitempty"`
	ConsoleRedacted bool `json:"console_redacted,omitempty"`
	ConsoleOmitted bool `json:"console_omitted,omitempty"`
	Note string `json:"note,omitempty"`
	Diagnostic string `json:"diagnostic,omitempty"`
}

type Submission struct {
	Status string `json:"status"`
	Results []Result `json:"results"`
	UserNote string `json:"user_note"`
}

// Preview prepares the exact outbound projection. A future egress adapter can
// redact local console data before hashing this projection. Do not serialize
// Ledger/Scope to the provider: they contain private server identity metadata.
func(l *Ledger) Preview(note string)(Submission,error){
	p:=Submission{Status:"completed",UserNote:note}
	if note!=""&&!validText(note,MaxNoteBytes){return p,errors.New("invalid note")}
	for _,e:=range l.Entries {
		switch e.Status {
		case Success,Failed,Rejected,Cancelled,NotStarted:
		case Unknown:
			if !e.UnknownAcknowledged{return p,errors.New("unknown execution must be reconciled or acknowledged")}
		default:return p,errors.New("request has unresolved blocks")
		}
		r:=Result{ID:e.Block.ID,Target:e.Block.Target,Status:e.Status,Note:e.Note,Diagnostic:e.Diagnostic,StopOnError:e.Block.StopOnError}
		if e.Status!=Rejected{
			if e.Status==Success||e.Status==Failed{r.ExecutedScript=e.Block.Script}else{r.ReviewedScript=e.Block.Script}
			if e.ExitCode!=nil{v:=*e.ExitCode;r.ExitCode=&v}
			if e.Console!=nil&&!e.ResultOmitted{v:=*e.Console;r.Console=&v}
			r.ConsoleRedacted=e.ResultRedacted
			r.ConsoleOmitted=e.ResultOmitted
			if !e.StartedAt.IsZero()&&!e.EndedAt.Before(e.StartedAt){r.DurationMS=e.EndedAt.Sub(e.StartedAt).Milliseconds()}
		}
		p.Results=append(p.Results,r)
	}
	if len(p.Results)==0{return p,errors.New("empty request")}
	return p,nil
}

func SubmissionBytes(p Submission)([]byte,string,error){
	b,err:=json.Marshal(p)
	if err!=nil{return nil,"",err}
	// Bound provider payload separately from per-process capture storage.
	if len(b)>MaxSubmissionBytes{return nil,"",fmt.Errorf("submission too large; select a smaller console projection")}
	h:=sha256.Sum256(b)
	return b,hex.EncodeToString(h[:]),nil
}

// SealSubmission consumes explicit Send approval for the exact reviewed
// bytes. Persist both the digest and exact outbound payload in the canonical
// tool result journal before egress; provider retry must never run a script.
// This helper does not itself perform network delivery.
func(l *Ledger) SealSubmission(live Scope,rev uint64,note,digest string)([]byte,error){
	if rev!=l.Revision||l.SubmissionDigest!=""||len(l.Entries)==0||!sameRequest(l.Entries[0].Scope,live){return nil,errors.New("stale or foreign submission")}
	p,err:=l.Preview(note);if err!=nil{return nil,err}
	b,h,err:=SubmissionBytes(p);if err!=nil{return nil,err}
	if digest!=h{return nil,errors.New("submission differs from reviewed payload")}
	l.SubmissionDigest=h;l.Revision++
	return b,nil
}


// FinalizeForReview is an explicit owner decision, never an executor result.
// It permits reporting a failed/ambiguous request without launching the
// remaining blocks. Preserve the actual outcome and previously saved notes.
func(l *Ledger) FinalizeForReview(rev uint64,now time.Time)error{
 if l.Revision!=rev||l.SubmissionDigest!=""{return errors.New("stale or submitted request")}
 for _,e:=range l.Entries{if e.Status==Running{return errors.New("command still running")}}
 changed:=false
 for i:=range l.Entries{
  e:=&l.Entries[i]
  switch e.Status{
  case Pending:
   e.Status=Rejected;e.EndedAt=now.UTC()
   if e.Note==""{e.Note="Owner skipped the remaining command without executing it."}
   changed=true
  case Unknown:
   if !e.UnknownAcknowledged{
    e.UnknownAcknowledged=true
    if e.Note==""{e.Note="Owner acknowledges that execution outcome is unknown; no retry was authorized."}
    changed=true
   }
  }
 }
 if !changed{return errors.New("no unresolved review decisions")}
 l.Revision++
 return nil
}
