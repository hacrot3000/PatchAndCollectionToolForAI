package server

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "runtime"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Separate manual scope: COLLECT/PATCH grants do not grant CER. The public
// Unified creation policy remains suspended. Only an existing authorized
// local run with verified native tool support may advertise this tool.
func(s *Server) runCommandEnabled(owner string,x agentchat.Session,inputs AgentRunInputs)bool{
 if !x.CommandRequestEnabled||x.Owner!=owner||x.Archived||x.ProjectID!=inputs.ProjectID||x.Workspace!=inputs.OwnerWorkspacePath||inputs.Snapshot.Policy==nil||!scopeIncludes(inputs.Binding.PermissionScope,"command.execute.review_required"){return false}
 if s.Config.SharedServerEnabled{return s.sharedCEREnabled(x,inputs.ExecutionWorkspacePath)}
 return (runtime.GOOS=="linux"||runtime.GOOS=="darwin")&&owner=="local"
}

type runCERContext struct{
 manager *agentrun.Manager
 run agentrun.Record
 binding agentrun.CommandReviewBinding
 inputs AgentRunInputs
 session agentchat.Session
 base commandrequest.Scope
 enabled bool
}

func(s *Server) resolveRunCER(ctx context.Context,owner,runID,callID string)(runCERContext,error){
 var c runCERContext
 if (!s.Config.SharedServerEnabled&&owner!="local")||(s.Config.SharedServerEnabled&&owner=="local"){return c,agentrun.ErrCommandReview}
 var err error
 c.manager,err=s.agentRunManager(owner);if err!=nil{return c,err}
 var ok bool
 c.run,ok=c.manager.Get(runID);if !ok{return c,agentrun.ErrCommandReview}
 c.binding,err=agentrun.CommandRequestBinding(c.run)
 if err!=nil||c.binding.CallID!=callID||!agentrun.RunCommandRequestAdvertised(c.run){return c,agentrun.ErrCommandReview}
 c.inputs,err=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx,owner),c.run.Spec);if err!=nil{return c,err}
 if err=agentRunDBInputBinding(c.run,c.inputs,callID);err!=nil{return c,err}
 store,err:=s.agentChatStore();if err!=nil{return c,err}
 c.session,err=store.Get(c.run.Spec.ConversationID,owner)
 if err!=nil||c.session.Archived||c.session.ProjectID!=c.inputs.ProjectID||c.session.Workspace!=c.inputs.OwnerWorkspacePath{return c,agentrun.ErrCommandReview}
 root,err:=agentrun.WorkspacePath(c.inputs.ExecutionWorkspacePath);if err!=nil||root!=c.inputs.ExecutionWorkspacePath{return c,agentrun.ErrCommandReview}
 project,err:=patchtool.ReadProjectIdentity(root);if err!=nil||project.ID!=c.inputs.ProjectID{return c,agentrun.ErrCommandReview}
 if strings.HasPrefix(callID,agentchat.RunCommandTextPrefix){
  matched:=false
  for i,h:=range c.run.History{if h.Type=="function_call"&&h.CallID==callID&&i>0{
   p,_,e:=commandrequest.ParseText(c.run.History[i-1].Content)
   matched=e==nil&&p.ID==project.ID&&p.Key==project.Key
  }}
  if !matched{return c,agentrun.ErrCommandReview}
 }
 c.base=commandrequest.Scope{Owner:owner,ProjectID:project.ID,Workspace:root,SessionID:c.session.ID,CallID:callID,RunID:runID,AttemptID:c.binding.AttemptID,SnapshotID:c.binding.SnapshotID}
 if s.Config.SharedServerEnabled{c.base,err=s.sharedCERBase(c.base)}else{c.base.Generation,err=commandRequestWorkspaceGeneration(root,project.ID)}
 if err!=nil{return c,err}
 c.enabled=s.runCommandEnabled(owner,c.session,c.inputs)&&c.run.Status==agentrun.WaitingTool
 return c,nil
}

func runCERView(j agentrun.CommandRequestJournal)agentchat.CommandRequestJournal{
 return agentchat.CommandRequestJournal{ArgumentsSHA256:j.Binding.ArgumentsSHA256,Ledger:j.Ledger,SealedResult:j.SealedResult}
}
func(s *Server) runCERExecute(ctx context.Context,c runCERContext,j agentrun.CommandRequestJournal,id,digest string)(agentrun.CommandRequestJournal,error){
 live,err:=s.resolveRunCER(ctx,c.base.Owner,c.binding.RunID,c.binding.CallID)
 if err!=nil||!live.enabled||live.binding!=c.binding{return j,agentrun.ErrCommandReview}
 c=live
 e,ok:=commandRequestEntry(runCERView(j),id);if !ok{return j,agentrun.ErrCommandReview}
 if err:=s.sharedCERAdmission(ctx,c.base.Owner,e.Block.Target);err!=nil{return j,err}
 t:=s.commandRequestResolve(c.base,e.Block)
 if !t.Available||t.Scope!=e.Scope{return j,agentrun.ErrCommandReview}
 var next agentrun.CommandRequestJournal
 err=cerAutoBegin(ctx,func()error{
  return s.cerStandingBegin(ctx,e,func()error{
  var e error
  next,e=c.manager.MutateRunCommandRequest(c.binding,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
   _,err:=l.Begin(id,t.Scope,l.Revision,digest,time.Now());return nil,err
  });return e
  })
 })
 if err!=nil{return j,err}
 e,ok=commandRequestEntry(runCERView(next),id);if !ok{return next,agentrun.ErrCommandReview}
 receipt:=s.commandRequestRunApproved(ctx,e,func()(commandrequest.Scope,error){
  live,err:=s.resolveRunCER(ctx,c.base.Owner,c.binding.RunID,c.binding.CallID)
  if err!=nil||!live.enabled||live.binding!=c.binding{return commandrequest.Scope{},agentrun.ErrCommandReview}
  return live.base,nil
 })
 return c.manager.MutateRunCommandRequest(c.binding,next.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
  return nil,l.FinishReceipt(id,e.Scope,l.Revision,receipt)
 })
}

func(s *Server) agentRunCommandRequestAPI(w http.ResponseWriter,r *http.Request,owner,runID,callID string,cancel bool){
 w.Header().Set("Cache-Control","no-store")
 actual,authorized:=s.commandReviewOwner(w,r);if !authorized{return}
 if actual!=owner{http.Error(w,"owner mismatch",403);return}
 ctx:=s.agentServerContextForRequest(r.Context())
 if r.Method!=http.MethodGet&&r.Method!=http.MethodPost||cancel&&r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 if cancel{
  var a struct{
   Revision uint64 `json:"revision"`
   ArgumentsSHA256 string `json:"arguments_sha256"`
   BlockID string `json:"block_id"`
   ApprovalDigest string `json:"approval_digest"`
   ConfirmCancel bool `json:"confirm_cancel"`
   BatchID string `json:"batch_id,omitempty"`
  }
  d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192));d.DisallowUnknownFields()
  var extra any
  if d.Decode(&a)!=nil||d.Decode(&extra)!=io.EOF||!a.ConfirmCancel{http.Error(w,"explicit cancel required",400);return}
  if a.BatchID!=""{
   if !cerAutoID.MatchString(a.BatchID)||len(a.ArgumentsSHA256)!=64||a.BlockID!=""||a.ApprovalDigest!=""{http.Error(w,"invalid batch cancellation",400);return}
   id:=""
   if !s.Config.SharedServerEnabled{
    manager,err:=s.agentRunManager(owner);if err!=nil{http.Error(w,"run unavailable",404);return}
    record,ok:=manager.Get(runID);if !ok{http.Error(w,"run unavailable",404);return}
    id=record.Spec.ConversationID
    if _,err=s.cerStandingSession(owner,id);err!=nil{http.Error(w,"conversation unavailable",404);return}
   }
   phase,revoked:=s.cerStandingCancelBatch(owner,id,s.cerAutoKey(owner,"run",runID,callID),a.BatchID,a.ArgumentsSHA256)
   writeJSON(w,200,map[string]any{"auto_batch_phase":phase,"auto_execute_revoked":revoked});return
  }
  c,err:=s.resolveRunCER(r.Context(),owner,runID,callID)
  if err!=nil{http.Error(w,"run command review unavailable",409);return}
  j,err:=c.manager.ReadRunCommandRequest(c.binding)
  if err!=nil||j.Ledger.Revision!=a.Revision||j.Binding.ArgumentsSHA256!=a.ArgumentsSHA256{http.Error(w,"review changed",409);return}
  e,ok:=commandRequestEntry(runCERView(j),a.BlockID)
  if !ok||e.Status!=commandrequest.Running||e.ApprovalDigest!=a.ApprovalDigest||!s.cerCancel(e){http.Error(w,"exact active command unavailable",409);return}
  writeJSON(w,200,map[string]any{"cancel_requested":true});return
 }
 c,err:=s.resolveRunCER(r.Context(),owner,runID,callID)
 if err!=nil{http.Error(w,"run command review unavailable",409);return}
 if r.Method==http.MethodGet{
  if j,err:=c.manager.ReadRunCommandRequest(c.binding);err==nil{
   recover:=false
   for _,e:=range j.Ledger.Entries{if e.Status==commandrequest.Running{active,_:=s.cerActiveState(e);recover=recover||!active}}
   if !recover{writeJSON(w,200,s.cerAddLiveTail(r,runCERView(j),s.commandRequestViewEnabled(c.base,runCERView(j),c.enabled)));return}
  }
 }
 release,locked:=s.lockAgentTurn(owner,c.session.ID)
 if locked{defer release()}else{
  if r.Method==http.MethodGet{if j,err:=c.manager.ReadRunCommandRequest(c.binding);err==nil{writeJSON(w,200,s.cerAddLiveTail(r,runCERView(j),s.commandRequestViewEnabled(c.base,runCERView(j),false)));return}}
  http.Error(w,"conversation busy",409);return
 }
 c,err=s.resolveRunCER(r.Context(),owner,runID,callID);if err!=nil{http.Error(w,"run binding changed",409);return}
 call,_:=agentrun.PendingCommandRequest(c.run)
 proposal,err:=commandrequest.Parse(call.Arguments);if err!=nil{http.Error(w,"invalid command proposal",409);return}
 scopes:=make([]commandrequest.Scope,0,len(proposal.Blocks))
 for _,b:=range proposal.Blocks{scopes=append(scopes,s.commandRequestResolve(c.base,b).Scope)}
 j,err:=c.manager.InitRunCommandRequest(c.binding,scopes);if err!=nil{http.Error(w,"run review journal unavailable",409);return}
 mutate:=func(fn func(*commandrequest.Ledger)([]byte,error)){j,err=c.manager.MutateRunCommandRequest(c.binding,j.Ledger.Revision,fn)}
 for _,e:=range j.Ledger.Entries{
  if e.Status==commandrequest.Running{
   mutate(func(l *commandrequest.Ledger)([]byte,error){if !l.Recover(time.Now()){return nil,agentrun.ErrCommandReview};return nil,nil})
   if err!=nil{http.Error(w,"run recovery unavailable",409);return};break
  }
 }
 view:=func(){writeJSON(w,200,s.commandRequestViewEnabled(c.base,runCERView(j),c.enabled))}
 if r.Method==http.MethodGet{writeJSON(w,200,s.cerAddLiveTail(r,runCERView(j),s.commandRequestViewEnabled(c.base,runCERView(j),c.enabled)));return}
 var a commandRequestAction
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,512<<10));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&a)!=nil||d.Decode(&extra)!=io.EOF{http.Error(w,"invalid review action",400);return}
 if a.Revision!=j.Ledger.Revision||a.ArgumentsSHA256!=c.binding.ArgumentsSHA256{http.Error(w,"review changed",409);return}
 drift:=false
 for _,e:=range j.Ledger.Entries{if e.Scope.Generation!=c.base.Generation{drift=true}}
 if drift&&(a.Action=="edit"||a.Action=="execute"||a.Action=="execute_all"||a.Action=="execute_all_send"||a.Action=="allow_auto_execute"){http.Error(w,"workspace generation changed; reject pending blocks",409);return}
 if drift&&a.Action=="send"&&!a.ConfirmHistoricalScope{http.Error(w,"historical result confirmation required",403);return}
 sealScope:=c.base
 if drift{sealScope.Generation=j.Ledger.Entries[0].Scope.Generation}
 e,found:=commandRequestEntry(runCERView(j),a.BlockID)
 if a.Automatic&&a.Action!="execute_all_send"{http.Error(w,"invalid automatic action",400);return}
 if a.Action=="allow_auto_execute"||a.Action=="revoke_auto_execute"{
  if err=s.cerStandingReview(ctx,c.base,runCERView(j),e,found,c.enabled,&a);err!=nil{http.Error(w,err.Error(),403);return}
  if a.Action!="execute_all_send"{view();return}
 }
 var auto *cerAutoBatch
 var finishAuto func()
 var stoppedByCommand bool
 switch a.Action{
 case "edit","reject","review_console","ack_unknown":
  if !found{http.Error(w,"unknown block",400);return}
  mutate(func(l *commandrequest.Ledger)([]byte,error){
   switch a.Action{
   case "edit":
    if a.EditedBlock==nil{return nil,agentrun.ErrCommandReview}
    return nil,l.Edit(a.BlockID,e.Scope,l.Revision,*a.EditedBlock)
   case "reject":return nil,l.Reject(a.BlockID,e.Scope,l.Revision,a.Note,time.Now())
   case "review_console":
    if a.Capture==nil{return nil,agentrun.ErrCommandReview}
    return nil,l.ReviewConsole(a.BlockID,e.Scope,l.Revision,*a.Capture,a.Redact,a.OmitConsole,a.Note)
   default:return nil,l.AcknowledgeUnknown(a.BlockID,e.Scope,l.Revision,a.Note)
   }
  })
 case "execute":
  if !found||!a.ConfirmExecution{http.Error(w,"explicit execution confirmation required",403);return}
  j,err=s.runCERExecute(ctx,c,j,a.BlockID,a.ReviewDigest)
 case "execute_all","execute_all_send","reject_all":
  pending:=[]commandrequest.Entry{}
  for _,e:=range j.Ledger.Entries{if e.Status==commandrequest.Pending{pending=append(pending,e)}}
  if len(pending)==0{http.Error(w,"no pending blocks",409);return}
  if a.Action!="reject_all"{
   if !c.enabled||!a.ConfirmExecution||len(a.ReviewDigests)!=len(pending){http.Error(w,"explicit batch review required",403);return}
   for _,e:=range pending{
    t:=s.commandRequestResolve(c.base,e.Block);digest,_:=commandrequest.ApprovalDigest(t.Scope,e.Block)
    if !t.Available||t.Scope!=e.Scope||digest==""||digest!=a.ReviewDigests[e.Block.ID]{http.Error(w,"batch review changed",409);return}
   }
  }
  if a.Action=="execute_all_send"{
   if !a.ConfirmExternal||s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"explicit execution and provider consent required",403);return}
   if _,e:=s.agentRunRequestAdmission(r.Context(),owner);e!=nil{http.Error(w,"provider admission unavailable",403);return}
   if a.Automatic{
    if !s.cerStandingClaim(c.base,runCERView(j)){http.Error(w,"standing target approval unavailable or already attempted",403);return}
    ctx=context.WithValue(ctx,cerStandingContextKey{},true)
   }
   ctx,auto,finishAuto,err=s.cerAutoStart(ctx,s.cerAutoKey(owner,"run",runID,callID),a.BatchID,a.ArgumentsSHA256)
   if err!=nil{http.Error(w,"auto batch unavailable",409);return};defer finishAuto()
  }
  for _,e:=range pending{
   if auto.stopped(){break}
   if a.Action=="reject_all"{mutate(func(l *commandrequest.Ledger)([]byte,error){return nil,l.Reject(e.Block.ID,e.Scope,l.Revision,a.Note,time.Now())})}else{j,err=s.runCERExecute(ctx,c,j,e.Block.ID,a.ReviewDigests[e.Block.ID])}
   if err!=nil{break}
   updated,_:=commandRequestEntry(runCERView(j),e.Block.ID)
   if a.Action!="reject_all"&&updated.Diagnostic=="cancel_requested"{stoppedByCommand=true;break}
   if a.Action!="reject_all"&&updated.Status==commandrequest.Unknown{break}
  }
 case "finalize_review":
  if !a.ConfirmFinalize{http.Error(w,"explicit skip/unknown acknowledgment required",403);return}
  mutate(func(l *commandrequest.Ledger)([]byte,error){return nil,l.FinalizeForReview(l.Revision,time.Now())})
 case "preview":
  if j.Ledger.SubmissionDigest!=""{writeJSON(w,200,map[string]any{"result":j.SealedResult,"submission_digest":j.Ledger.SubmissionDigest});return}
  p,err:=j.Ledger.Preview(a.Note);if err!=nil{http.Error(w,err.Error(),409);return}
  raw,digest,err:=commandrequest.SubmissionBytes(p);if err!=nil{http.Error(w,err.Error(),413);return}
  writeJSON(w,200,map[string]any{"result":json.RawMessage(raw),"submission_digest":digest});return
 case "send":
  // Common send admission below (manual or explicitly authorized batch).
 default:http.Error(w,"unknown action",400);return
 }
 if auto!=nil&&errors.Is(err,errCERAutoCancelled){err=nil}
 if auto!=nil&&err==nil&&!auto.stopped()&&!stoppedByCommand{
  live,e:=s.resolveRunCER(ctx,owner,runID,callID)
  if e!=nil||!live.enabled||live.binding!=c.binding||live.base.Generation!=c.base.Generation{finishAuto();view();return}
  if s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"provider permission revoked; results retained",403);return}
  if s.cerStandingCommitSend(ctx,auto,runCERView(j)){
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
  if !a.ConfirmExternal||a.SubmissionDigest==""{http.Error(w,"explicit provider consent required",403);return}
  admission,admissionErr:=s.agentRunRequestAdmission(r.Context(),owner)
  if admissionErr!=nil||s.agentLiveProviderAdmission(ctx,owner)!=nil{http.Error(w,"provider admission revoked",403);return}
  if j.Ledger.SubmissionDigest==""{mutate(func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(sealScope,l.Revision,a.Note,a.SubmissionDigest)})}
  if err==nil&&j.Ledger.SubmissionDigest!=a.SubmissionDigest{err=errors.New("sealed result changed")}
  if err==nil{
   result,e:=c.manager.ReadRunCommandResult(c.binding,a.SubmissionDigest)
   if e!=nil{err=e}else{
    history:=append(append([]agentchat.HistoryItem(nil),c.run.History...),result)
    snapshots,e:=s.agentContextSnapshotStore(owner)
    if e!=nil{err=e}else{
     refs:=append(append([]string(nil),c.inputs.Snapshot.SourceRefs...),agentNativeToolResultSourceRef(callID))
     snapshot,e:=snapshots.CreateWithPolicy(c.run.Spec.OwnerWorkspaceID,c.session.ID,c.inputs.ProjectID,history,refs,c.inputs.Snapshot.Policy)
     if e!=nil{err=e}else{
      updated,e:=c.manager.ContinueWithCommandRequestResult(c.binding,a.SubmissionDigest,snapshot.ID,admission)
      if e==nil{s.resumeWorkflowForContinuedRun(owner,runID);writeJSON(w,202,map[string]any{"run":updated});return}
      err=e
     }
    }
   }
  }
 
 }
 if err!=nil{http.Error(w,"run review refused or persistence uncertain; refresh",409);return}
 if finishAuto!=nil{finishAuto()}
 view()
}
