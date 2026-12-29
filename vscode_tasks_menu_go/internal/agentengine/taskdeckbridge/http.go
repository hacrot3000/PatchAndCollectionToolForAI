// Package taskdeckbridge provides additive external-agent HTTP seams. The host
// must supply authoritative authorization and scope; the browser cannot do so.
package taskdeckbridge

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "regexp"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
)

const ExternalPrefix = "/api/agent/external/conversations/"
const maxBody = 512 << 10
var externalID = regexp.MustCompile(`^ext_[A-Za-z0-9_-]{16,96}$`)

// ResolveScope must use authenticated principal/project, current policy and
// credential generations, and a verified workspace lease. For existing
// conversations it must enforce owner access before returning the scope.
// It must never accept a caller-selected owner, path or runtime ID.
type ResolveScope func(*http.Request,string,agentengine.Action)(agentengine.Scope,error)

// AttachmentStager consumes the existing project file upload/selection result.
// It must return an immutable, conversation-scoped ref, never a native URL.
type AttachmentStager interface{
 StageAttachment(context.Context,agentengine.SessionRef,string)(agentengine.AttachmentRef,error)
}
type API struct {
 NativeHistory NativeHistoryReader
 Storage StorageObserver
 Enabled bool // host-admin startup admission, not a project/browser setting
 DrainOnly bool // keep existing engine routing available; block new admission at host/adapter
 Registry *agentengine.Registry
 Bindings *agentengine.BindingStore
 Preferences *agentengine.PreferenceStore
 Runs agentengine.RunDispatcher
 Scope ResolveScope
 Attachments AttachmentStager
 Reviews agentengine.MCPReviewController
 Shares *sharing.Store
 ShareAccess ShareAccess
}
type EngineOption struct { ID agentengine.EngineID `json:"id"`; Enabled bool `json:"enabled"`; Diagnostic string `json:"diagnostic,omitempty"`; DrainOnly bool `json:"drain_only,omitempty"` }
func(a *API) available()bool{return a!=nil&&a.Enabled&&a.Registry!=nil&&a.Bindings!=nil&&a.Scope!=nil&&a.Runs!=nil}
// Discovery is safe even when the binary is absent. It performs no probe.
func(a *API) Discovery(blocked bool)[]EngineOption{
 out:=[]EngineOption{{ID:agentengine.NativeEngine,Enabled:true}};seenOpenCode:=false
 if a!=nil&&a.Registry!=nil{for _,r:=range a.Registry.Registrations(){if r.ID==agentengine.NativeEngine{continue};if r.ID==agentengine.OpenCodeEngine{seenOpenCode=true};item:=EngineOption{ID:r.ID,Enabled:r.Enabled&&a.available()&&!blocked};if !item.Enabled{item.Diagnostic="external engine unavailable or disabled by host policy"}else if a.DrainOnly{item.DrainOnly=true;item.Diagnostic="host drain-only: existing conversations and controls remain available"};out=append(out,item)}}
 if !seenOpenCode{out=append(out,EngineOption{ID:agentengine.OpenCodeEngine,Diagnostic:"OpenCode runtime integration not enabled"})};return out
}
func write(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func fail(w http.ResponseWriter,status int,code string){write(w,status,map[string]string{"error":code})}
func engineFailure(w http.ResponseWriter,e error){switch{case errors.Is(e,agentengine.ErrDisabled):fail(w,503,"engine_disabled");case errors.Is(e,agentengine.ErrScope),errors.Is(e,os.ErrNotExist):fail(w,404,"conversation_unavailable");case errors.Is(e,agentengine.ErrConflict):fail(w,409,"engine_binding_conflict");case errors.Is(e,agentengine.ErrUnsupported):fail(w,422,"capability_unsupported");case errors.Is(e,agentengine.ErrUnknownEngine):fail(w,400,"unknown_engine");default:fail(w,409,"engine_operation_unresolved")}}
func decode(w http.ResponseWriter,r *http.Request,out any)bool{r.Body=http.MaxBytesReader(w,r.Body,maxBody);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields();if e:=d.Decode(out);e!=nil{fail(w,400,"invalid_request");return false};var extra any;if e:=d.Decode(&extra);e!=io.EOF{fail(w,400,"invalid_request");return false};return true}

// ServeHTTP uses a distinct namespace; no request is ever rerouted to legacy
// Native handlers. SessionRef and Scope remain server-private.
func(a *API) beginControl(ctxRequest *http.Request,engine agentengine.Engine,ref agentengine.SessionRef,action agentengine.Action)(func(),error){
 admission,ok:=a.Runs.(agentengine.RunControlAdmission)
 if !ok{return nil,agentengine.ErrUnsupported}
 release,e:=admission.BeginControl(ctxRequest.Context(),engine,ref,action)
 if e!=nil{return nil,e};if release==nil{return nil,agentengine.ErrDisabled};return release,nil
}
func(a *API) ServeHTTP(w http.ResponseWriter,r *http.Request){
 if !a.available(){fail(w,503,"external_engine_disabled");return};if r.URL.Path==ExternalPrefix{a.catalog(w,r);return};if strings.HasPrefix(r.URL.Path,ExternalPrefix+"native-history/"){a.nativeHistory(w,r);return};if r.URL.Path==ExternalPrefix+"preference"{a.preference(w,r);return};if r.URL.Path==ExternalPrefix+"shares"||strings.HasPrefix(r.URL.Path,ExternalPrefix+"shares/"){a.sharedText(w,r);return};if !strings.HasPrefix(r.URL.Path,ExternalPrefix){fail(w,404,"not_found");return};parts:=strings.Split(strings.TrimPrefix(r.URL.Path,ExternalPrefix),"/");if len(parts)<1||len(parts)>2||!externalID.MatchString(parts[0]){fail(w,404,"not_found");return};id:=parts[0];action:=agentengine.ActionObserve
 if len(parts)==1&&r.Method==http.MethodPost{action=agentengine.ActionCreate}else if len(parts)==1&&r.Method==http.MethodGet{action=agentengine.ActionObserve}else if len(parts)==2&&r.Method==http.MethodGet&&(parts[1]=="events"||parts[1]=="capabilities"||parts[1]=="run"||parts[1]=="run-history"||parts[1]=="mcp-review"||parts[1]=="export"||parts[1]=="settled-history"||parts[1]=="share"||parts[1]=="queue"||parts[1]=="selection"){action=agentengine.ActionObserve}else if len(parts)==2&&r.Method==http.MethodPost{switch parts[1]{case "creation-receipt":action=agentengine.ActionCreate;case "messages","attachments","queue","queue-cancel","queue-control","queue-retry","queue-discard":action=agentengine.ActionSubmit;case "reconcile","share","continue","selection-receipt":action=agentengine.ActionObserve;case "interrupt":action=agentengine.ActionInterrupt;case "permission","mcp-review":action=agentengine.ActionPermission;case "form":action=agentengine.ActionForm;case "selection":action=agentengine.ActionSelection;default:fail(w,404,"not_found");return}}else{fail(w,405,"method_not_allowed");return}
 scope,e:=a.Scope(r,id,action);if e!=nil||scope.Validate()!=nil{fail(w,404,"conversation_unavailable");return}
 if action==agentengine.ActionCreate{if strings.HasPrefix(id,importConversationPrefix){fail(w,400,"reserved_import_conversation_id");return};var req struct{Engine agentengine.EngineID `json:"engine"`;Title string `json:"title"`;Model agentengine.ModelRef `json:"model"`;Agent string `json:"agent"`};if !decode(w,r,&req){return};if req.Engine==""||req.Engine==agentengine.NativeEngine||len(req.Title)>512{fail(w,400,"invalid_external_engine");return};engine,e:=a.Registry.Resolve(req.Engine);if e!=nil||engine==nil{if e==nil{e=agentengine.ErrScope};engineFailure(w,e);return};if old,e:=a.Bindings.Get(scope,id);e==nil&&old.Ref.Engine!=req.Engine{fail(w,409,"engine_binding_conflict");return}else if e!=nil&&!errors.Is(e,os.ErrNotExist){engineFailure(w,e);return};spec:=agentengine.SessionSpec{Scope:scope,ConversationID:id,Title:req.Title,Model:req.Model,Agent:req.Agent};var ref agentengine.SessionRef;recovering:=len(parts)==2;if recovering{reconciler,ok:=engine.(agentengine.CreationReconciler);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};var certainty agentengine.Certainty;ref,certainty,e=reconciler.ReconcileCreation(r.Context(),spec);if e==nil&&certainty==agentengine.NotAccepted{if _,be:=a.Bindings.Get(scope,id);!errors.Is(be,os.ErrNotExist){fail(w,409,"engine_binding_unresolved");return};write(w,200,map[string]any{"id":id,"engine":req.Engine,"certainty":certainty});return};if e==nil&&certainty!=agentengine.Accepted{fail(w,409,"engine_binding_unresolved");return}}else{ref,e=engine.CreateSession(r.Context(),spec)};if e!=nil{engineFailure(w,e);return};binding,e:=a.Bindings.Get(scope,id);if e!=nil||binding.Ref!=ref||ref.Engine!=req.Engine||ref.ConversationID!=id{fail(w,409,"engine_binding_unresolved");return};if recovering{write(w,200,map[string]any{"id":id,"engine":ref.Engine,"certainty":agentengine.Accepted})}else{write(w,201,map[string]any{"id":id,"engine":ref.Engine})};return}
 binding,e:=a.Bindings.Get(scope,id);if e!=nil{engineFailure(w,e);return};engine,e:=a.Registry.Resolve(binding.Ref.Engine);if e!=nil||engine==nil{if e==nil{e=agentengine.ErrScope};engineFailure(w,e);return}
 if len(parts)==2&&parts[1]=="continue"{a.continueSettled(w,r,id,scope,binding,engine);return}
 if len(parts)==2&&parts[1]=="share"{a.ownerShare(w,r,id,scope,binding,engine);return}
 // Queue operations use a distinct host port and never call engine.Submit
 // from this HTTP request. Sharing/import cannot substitute the binding.
 if len(parts)==2&&(parts[1]=="queue"||parts[1]=="queue-cancel"||parts[1]=="queue-control"||parts[1]=="queue-retry"||parts[1]=="queue-discard"){a.messageQueue(w,r,id,scope,binding,engine,parts[1]);return}
 switch action{
 case agentengine.ActionObserve:
 if len(parts)==2&&parts[1]=="reconcile"{
  var req struct{MessageID string `json:"message_id"`};if !decode(w,r,&req){return};if req.MessageID==""||len(req.MessageID)>200{fail(w,400,"invalid_message");return}
  if _,ok:=engine.(agentengine.SubmitReconciler);!ok{engineFailure(w,agentengine.ErrUnsupported);return}
  receipt,e:=a.Runs.Reconcile(r.Context(),engine,binding.Ref,req.MessageID)
  if e!=nil||receipt.Certainty!=agentengine.Accepted{write(w,409,map[string]string{"certainty":"unknown","error":"reconciliation_required"});return}
  current,e:=a.Scope(r,id,agentengine.ActionObserve);if e!=nil||current!=scope{fail(w,404,"conversation_unavailable");return}
  saved,e:=a.Bindings.Get(scope,id);if e!=nil||saved!=binding{fail(w,409,"engine_binding_conflict");return}
  write(w,200,map[string]string{"certainty":"accepted"});return
 }
 if len(parts)==2{switch parts[1]{case "events":a.events(w,r,id,scope,binding,engine);return;case "export":a.exportProjection(w,r,id,scope,binding,engine);return;case "settled-history":a.settledHistory(w,r,id,scope,binding,engine);return;case "run":
  inspector,ok:=a.Runs.(agentengine.PrimaryRunInspector);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
  view,e:=inspector.ActiveRun(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}
  if !a.liveObservation(w,r,id,scope,binding){return}
  write(w,200,map[string]any{"id":id,"run":view});return
 case "run-history":
  if r.URL.RawQuery!=""{fail(w,400,"invalid_request");return};inspector,ok:=a.Runs.(agentengine.RunHistoryInspector);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
  view,e:=inspector.RunHistory(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}
  result:=map[string]any{"id":id,"history":view}
  if a.Storage!=nil{storage,e:=a.Storage.ObserveStorage(r.Context(),binding.Ref);if e==nil{result["storage"]=storage}}
  if !a.liveObservation(w,r,id,scope,binding){return};write(w,200,result);return
 case "mcp-review":
  if a.Reviews==nil{engineFailure(w,agentengine.ErrUnsupported);return}
  reviews,e:=a.Reviews.ListReviews(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}
  if !a.liveObservation(w,r,id,scope,binding){return}
  write(w,200,map[string]any{"id":id,"reviews":reviews});return
 case "selection-receipt":
  if r.URL.RawQuery!=""{fail(w,400,"invalid_request");return};var req struct{OperationID string `json:"operation_id"`};if !decode(w,r,&req){return};if req.OperationID==""||len(req.OperationID)>200{fail(w,400,"invalid_selection");return};reader,ok:=engine.(agentengine.SelectionReceiptReader);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};certainty,e:=reader.ReadSelectionReceipt(r.Context(),binding.Ref,req.OperationID);if e!=nil{engineFailure(w,e);return};if certainty!=agentengine.Accepted&&certainty!=agentengine.NotAccepted&&certainty!=agentengine.Unknown{fail(w,409,"selection_outcome_unresolved");return};if !a.liveObservation(w,r,id,scope,binding){return};write(w,200,map[string]any{"id":id,"operation_id":req.OperationID,"certainty":certainty});return
 case "selection":if r.URL.RawQuery!=""{fail(w,400,"invalid_request");return};reader,ok:=engine.(agentengine.SelectionOptionsReader);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};options,e:=reader.SelectionOptions(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return};if !a.liveObservation(w,r,id,scope,binding){return};write(w,200,map[string]any{"id":id,"options":options});return
 case "capabilities":caps,e:=engine.Capabilities(r.Context(),scope);if e!=nil{engineFailure(w,e);return};if !a.liveObservation(w,r,id,scope,binding){return};write(w,200,map[string]any{"engine":binding.Ref.Engine,"capabilities":caps});return}}
 result,e:=engine.Snapshot(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return};if !a.liveObservation(w,r,id,scope,binding){return};write(w,200,map[string]any{"id":id,"engine":binding.Ref.Engine,"snapshot":result})
 case agentengine.ActionSubmit:
 if len(parts)==2&&parts[1]=="attachments"{
  if a.Attachments==nil{engineFailure(w,agentengine.ErrUnsupported);return}
  var input struct{Path string `json:"path"`};if !decode(w,r,&input){return}
  if input.Path==""||len(input.Path)>4096{fail(w,400,"invalid_attachment_source");return}
  item,e:=a.Attachments.StageAttachment(r.Context(),binding.Ref,input.Path);if e!=nil{engineFailure(w,e);return}
  write(w,201,map[string]any{"attachment":item});return
 }
 var req struct{MessageID string `json:"message_id"`;Text string `json:"text"`;Attachments []agentengine.AttachmentRef `json:"attachments"`};if !decode(w,r,&req){return};if req.MessageID==""||len(req.MessageID)>200||(strings.TrimSpace(req.Text)==""&&len(req.Attachments)==0)||len(req.Attachments)>16{fail(w,400,"invalid_message");return};receipt,e:=a.Runs.Submit(r.Context(),engine,binding.Ref,agentengine.SubmitRequest{MessageID:req.MessageID,Text:req.Text,Attachments:req.Attachments});// Explicit NOT_ACCEPTED is a positive non-dispatch receipt. Return it
 // successfully at the HTTP transport level so clients which throw on
 // non-2xx status do not lose the outcome classification. Never replay.
 if receipt.Certainty==agentengine.NotAccepted{write(w,200,map[string]string{"certainty":"not_accepted","error":"message_not_admitted"});return}
 if e!=nil||receipt.Certainty!=agentengine.Accepted{write(w,409,map[string]string{"certainty":"unknown","error":"reconciliation_required"});return}
 write(w,202,map[string]any{"certainty":receipt.Certainty})
 case agentengine.ActionPermission:
 if len(parts)==2&&parts[1]=="mcp-review"{
  if a.Reviews==nil{engineFailure(w,agentengine.ErrUnsupported);return}
  var req agentengine.MCPReviewDecision
  if !decode(w,r,&req){return};if req.ID==""||len(req.ID)>128||len(req.Fingerprint)!=64||req.Allow==nil||(*req.Allow&&!req.ConfirmResult){fail(w,400,"invalid_review_decision");return}
  if e:=a.Reviews.DecideReview(r.Context(),binding.Ref,req);e!=nil{engineFailure(w,e);return}
  write(w,200,map[string]string{"status":"review_recorded"});return
 }
 var req struct {RequestID string `json:"request_id"`; Fingerprint string `json:"fingerprint"`; Allow *bool `json:"allow"`}; if !decode(w,r,&req){return};if req.RequestID==""||len(req.RequestID)>128||len(req.Fingerprint)!=64||req.Allow==nil{fail(w,400,"invalid_permission_decision");return}; responder,ok:=engine.(agentengine.PermissionResponder);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};release,e:=a.beginControl(r,engine,binding.Ref,agentengine.ActionPermission);if e!=nil{engineFailure(w,e);return};defer release();if e:=responder.ReplyPermission(r.Context(),binding.Ref,agentengine.PermissionDecision{RequestID:req.RequestID,Fingerprint:req.Fingerprint,Allow:*req.Allow});e!=nil{engineFailure(w,e);return};write(w,202,map[string]string{"status":"permission_reply_accepted"})
 case agentengine.ActionForm:
 var req struct{FormID string `json:"form_id"`; Fingerprint string `json:"fingerprint"`; Answer map[string]json.RawMessage `json:"answer"`};if !decode(w,r,&req){return};if req.FormID==""||len(req.FormID)>128||len(req.Fingerprint)!=64||req.Answer==nil{fail(w,400,"invalid_form_answer");return};responder,ok:=engine.(agentengine.FormResponder);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};release,e:=a.beginControl(r,engine,binding.Ref,agentengine.ActionForm);if e!=nil{engineFailure(w,e);return};defer release();if e:=responder.ReplyForm(r.Context(),binding.Ref,agentengine.FormAnswer{FormID:req.FormID,Fingerprint:req.Fingerprint,Answer:req.Answer});e!=nil{engineFailure(w,e);return};write(w,202,map[string]string{"status":"form_reply_accepted"})
 case agentengine.ActionSelection:
 var req struct{OperationID string `json:"operation_id"`;Model agentengine.ModelRef `json:"model"`;Agent string `json:"agent"`};if !decode(w,r,&req){return};if req.OperationID==""||len(req.OperationID)>200||(req.Model==(agentengine.ModelRef{}))==(req.Agent==""){fail(w,400,"invalid_selection");return};switcher,ok:=engine.(agentengine.SelectionSwitcher);if !ok{engineFailure(w,agentengine.ErrUnsupported);return};release,e:=a.beginControl(r,engine,binding.Ref,agentengine.ActionSelection);if e!=nil{write(w,200,map[string]string{"status":"selection_not_admitted"});return};defer release();if e:=switcher.SwitchSelection(r.Context(),binding.Ref,agentengine.SelectionChange{OperationID:req.OperationID,Model:req.Model,Agent:req.Agent});e!=nil{engineFailure(w,e);return};write(w,202,map[string]string{"status":"selection_accepted"})
 case agentengine.ActionInterrupt:release,e:=a.beginControl(r,engine,binding.Ref,agentengine.ActionInterrupt);if e!=nil{engineFailure(w,e);return};defer release();if e:=engine.Interrupt(r.Context(),binding.Ref);e!=nil{engineFailure(w,e);return};write(w,202,map[string]string{"status":"interrupt_requested"})
 }
}
