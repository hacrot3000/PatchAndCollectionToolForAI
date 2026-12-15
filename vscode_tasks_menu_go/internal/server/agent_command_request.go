package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/commandrequest"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/sshaskpass"
	"bletonfc/vscode_tasks_menu/internal/sshprofile"
	"bletonfc/vscode_tasks_menu/internal/state"
)

// Shared principals resolve only through the isolated supervisor. Local
// owner execution retains its existing workspace generation binding.
func(s *Server) commandRequestBase(x agentchat.Session,callID string)(commandrequest.Scope,error){
	if (!s.Config.SharedServerEnabled&&x.Owner!="local")||(s.Config.SharedServerEnabled&&x.Owner=="local")||x.Archived||x.Status!="waiting_tool"||
		x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||!agentFeedbackCallIsCurrent(x,callID){
		return commandrequest.Scope{},errors.New("command review unavailable in this conversation")
	}
	if s.agentConversationRequiresRunContinuation(x.Owner,x.ID){return commandrequest.Scope{},errors.New("separate execution workspace requires its own reviewed broker")}
	root,err:=agentrun.WorkspacePath(s.agentOwnerWorkspace())
	if err!=nil||root!=x.Workspace||root!=s.Workspace{return commandrequest.Scope{},errors.New("workspace binding changed")}
	project,err:=patchtool.ReadProjectIdentity(root)
	if err!=nil||project.ID!=x.ProjectID{return commandrequest.Scope{},errors.New("project binding changed")}
	if s.Config.SharedServerEnabled{return s.sharedCERBase(commandrequest.Scope{Owner:x.Owner,ProjectID:x.ProjectID,Workspace:root,SessionID:x.ID,CallID:callID})}
	g,err:=commandRequestWorkspaceGeneration(root,x.ProjectID)
	if err!=nil{return commandrequest.Scope{},err}
	return commandrequest.Scope{Owner:x.Owner,ProjectID:x.ProjectID,Workspace:root,Generation:g,SessionID:x.ID,CallID:callID},nil
}

type commandRequestTarget struct{
	Scope commandrequest.Scope
	Label string
	Profile sshprofile.Profile
	Available bool
}

func(s *Server) commandRequestResolve(base commandrequest.Scope,b commandrequest.Block)(t commandRequestTarget){
	if s.Config.SharedServerEnabled||base.SharedProjectID!=""{
		if base.SharedProjectID==""||!s.Config.SharedServerEnabled{
			return commandRequestTarget{Scope:base,Label:"Unbound isolated executor"}
		}
		return s.sharedCERTarget(base,b)
	}
	t=commandRequestTarget{Scope:base,Label:b.Target.Type}
	defer func(){t.Scope.TargetLabel=t.Label}()
	if b.Target.Type=="local"{
		t.Scope.TargetRevision=base.Generation
		host,err:=os.Hostname()
		if err!=nil||host==""{return t}
		t.Label=fmt.Sprintf("Local: %s (uid %d) / %s",host,os.Geteuid(),base.Workspace)
		t.Available=true
		return t
	}
	// Missing or inaccessible profiles remain rejectable; no fallback target.
	t.Scope.TargetRevision="unavailable:"+b.Target.ProfileID
	t.Label="Unavailable SSH profile: "+b.Target.ProfileID
	store,err:=s.sshProfileStore()
	if err!=nil{return t}
	p,err:=store.Get(b.Target.ProfileID)
	if err!=nil{return t}
	rev,err:=commandrequest.SSHProfileRevision(p)
	if err!=nil{return t}
	t.Scope.TargetRevision=rev
	t.Profile=p
	t.Label=fmt.Sprintf("SSH: %s (%s@%s:%d)",p.Name,p.Username,p.Host,p.Port)
	t.Available=true
	return t
}

func commandRequestCurrentProposal(x agentchat.Session,callID string)(commandrequest.Request,error){
	for _,c:=range x.ToolCalls{
		if c.CallID==callID&&c.Status=="pending"&&agentchat.ValidCommandRequestRecord(c,x.History){
			for _,h:=range x.History{if h.Type=="function_call"&&h.CallID==callID{return commandrequest.Parse(h.Arguments)}}
		}
	}
	return commandrequest.Request{},errors.New("request is no longer pending")
}

type commandRequestBlockView struct{
	Block commandrequest.Block `json:"block"`
	Original commandrequest.Block `json:"original"`
	Status commandrequest.Status `json:"status"`
	TargetLabel string `json:"target_label"`
	CurrentTargetLabel string `json:"current_target_label,omitempty"`
	Diagnostic string `json:"diagnostic,omitempty"`
	ReviewedCapture *commandrequest.Capture `json:"reviewed_capture,omitempty"`
	RedactionCount int `json:"redaction_count"`
	CanExecute bool `json:"can_execute"`
	ExecutionBlockReason string `json:"execution_block_reason,omitempty"`
	CanAllowAutoExecute bool `json:"can_allow_auto_execute"`
	AutoExecuteAllowed bool `json:"auto_execute_allowed"`
	AutoExecuteTarget string `json:"auto_execute_target,omitempty"`
	CanCancel bool `json:"can_cancel"`
	CancelRequested bool `json:"cancel_requested,omitempty"`
	ApprovalDigest string `json:"approval_digest,omitempty"`
	ElapsedMS int64 `json:"elapsed_ms,omitempty"`
	ReviewDigest string `json:"review_digest,omitempty"`
	Console *commandrequest.ConsoleResult `json:"console,omitempty"`
	CanReviewConsole bool `json:"can_review_console"`
	ConsoleOmitted bool `json:"console_omitted,omitempty"`
	ConsoleRedacted bool `json:"console_redacted,omitempty"`
	ExitCode *int `json:"exit_code,omitempty"`
	Note string `json:"note,omitempty"`
	UnknownAcknowledged bool `json:"unknown_acknowledged,omitempty"`
}

func(s *Server) commandRequestView(x agentchat.Session,base commandrequest.Scope,j agentchat.CommandRequestJournal)map[string]any{
	return s.commandRequestViewEnabled(base,j,s.commandRequestEnabled(x))
}

func(s *Server) commandRequestViewEnabled(base commandrequest.Scope,j agentchat.CommandRequestJournal,enabled bool)map[string]any{
	blocks:=make([]commandRequestBlockView,0,len(j.Ledger.Entries))
	drift:=false
	for _,e:=range j.Ledger.Entries{
		if e.Scope.Generation!=base.Generation{drift=true}
		t:=s.commandRequestResolve(base,e.Block)
		v:=commandRequestBlockView{Block:e.Block,Original:e.Original,Status:e.Status,TargetLabel:e.Scope.TargetLabel,Diagnostic:e.Diagnostic,ReviewedCapture:e.ReviewedCapture,RedactionCount:len(e.Redactions),
			Console:e.Console,CanReviewConsole:e.Archive!=nil,ConsoleOmitted:e.ResultOmitted,ConsoleRedacted:e.ResultRedacted,
			ExitCode:e.ExitCode,Note:e.Note,UnknownAcknowledged:e.UnknownAcknowledged}
		if v.TargetLabel==""{v.TargetLabel="Previously reviewed "+e.Block.Target.Type+" target (label unavailable)"}
		if t.Scope!=e.Scope{v.CurrentTargetLabel=t.Label}
		if e.Status==commandrequest.Running{
			v.CanCancel,v.CancelRequested=s.cerActiveState(e)
			v.ApprovalDigest=e.ApprovalDigest
			v.ElapsedMS=time.Since(e.StartedAt).Milliseconds()
			if v.ElapsedMS<0{v.ElapsedMS=0}
		}
		if e.Status==commandrequest.Pending&&j.Ledger.SubmissionDigest==""{
			switch{
			case !t.Available:v.ExecutionBlockReason="target_unavailable"
			case t.Scope!=e.Scope:v.ExecutionBlockReason="target_changed"
			case !enabled:v.ExecutionBlockReason="execution_disabled"
			}
		}
		if enabled&&e.Status==commandrequest.Pending&&t.Available&&t.Scope==e.Scope&&j.Ledger.SubmissionDigest==""{
			v.ReviewDigest,_=commandrequest.ApprovalDigest(t.Scope,e.Block)
			v.CanExecute=v.ReviewDigest!=""
			v.CanAllowAutoExecute=v.CanExecute&&!s.Config.SharedServerEnabled&&base.Owner=="local"
			v.AutoExecuteAllowed=s.cerStandingAllowed(e)
			if e.Block.Target.Type=="local"{v.AutoExecuteTarget="LOCAL"}else{v.AutoExecuteTarget=t.Profile.Name;if v.AutoExecuteTarget==""{v.AutoExecuteTarget=e.Block.Target.ProfileID}}
		}
		blocks=append(blocks,v)
	}
	_,readyErr:=j.Ledger.Preview("")
	v:=map[string]any{"title":j.Ledger.Title,"reason":j.Ledger.Reason,"revision":j.Ledger.Revision,
		"arguments_sha256":j.ArgumentsSHA256,"blocks":blocks,"ready_to_send":readyErr==nil,
		"sealed":j.Ledger.SubmissionDigest!="","submission_digest":j.Ledger.SubmissionDigest,"workspace_generation_changed":drift}
	v["auto_execute_ready"]=len(s.cerStandingPlan(base,j,enabled))>0
	s.cerAutoView(base,v)
	return v
}

type commandRequestAction struct{
	Action string `json:"action"`
	Automatic bool `json:"automatic,omitempty"`
	Revision uint64 `json:"revision"`
	ArgumentsSHA256 string `json:"arguments_sha256"`
	BlockID string `json:"block_id,omitempty"`
	ReviewDigest string `json:"review_digest,omitempty"`
	ReviewDigests map[string]string `json:"review_digests,omitempty"`
	EditedBlock *commandrequest.Block `json:"edited_block,omitempty"`
	Capture *commandrequest.Capture `json:"capture,omitempty"`
	Redact []string `json:"redact,omitempty"`
	OmitConsole bool `json:"omit_console,omitempty"`
	Note string `json:"note,omitempty"`
	ConfirmExecution bool `json:"confirm_execution,omitempty"`
	ConfirmExternal bool `json:"confirm_external,omitempty"`
	ConfirmFinalize bool `json:"confirm_finalize,omitempty"`
	BatchID string `json:"batch_id,omitempty"`
	ConfirmHistoricalScope bool `json:"confirm_historical_scope,omitempty"`
	SubmissionDigest string `json:"submission_digest,omitempty"`
}

func commandRequestEntry(j agentchat.CommandRequestJournal,id string)(commandrequest.Entry,bool){
	for _,e:=range j.Ledger.Entries{if e.Block.ID==id{return e,true}}
	return commandrequest.Entry{},false
}

// Caller holds the same cross-daemon turn lease used by provider delivery.
// Begin is durably committed before process launch; the lease remains held
// throughout execution, independent of the browser HTTP connection.
func(s *Server) commandRequestExecute(ctx context.Context,store *agentchat.Store,x agentchat.Session,base commandrequest.Scope,j agentchat.CommandRequestJournal,id,digest string)(agentchat.CommandRequestJournal,error){
	latest,err:=store.Get(x.ID,x.Owner)
	if err!=nil||!s.commandRequestEnabled(latest){return j,errors.New("command execution capability disabled")}
	x=latest
	e,ok:=commandRequestEntry(j,id)
	if !ok{return j,errors.New("unknown block")}
	if err:=s.sharedCERAdmission(ctx,x.Owner,e.Block.Target);err!=nil{return j,err}
	t:=s.commandRequestResolve(base,e.Block)
	if !t.Available||t.Scope!=e.Scope{return j,errors.New("execution target changed; reject and request a fresh proposal")}
	err=cerAutoBegin(ctx,func()error{
		return s.cerStandingBegin(ctx,e,func()error{
		var e error
		j,e=store.MutateCommandRequest(x.ID,x.Owner,base.CallID,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
			_,err:=l.Begin(id,t.Scope,l.Revision,digest,time.Now());return nil,err
		})
		return e
		})
	})
	if err!=nil{return j,err}
	e,ok=commandRequestEntry(j,id)
	if !ok{return j,errors.New("admitted block missing")}
	receipt:=s.commandRequestRunApproved(ctx,e,func()(commandrequest.Scope,error){
		latest,err:=store.Get(x.ID,x.Owner)
		if err!=nil||!s.commandRequestEnabled(latest){return commandrequest.Scope{},errors.New("command execution capability disabled")}
		return s.commandRequestBase(latest,base.CallID)
	})
	return store.MutateCommandRequest(x.ID,x.Owner,base.CallID,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
		return nil,l.FinishReceipt(id,e.Scope,l.Revision,receipt)
	})
}

// Common executor adapter; callers must persist Begin and hold their
// conversation lease until FinishReceipt has been persisted.
func(s *Server) commandRequestRunApproved(ctx context.Context,e commandrequest.Entry,resolveLive func()(commandrequest.Scope,error))commandrequest.ExecutionReceipt{
	receipt:=commandrequest.ExecutionReceipt{Status:commandrequest.NotStarted,EndedAt:time.Now().UTC()}
	// Resolve again after the durable intent. Use the exact profile snapshot
	// passed to the executor, not a second mutable hostname from the browser.
	runCtx,finishActive,runErr:=s.cerRegister(ctx,e)
	if runErr==nil{defer finishActive()}
	live,liveErr:=resolveLive()
	if runErr==nil{runErr=liveErr}
	if runErr==nil{
		target:=s.commandRequestResolve(live,e.Block)
		if target.Available&&target.Scope==e.Scope{
			if live.SharedProjectID!=""||s.Config.SharedServerEnabled{
				receipt,runErr=s.runSharedCER(runCtx,e,target.Scope)
			}else if e.Block.Target.Type=="local"{
				receipt,runErr=commandrequest.RunLocal(runCtx,e,target.Scope)
			}else{
				receipt,runErr=s.commandRequestRunSSH(runCtx,e,target)
			}
		}else{runErr=errors.New("live target binding changed")}
	}
	if runErr!=nil{
		// Adapter errors are prelaunch only; executor transport ambiguity
		// is returned as a receipt with Unknown status, not an error.
		receipt=commandrequest.ExecutionReceipt{Status:commandrequest.NotStarted,EndedAt:time.Now().UTC(),Diagnostic:"prelaunch_refused"}
		receipt.Console,_=receipt.Archive.Project(e.Block.Capture)
	}
	// Atomically close the cancellation handle before checking the final
	// stop state. A late cancel can no longer report success then race the
	// next block's dispatch.
	if finishActive!=nil&&finishActive(){
		// Preserve confirmed exit/no-start evidence, but do not dispatch
		// another block in the same batch after an explicit stop.
		if receipt.Status!=commandrequest.Unknown{receipt.Diagnostic="cancel_requested"}
	}
	return receipt
}

func(s *Server) commandRequestRunSSH(ctx context.Context,e commandrequest.Entry,t commandRequestTarget)(commandrequest.ExecutionReceipt,error){
	var env []string
	if t.Profile.SecretRef!=""{
		secrets,err:=s.connectionSecretStore()
		if err!=nil{return commandrequest.ExecutionReceipt{},err}
		ticket,err:=sshaskpass.Prepare(secrets,t.Profile.SecretRef,state.Dir(t.Scope.Workspace))
		if err!=nil{return commandrequest.ExecutionReceipt{},err}
		defer ticket.Close()
		helper,err:=os.Executable()
		if err!=nil{return commandrequest.ExecutionReceipt{},err}
		env=[]string{"DISPLAY=taskdeck-ssh-askpass","SSH_ASKPASS="+helper,
			"SSH_ASKPASS_REQUIRE=force","TASKDECK_SSH_ASKPASS=1",
			"TASKDECK_SSH_ASKPASS_SOCKET="+ticket.SocketPath,"TASKDECK_SSH_ASKPASS_TOKEN="+ticket.Token}
	}
	return commandrequest.RunSSH(ctx,e,t.Scope,t.Profile,env)
}

// Native owner review endpoint. GET during execution reads only the private
// journal; a GET holding the turn lease may initialize/reconcile an orphaned
// RUNNING intent. POST requires a fresh revision, proposal digest, and the
// separate explicit execution/egress confirmation for the selected action.
// The experimental opt-in gates execution, not review/rejection of saved calls.
func(s *Server) agentCommandRequestAPI(w http.ResponseWriter,r *http.Request,id,callID string){
	w.Header().Set("Cache-Control","no-store")
	owner,authorized:=s.commandReviewOwner(w,r);if !authorized{return}
	ctx:=s.agentServerContextForRequest(r.Context())
	if r.Method!=http.MethodGet&&r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
	// Ordinary refresh is read-only. Do not compete with an Execute POST
	// for its nonblocking turn lease merely to display an existing journal.
	// Only initialization or orphan reconciliation needs the lease.
	if r.Method==http.MethodGet{
		if store,err:=s.agentChatStore();err==nil{
			if x,err:=store.Get(id,owner);err==nil{
				if base,err:=s.commandRequestBase(x,callID);err==nil{
					if j,err:=store.ReadCommandRequest(id,x.Owner,callID);err==nil{
						needsRecovery:=false
						for _,e:=range j.Ledger.Entries{
							if e.Status==commandrequest.Running{
								active,_:=s.cerActiveState(e)
								if !active{needsRecovery=true;break}
							}
						}
						if !needsRecovery{writeJSON(w,200,s.cerAddLiveTail(r,j,s.commandRequestView(x,base,j)));return}
					}
				}
			}
		}
	}
	release,locked:=s.lockAgentTurn(owner,id)
	if locked{defer release()}else if r.Method==http.MethodPost{http.Error(w,"conversation busy",409);return}
	store,err:=s.agentChatStore()
	if err!=nil{http.Error(w,"command journal unavailable",503);return}
	x,err:=store.Get(id,owner)
	if err!=nil{http.Error(w,"conversation unavailable",404);return}
	base,err:=s.commandRequestBase(x,callID)
	if err!=nil{http.Error(w,"command review binding unavailable",409);return}
	proposal,err:=commandRequestCurrentProposal(x,callID)
	if err!=nil{http.Error(w,"command request is no longer pending",409);return}
	var j agentchat.CommandRequestJournal
	if locked{
		scopes:=make([]commandrequest.Scope,0,len(proposal.Blocks))
		for _,b:=range proposal.Blocks{scopes=append(scopes,s.commandRequestResolve(base,b).Scope)}
		j,err=store.InitCommandRequest(id,x.Owner,callID,scopes)
	}else{
		j,err=store.ReadCommandRequest(id,x.Owner,callID)
	}
	if err!=nil{http.Error(w,"command request storage unavailable",409);return}
	if locked&&j.Ledger.SubmissionDigest==""{
		orphan:=false
		for _,e:=range j.Ledger.Entries{if e.Status==commandrequest.Running{orphan=true}}
		if orphan{
			j,err=store.MutateCommandRequest(id,x.Owner,callID,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
				if !l.Recover(time.Now()){return nil,errors.New("no orphaned execution")};return nil,nil
			})
			if err!=nil{http.Error(w,"execution recovery requires review",409);return}
		}
	}
	if r.Method==http.MethodGet{writeJSON(w,200,s.cerAddLiveTail(r,j,s.commandRequestView(x,base,j)));return}
	var a commandRequestAction
	dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,512<<10));dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(&a)!=nil||dec.Decode(&extra)!=io.EOF{http.Error(w,"invalid command review action",400);return}
	if a.Revision!=j.Ledger.Revision||a.ArgumentsSHA256!=j.ArgumentsSHA256{http.Error(w,"command review changed; refresh",409);return}
	// Workspace inode/host generation drift invalidates all execution.
	// The authenticated owner may still reject pending blocks and review
	// historical evidence from the same canonical project/conversation.
	// Never silently rebind a pending script to the new workspace.
	drift:=false
	for _,e:=range j.Ledger.Entries{if e.Scope.Generation!=base.Generation{drift=true}}
	if drift&&(a.Action=="execute"||a.Action=="execute_all"||a.Action=="execute_all_send"||a.Action=="edit"||a.Action=="allow_auto_execute"){http.Error(w,"workspace generation changed; reject pending blocks",409);return}
	if drift&&a.Action=="send"&&!a.ConfirmHistoricalScope{http.Error(w,"explicit confirmation of historical workspace results required",403);return}
	sealScope:=base
	if drift{
		// The Store has already verified immutable owner/project/path/
		// session/call binding; only the old generation may be retained.
		sealScope.Generation=j.Ledger.Entries[0].Scope.Generation
	}
	e,found:=commandRequestEntry(j,a.BlockID)
	if a.Automatic&&a.Action!="execute_all_send"{http.Error(w,"invalid automatic action",400);return}
	if a.Action=="allow_auto_execute"||a.Action=="revoke_auto_execute"{
		if err=s.cerStandingReview(ctx,base,j,e,found,s.commandRequestEnabled(x),&a);err!=nil{http.Error(w,err.Error(),403);return}
		if a.Action!="execute_all_send"{writeJSON(w,200,s.commandRequestView(x,base,j));return}
	}
	mutate:=func(fn func(*commandrequest.Ledger)([]byte,error)){
		j,err=store.MutateCommandRequest(id,x.Owner,callID,j.Ledger.Revision,fn)
	}
	var auto *cerAutoBatch
	var finishAuto func()
	var stoppedByCommand bool
	switch a.Action{
	case "edit","reject","review_console","ack_unknown":
		if !found{http.Error(w,"unknown command block",400);return}
		mutate(func(l *commandrequest.Ledger)([]byte,error){
			switch a.Action{
			case "edit":
				if a.EditedBlock==nil{return nil,errors.New("edited block required")}
				return nil,l.Edit(a.BlockID,e.Scope,l.Revision,*a.EditedBlock)
			case "reject":return nil,l.Reject(a.BlockID,e.Scope,l.Revision,a.Note,time.Now())
			case "review_console":
				if a.Capture==nil{return nil,errors.New("capture selection required")}
				return nil,l.ReviewConsole(a.BlockID,e.Scope,l.Revision,*a.Capture,a.Redact,a.OmitConsole,a.Note)
			default:return nil,l.AcknowledgeUnknown(a.BlockID,e.Scope,l.Revision,a.Note)
			}
		})
	case "execute":
		if !found||!a.ConfirmExecution{http.Error(w,"explicit execution confirmation required",403);return}
		j,err=s.commandRequestExecute(ctx,store,x,base,j,a.BlockID,a.ReviewDigest)
	case "execute_all","execute_all_send","reject_all":
		pending:=[]commandrequest.Entry{}
		for _,b:=range j.Ledger.Entries{if b.Status==commandrequest.Pending{pending=append(pending,b)}}
		if len(pending)==0{http.Error(w,"no pending blocks",409);return}
		if a.Action!="reject_all"{
			if !a.ConfirmExecution||len(a.ReviewDigests)!=len(pending){http.Error(w,"explicit review of every pending block required",403);return}
			for _,b:=range pending{
				t:=s.commandRequestResolve(base,b.Block)
				digest,_:=commandrequest.ApprovalDigest(t.Scope,b.Block)
				if !t.Available||t.Scope!=b.Scope||digest==""||digest!=a.ReviewDigests[b.Block.ID]{http.Error(w,"one or more block reviews changed",409);return}
			}
		}
		if a.Action=="execute_all_send"{
			if !a.ConfirmExternal||s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"explicit execution and provider consent required",403);return}
			if a.Automatic{
				if !s.cerStandingClaim(base,j){http.Error(w,"standing target approval unavailable or already attempted",403);return}
				ctx=context.WithValue(ctx,cerStandingContextKey{},true)
			}
			ctx,auto,finishAuto,err=s.cerAutoStart(ctx,s.cerAutoKey(owner,"session",id,callID),a.BatchID,a.ArgumentsSHA256)
			if err!=nil{http.Error(w,"auto batch unavailable",409);return};defer finishAuto()
		}
		for _,b:=range pending{
			if auto.stopped(){break}
			if a.Action!="reject_all"{
				j,err=s.commandRequestExecute(ctx,store,x,base,j,b.Block.ID,a.ReviewDigests[b.Block.ID])
			}else{
				mutate(func(l *commandrequest.Ledger)([]byte,error){return nil,l.Reject(b.Block.ID,b.Scope,l.Revision,a.Note,time.Now())})
			}
			if err!=nil{break}
			if a.Action!="reject_all"{
				updated,_:=commandRequestEntry(j,b.Block.ID)
				if updated.Diagnostic=="cancel_requested"{stoppedByCommand=true;break}
				if updated.Status==commandrequest.Unknown{break}
			}
		}
	case "finalize_review":
		if !a.ConfirmFinalize{http.Error(w,"explicit skip/unknown acknowledgment required",403);return}
		mutate(func(l *commandrequest.Ledger)([]byte,error){return nil,l.FinalizeForReview(l.Revision,time.Now())})
	case "preview":
		if j.Ledger.SubmissionDigest!=""{writeJSON(w,200,map[string]any{"result":j.SealedResult,"submission_digest":j.Ledger.SubmissionDigest});return}
		p,e:=j.Ledger.Preview(a.Note)
		if e!=nil{http.Error(w,e.Error(),409);return}
		raw,digest,e:=commandrequest.SubmissionBytes(p)
		if e!=nil{http.Error(w,e.Error(),413);return}
		writeJSON(w,200,map[string]any{"result":json.RawMessage(raw),"submission_digest":digest});return
	case "send":
  // Common send admission below (manual or explicitly authorized batch).
 default:http.Error(w,"unknown command review action",400);return
	}
 if auto!=nil&&errors.Is(err,errCERAutoCancelled){err=nil}
 if auto!=nil&&err==nil&&!auto.stopped()&&!stoppedByCommand{
  latest,e:=store.Get(id,owner)
  if e!=nil||!s.commandRequestEnabled(latest){finishAuto();writeJSON(w,200,s.commandRequestView(x,base,j));return}
  live,e:=s.commandRequestBase(latest,callID)
  if e!=nil||live.Generation!=base.Generation{finishAuto();writeJSON(w,200,s.commandRequestView(latest,base,j));return}
  x=latest
  if s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"provider permission revoked; results retained",403);return}
  if s.cerStandingCommitSend(ctx,auto,j){
   // UNKNOWN stops the existing batch for safety. The original combined
   // approval allows reporting UNKNOWN and skipping any unstarted blocks.
   if _,e:=j.Ledger.Preview(a.Note);e!=nil{
    mutate(func(l *commandrequest.Ledger)([]byte,error){return nil,l.FinalizeForReview(l.Revision,time.Now())})
   }
   if err==nil{
    var p commandrequest.Submission
    p,err=j.Ledger.Preview(a.Note)
    if err==nil{_,a.SubmissionDigest,err=commandrequest.SubmissionBytes(p)}
   }
   if err==nil{a.Action="send"}
  }
 }
 if err==nil&&a.Action=="send"{
		if !a.ConfirmExternal||a.SubmissionDigest==""{http.Error(w,"explicit external sharing confirmation required",403);return}
		if s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"provider permission revoked",403);return}
		if j.Ledger.SubmissionDigest==""{
			mutate(func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(sealScope,l.Revision,a.Note,a.SubmissionDigest)})
		}
		if err==nil&&j.Ledger.SubmissionDigest!=a.SubmissionDigest{err=errors.New("reviewed submission changed")}
		if err==nil{
			x,err=store.AdmitCommandRequestResult(id,x.Owner,callID,a.SubmissionDigest,x.Revision)
			if err==nil{
				for i,c:=range x.ToolCalls{
					if c.CallID!=callID{continue}
					res,e:=s.agentDeliverToolResult(ctx,store,x,i,true)
					if e!=nil{writeAgentContinueError(w,e);return}
					writeJSON(w,200,map[string]any{"session_id":id,"revision":res.Session.Revision,"status":res.Session.Status,"answer":res.Result.Text,"tool_calls":res.Result.Calls});return
				}
				err=errors.New("admitted result not found")
			}
		}
	
 }
	if err!=nil{http.Error(w,"command action refused or persistence uncertain; refresh before further action",409);return}
	if finishAuto!=nil{finishAuto()}
	writeJSON(w,200,s.commandRequestView(x,base,j))
}
