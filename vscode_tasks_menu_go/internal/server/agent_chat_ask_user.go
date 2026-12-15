package server

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Persist actual owner input before provider egress; no native operation.
func(s *Server) agentChatAnswerUserAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 owner:=aiPlanOwner(r)
 if owner!="local"||s.Config.SharedServerEnabled{http.Error(w,"interactive questions require a local conversation",403);return}
 r.Body=http.MaxBytesReader(w,r.Body,agentchat.MaxAskUserAnswerRequestBytes)
 var req struct{
  ConfirmExternal bool `json:"confirm_external"`
  ArgumentsSHA256 string `json:"arguments_sha256"`
  Cancelled bool `json:"cancelled"`
  Answers []agentchat.AskUserAnswer `json:"answers"`
  CommandApproval *agentchat.CollectCommandApproval `json:"command_approval,omitempty"`
  ConfirmExecution bool `json:"confirm_execution,omitempty"`
  ExpectedRevision uint64 `json:"expected_revision,omitempty"`
  AutomationRevision uint64 `json:"automation_revision,omitempty"`
 }
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(&req)!=nil{http.Error(w,"invalid questionnaire answer",400);return}
 var extra any;if !errors.Is(d.Decode(&extra),io.EOF){http.Error(w,"exactly one answer object required",400);return}
 if !req.ConfirmExternal{http.Error(w,"explicit external-provider sharing consent required",403);return}
 release,ok:=s.lockAgentTurn(owner,id)
 if !ok{http.Error(w,"Agent session busy",409);return};defer release()
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"agent journal unavailable",500);return}
 x,err:=store.Get(id,owner)
 if err!=nil{http.Error(w,"conversation unavailable",404);return}
 if x.Archived||x.Workspace!=s.agentOwnerWorkspace()||x.Status!="waiting_tool"||
  x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||!agentFeedbackCallIsCurrent(x,callID){
  http.Error(w,"questionnaire is no longer pending; refresh conversation",409);return
 }
 identity,err:=patchtool.EnsureProjectIdentity(s.Workspace)
 if err!=nil||identity.ID!=x.ProjectID{http.Error(w,"project identity changed",409);return}
 idx:=-1
 for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
 if idx<0||x.ToolCalls[idx].Name!=agentchat.AskUserToolName||x.ToolCalls[idx].Status!="pending"||
  x.ToolCalls[idx].ArgumentsSHA256!=req.ArgumentsSHA256||!agentchat.ValidAskUserRecord(x.ToolCalls[idx],x.History){
  http.Error(w,"questionnaire changed or already answered; refresh conversation",409);return
 }
 source:=x.History[len(x.History)-1]
 if source.Type!="function_call"||source.CallID!=callID{http.Error(w,"questionnaire binding changed",409);return}
 questions,err:=agentchat.ParseAskUser(source.Arguments)
 if err!=nil{http.Error(w,"invalid saved questionnaire",409);return}
 if req.CommandApproval!=nil{
  if !req.ConfirmExecution||req.Cancelled||!agentchat.ValidCollectCommandApproval(*req.CommandApproval){
   http.Error(w,"explicit valid standing command authorization required",403);return
  }
  if _,encodeErr:=agentchat.EncodeAskUserResultWithCommandApproval(questions,req.Answers,false,req.CommandApproval);encodeErr!=nil{
   http.Error(w,"invalid answer or standing command approval; check the selected answer and exact command",400);return
  }
  x,err=store.CommitAskUserCommandApproval(id,owner,s.agentOwnerWorkspace(),identity.ID,callID,req.ArgumentsSHA256,req.ExpectedRevision,req.AutomationRevision,req.Answers,*req.CommandApproval)
 }else{
  result,encodeErr:=agentchat.EncodeAskUserResult(questions,req.Answers,req.Cancelled)
  if encodeErr!=nil{http.Error(w,encodeErr.Error(),400);return}
  x,err=s.saveOrdinaryQuestionnaireAnswer(store,x,callID,req.ArgumentsSHA256,result)
 }
 if err!=nil{
  // Expose only the safe classifier, never the submitted answer, raw
  // filesystem error, provider data or private journal content.
  code:=agentchat.ProviderResponseSaveErrorCode(err)
  s.recordAgentDebugEvent(owner,id,callID,"response_storage","questionnaire.answer_save_failed",code,"Local questionnaire journal: "+code)
  http.Error(w,agentQuestionnaireSaveError(err,req.CommandApproval!=nil),409);return
 }
 idx=-1;for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
 if idx<0{http.Error(w,"saved questionnaire missing; no answer was sent",409);return}
 res,err:=s.agentDeliverToolResult(s.agentServerContext(),store,x,idx,true)
 if err!=nil{writeAgentContinueError(w,err);return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"session_id":id,"revision":res.Session.Revision,"status":res.Session.Status,"answer":res.Result.Text,"tool_calls":res.Result.Calls})
}


// Retry only an ordinary local answer after a definite CAS conflict.
// Re-read the exact pending questionnaire under the same owner turn lease;
// never rebase a standing grant, replay provider egress or retry an
// uncertain journal commit. The encoded answer remains byte-identical.
func(s *Server) saveOrdinaryQuestionnaireAnswer(store *agentchat.Store,x agentchat.Session,callID,digest,result string)(agentchat.Session,error){
 original:=x
 for attempt:=0;attempt<3;attempt++{
  if x.ID!=original.ID||x.Owner!=original.Owner||x.Workspace!=original.Workspace||x.ProjectID!=original.ProjectID||x.Archived||x.Status!="waiting_tool"||
   x.ProviderRun==nil||original.ProviderRun==nil||x.ProviderRun.ID!=original.ProviderRun.ID||x.ProviderRun.Phase!="completed"||
   !agentFeedbackCallIsCurrent(x,callID){return agentchat.Session{},agentchat.ErrStaleRevision}
  idx:=-1
  for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
  if idx<0||x.ToolCalls[idx].Status!="pending"||x.ToolCalls[idx].ArgumentsSHA256!=digest||!agentchat.ValidAskUserRecord(x.ToolCalls[idx],x.History){return agentchat.Session{},agentchat.ErrStaleRevision}
  x.ToolCalls[idx].Status="done";x.ToolCalls[idx].Result=result
  x.AppendEvent("user_questions_answered","waiting_tool",callID,"")
  saved,err:=store.Save(x,x.Revision)
  if !errors.Is(err,agentchat.ErrStaleRevision){return saved,err}
  if attempt==2{return agentchat.Session{},err}
  x,err=store.Get(original.ID,original.Owner);if err!=nil{return agentchat.Session{},err}
 }
 return agentchat.Session{},agentchat.ErrStaleRevision
}

func agentQuestionnaireSaveError(err error,approval bool)string{
 code:=agentchat.ProviderResponseSaveErrorCode(err)
 if errors.Is(err,agentchat.ErrJournalDurabilityUnknown){return "User answer journal commit is unconfirmed ("+code+"); no provider request was started by this action. Refresh to check saved answers before retrying."}
 if errors.Is(err,agentchat.ErrStaleRevision)&&approval{return "Cannot save user answers ("+code+"); no answer was sent. Conversation or Automation settings changed. Refresh and confirm the standing approval again."}
 return "Cannot save user answers ("+code+"); no answer was sent. Refresh conversation and retry the same pending questionnaire."
}
