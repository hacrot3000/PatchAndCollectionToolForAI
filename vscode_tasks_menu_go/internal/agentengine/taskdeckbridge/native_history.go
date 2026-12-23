package taskdeckbridge

import(
 "context"
 "net/http"
 "regexp"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
)

var nativeHistoryID=regexp.MustCompile(`^[a-f0-9]{32}$`)
// Read from the existing owner-scoped Native journal under its host fence.
// This is not the Native agent loop, and cannot create or submit Native work.
type NativeHistoryReader interface{
 ReadNativeSettledHistory(context.Context,agentengine.Scope,string)(agentengine.SettledText,error)
}
func(a *API)nativeHistory(w http.ResponseWriter,r *http.Request){
 if a.NativeHistory==nil{engineFailure(w,agentengine.ErrUnsupported);return}
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,ExternalPrefix+"native-history/"),"/")
 if len(parts)<1||len(parts)>2||!nativeHistoryID.MatchString(parts[0]){fail(w,404,"not_found");return}
 source:=parts[0]
 if !(len(parts)==1&&r.Method==http.MethodGet||len(parts)==2&&parts[1]=="import"&&r.Method==http.MethodPost){fail(w,405,"method_not_allowed");return}
 scope,e:=a.Scope(r,source,agentengine.ActionObserve);if e!=nil||scope.Validate()!=nil{fail(w,404,"conversation_unavailable");return}
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel()
 var req struct{Engine agentengine.EngineID `json:"engine"`;Fingerprint string `json:"fingerprint"`;Confirm bool `json:"confirm_import"`}
 if r.Method==http.MethodPost{if !decode(w,r,&req){return};if !req.Confirm||len(req.Fingerprint)!=64||req.Engine==""||req.Engine==agentengine.NativeEngine{fail(w,400,"explicit_import_confirmation_required");return}}
 read:=func()(agentengine.SettledText,error){
  current,e:=a.Scope(r,source,agentengine.ActionObserve);if e!=nil||current!=scope{return agentengine.SettledText{},agentengine.ErrScope}
  text,e:=a.NativeHistory.ReadNativeSettledHistory(ctx,scope,source);if e!=nil{return agentengine.SettledText{},e}
  if e=sharing.ValidateText(text);e!=nil{return agentengine.SettledText{},e}
  current,e=a.Scope(r,source,agentengine.ActionObserve);if e!=nil||current!=scope{return agentengine.SettledText{},agentengine.ErrScope}
  return text,nil
 }
 history,e:=read();if e!=nil{engineFailure(w,e);return}
 if r.Method==http.MethodGet{write(w,200,map[string]any{"id":source,"history":history});return}
 if req.Fingerprint!=history.Fingerprint{fail(w,409,"settled_history_changed");return}
 target,e:=importedID(scope.ProjectID,scope.NativeUUID,scope.OwnerID,"native:"+source,history.Fingerprint,req.Engine);if e!=nil{engineFailure(w,e);return}
 check:=func()error{live,e:=read();if e!=nil{return e};if live.Fingerprint!=history.Fingerprint{return agentengine.ErrConflict};return nil}
 result,e:=a.createImportedConversation(r,ctx,target,sharing.Principal{ProjectID:scope.ProjectID,NativeUUID:scope.NativeUUID,OwnerID:scope.OwnerID},req.Engine,history,check);if e!=nil{engineFailure(w,e);return}
 write(w,201,result)
}
