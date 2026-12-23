package taskdeckbridge

import(
 "context"
 "net/http"
 "strconv"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
)
const importConversationPrefix="ext_import_"
func idPatternForImport(id string)bool{return externalID.MatchString(id)&&strings.HasPrefix(id,importConversationPrefix)&&len(id)==len(importConversationPrefix)+64}

// ImportedTextStager stages inert reviewed text using the SAME immutable
// recipient-owned attachment path as file upload. It must never call Submit,
// persist native history, or transfer source runtime/tool identifiers.
type ImportedTextStager interface{
 CanStageImportedText(context.Context,agentengine.Scope,agentengine.EngineID,agentengine.SettledText)error
 StageImportedText(context.Context,agentengine.SessionRef,agentengine.SettledText)(agentengine.AttachmentRef,error)
}
type ImportedConversation struct{
 ID string `json:"conversation_id"`
 Engine agentengine.EngineID `json:"engine"`
 Attachment agentengine.AttachmentRef `json:"attachment"`
 Fingerprint string `json:"fingerprint"`
 ExecutionEnabled bool `json:"execution_enabled"`
}
func importedID(project,native,owner,source,fingerprint string,engine agentengine.EngineID)(string,error){
 digest,e:=operation.Digest([]string{project,native,owner,source,fingerprint,string(engine)});return importConversationPrefix+digest,e
}
// Target ID is reserved from ordinary session creation and derived from the
// exact recipient, source and snapshot. Repeated explicit import uses the
// same immutable binding and attachment; no prompt admission is involved.
func(a *API) createImportedConversation(r *http.Request,ctx context.Context,targetID string,principal sharing.Principal,engineID agentengine.EngineID,history agentengine.SettledText,check func()error)(ImportedConversation,error){
 var zero ImportedConversation
 if !idPatternForImport(targetID){return zero,agentengine.ErrScope}
 if e:=sharing.ValidateText(history);e!=nil{return zero,e}
 stager,ok:=a.Attachments.(ImportedTextStager);if !ok{return zero,agentengine.ErrUnsupported}
 scope,e:=a.Scope(r,targetID,agentengine.ActionCreate);if e!=nil||scope.Validate()!=nil||scope.ProjectID!=principal.ProjectID||scope.NativeUUID!=principal.NativeUUID||scope.OwnerID!=principal.OwnerID{return zero,agentengine.ErrScope}
 engine,e:=a.Registry.Resolve(engineID);if e!=nil{return zero,e};if engine==nil||engine.ID()!=engineID||engineID==agentengine.NativeEngine{return zero,agentengine.ErrUnsupported}
 if e=stager.CanStageImportedText(ctx,scope,engineID,history);e!=nil{return zero,e}
 if check!=nil{if e=check();e!=nil{return zero,e}}
 ref,e:=engine.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:targetID,Title:"Imported settled text"});if e!=nil{return zero,e}
 binding,e:=a.Bindings.Get(scope,targetID);if e!=nil||binding.Ref!=ref||ref.Validate(scope,engineID)!=nil||ref.ConversationID!=targetID{return zero,agentengine.ErrScope}
 live,e:=a.Scope(r,targetID,agentengine.ActionSubmit);if e!=nil||live!=scope{return zero,agentengine.ErrScope}
 snap,e:=engine.Snapshot(ctx,ref);if e!=nil||snap.Status!=agentengine.Idle||len(snap.Messages)!=0||len(snap.Pending)!=0||len(snap.Children)!=0{return zero,agentengine.ErrConflict}
 if current,e:=a.Registry.Resolve(engineID);e!=nil||current==nil{return zero,agentengine.ErrDisabled}
 if check!=nil{if e=check();e!=nil{return zero,e}}
 item,e:=stager.StageImportedText(ctx,ref,history);if e!=nil{return zero,e}
 if item.ID==""||len(item.ID)>256||(item.MediaType!="text/plain"&&item.MediaType!="application/json"){return zero,agentengine.ErrScope}
 live,e=a.Scope(r,targetID,agentengine.ActionObserve);if e!=nil||live!=scope{return zero,agentengine.ErrScope}
 saved,e:=a.Bindings.Get(scope,targetID);if e!=nil||saved!=binding{return zero,agentengine.ErrScope}
 if check!=nil{if e=check();e!=nil{return zero,e}}
 return ImportedConversation{ID:targetID,Engine:engineID,Attachment:item,Fingerprint:history.Fingerprint,ExecutionEnabled:false},nil
}
func(a *API)continueSettled(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,source agentengine.Engine){
 if r.Method!=http.MethodPost||r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 var req struct{Engine agentengine.EngineID `json:"engine"`;Fingerprint string `json:"fingerprint"`;Confirm bool `json:"confirm_import"`}
 if !decode(w,r,&req){return};if !req.Confirm||len(req.Fingerprint)!=64||req.Engine==""||req.Engine==agentengine.NativeEngine{fail(w,400,"explicit_import_confirmation_required");return}
 if _,ok:=a.Attachments.(ImportedTextStager);!ok{engineFailure(w,agentengine.ErrUnsupported);return}
 admission,ok:=a.Runs.(agentengine.SettledTextAdmission);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel()
 history,e:=admission.ReadSettledHistory(ctx,source,binding.Ref);if e!=nil{engineFailure(w,e);return}
 if req.Fingerprint!=history.Fingerprint{fail(w,409,"settled_history_changed");return}
 if !a.liveObservation(w,r,id,scope,binding){return}
 target,e:=importedID(scope.ProjectID,scope.NativeUUID,scope.OwnerID,id,history.Fingerprint,req.Engine);if e!=nil{engineFailure(w,e);return}
 check:=func()error{
  live,e:=a.Scope(r,id,agentengine.ActionObserve);if e!=nil||live!=scope||ctx.Err()!=nil{return agentengine.ErrScope}
  current,e:=a.Bindings.Get(scope,id);if e!=nil||current!=binding{return agentengine.ErrScope}
  return nil
 }
 result,e:=a.createImportedConversation(r,ctx,target,sharing.Principal{ProjectID:scope.ProjectID,NativeUUID:scope.NativeUUID,OwnerID:scope.OwnerID},req.Engine,history,check)
 if e!=nil{engineFailure(w,e);return};write(w,201,result)
}

// A recipient never obtains the owner's binding or provider credentials. The
// store holds the exact reviewed ACL revision through recipient creation and
// staging. The only returned capability is a recipient-owned attachment.
func(a *API)importSharedText(w http.ResponseWriter,r *http.Request,p sharing.Principal,shareID string){
 var req struct{Engine agentengine.EngineID `json:"engine"`;Revision uint64 `json:"expected_revision"`;Fingerprint string `json:"fingerprint"`;Confirm bool `json:"confirm_import"`}
 if !decode(w,r,&req){return};if !req.Confirm||req.Revision==0||len(req.Fingerprint)!=64||req.Engine==""||req.Engine==agentengine.NativeEngine{fail(w,400,"explicit_import_confirmation_required");return}
 if _,ok:=a.Attachments.(ImportedTextStager);!ok{engineFailure(w,agentengine.ErrUnsupported);return}
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel();var result ImportedConversation
 e:=a.Shares.WithReviewedRecipient(ctx,p,shareID,req.Revision,req.Fingerprint,func(view sharing.View,check func()error)error{
  target,e:=importedID(p.ProjectID,p.NativeUUID,p.OwnerID,shareID+":"+strconv.FormatUint(req.Revision,10),view.History.Fingerprint,req.Engine);if e!=nil{return e}
  validate:=func()error{current,e:=a.ShareAccess.Principal(r);if e!=nil||current!=p{return agentengine.ErrScope};return check()}
  result,e=a.createImportedConversation(r,ctx,target,p,req.Engine,view.History,validate);return e
 });if e!=nil{engineFailure(w,e);return}
 if !a.liveSharePrincipal(w,r,p){return};write(w,201,result)
}
