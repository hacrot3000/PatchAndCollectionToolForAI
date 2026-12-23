package taskdeckbridge

import(
 "context"
 "net/http"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
)

// ShareAccess is supplied by trusted host authentication, not the browser.
// Named recipients must be resolved to active project member owner IDs.
type ShareAccess interface{
 Principal(*http.Request)(sharing.Principal,error)
 ResolveRecipient(*http.Request,string)(string,error)
}
func(a *API)sharePrincipal(w http.ResponseWriter,r *http.Request)(sharing.Principal,bool){
 if a.Shares==nil||a.ShareAccess==nil{engineFailure(w,agentengine.ErrUnsupported);return sharing.Principal{},false}
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return sharing.Principal{},false}
 p,e:=a.ShareAccess.Principal(r);if e!=nil{fail(w,404,"conversation_unavailable");return p,false};return p,true
}
func(a *API)liveSharePrincipal(w http.ResponseWriter,r *http.Request,prior sharing.Principal)bool{
 current,e:=a.ShareAccess.Principal(r);if e!=nil||current!=prior||r.Context().Err()!=nil{fail(w,404,"conversation_unavailable");return false};return true
}
func(a *API)ownerShare(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,engine agentengine.Engine){
 p,ok:=a.sharePrincipal(w,r);if !ok{return}
 if p.OwnerID!=scope.OwnerID||p.ProjectID!=scope.ProjectID||p.NativeUUID!=scope.NativeUUID{fail(w,404,"conversation_unavailable");return}
 source:=sharing.Source{ConversationID:id,Engine:binding.Ref.Engine}
 if r.Method==http.MethodGet{
  view,e:=a.Shares.Owner(r.Context(),p,source);if e!=nil{engineFailure(w,e);return}
  if !a.liveObservation(w,r,id,scope,binding)||!a.liveSharePrincipal(w,r,p){return};write(w,200,map[string]any{"sharing":view});return
 }
 if r.Method!=http.MethodPost{fail(w,405,"method_not_allowed");return}
 var req struct{
  Action string `json:"action"`
  ExpectedRevision uint64 `json:"expected_revision"`
  Confirm bool `json:"confirm_share"`
  Fingerprint string `json:"fingerprint"`
  Public bool `json:"public"`
  Usernames []string `json:"usernames"`
 }
 if !decode(w,r,&req){return}
 if req.Action=="revoke"{
  if req.Confirm||req.Fingerprint!=""||req.Public||len(req.Usernames)!=0{fail(w,400,"invalid_request");return}
  view,e:=a.Shares.Revoke(r.Context(),p,source,req.ExpectedRevision);if e!=nil{engineFailure(w,e);return}
  if !a.liveSharePrincipal(w,r,p){return};write(w,200,map[string]any{"sharing":view});return
 }
 if req.Action!="publish"||!req.Confirm||len(req.Fingerprint)!=64||len(req.Usernames)>64||(!req.Public&&len(req.Usernames)==0){fail(w,400,"explicit_share_confirmation_required");return}
 admission,ok:=a.Runs.(agentengine.SettledTextAdmission);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
 recipients:=[]string{}
 for _,name:=range req.Usernames{
  if strings.TrimSpace(name)==""||len(name)>256{fail(w,400,"invalid_recipient");return}
  recipient,e:=a.ShareAccess.ResolveRecipient(r,name);if e!=nil{fail(w,400,"invalid_recipient");return};recipients=append(recipients,recipient)
 }
 ctx,cancel:=context.WithTimeout(r.Context(),30*time.Second);defer cancel()
 history,e:=admission.ReadSettledHistory(ctx,engine,binding.Ref);if e!=nil{engineFailure(w,e);return}
 if history.Fingerprint!=req.Fingerprint{fail(w,409,"settled_history_changed");return}
 if !a.liveObservation(w,r,id,scope,binding)||!a.liveSharePrincipal(w,r,p){return}
 // The share is a fixed reviewed artifact, not a live pointer to an engine.
 view,e:=a.Shares.Publish(ctx,p,source,req.ExpectedRevision,sharing.ACL{Public:req.Public,Recipients:recipients},req.Fingerprint,history);if e!=nil{engineFailure(w,e);return}
 if !a.liveSharePrincipal(w,r,p){return};write(w,200,map[string]any{"sharing":view})
}
func(a *API)sharedText(w http.ResponseWriter,r *http.Request){
 p,ok:=a.sharePrincipal(w,r);if !ok{return}
 if r.Method==http.MethodPost&&strings.HasSuffix(r.URL.Path,"/import"){id:=strings.TrimSuffix(strings.TrimPrefix(r.URL.Path,ExternalPrefix+"shares/"),"/import");if id==""||strings.Contains(id,"/"){fail(w,404,"not_found");return};a.importSharedText(w,r,p,id);return}
 if r.Method!=http.MethodGet{fail(w,405,"method_not_allowed");return}
 if r.URL.Path==ExternalPrefix+"shares"{
  views,e:=a.Shares.List(r.Context(),p);if e!=nil{engineFailure(w,e);return}
  if !a.liveSharePrincipal(w,r,p){return};write(w,200,map[string]any{"shares":views});return
 }
 id:=strings.TrimPrefix(r.URL.Path,ExternalPrefix+"shares/")
 if id==""||strings.Contains(id,"/"){fail(w,404,"not_found");return}
 view,e:=a.Shares.Read(r.Context(),p,id);if e!=nil{engineFailure(w,e);return}
 if !a.liveSharePrincipal(w,r,p){return};write(w,200,map[string]any{"share":view})
}
