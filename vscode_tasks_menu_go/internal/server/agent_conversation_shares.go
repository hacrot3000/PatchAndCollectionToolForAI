package server

import (
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

func(s *Server) agentConversationSharesAPI(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if !s.Config.SharedServerEnabled{http.NotFound(w,r);return}
 if !s.agentSharedChatPrincipalAllowed(w,r){return}
 owner:=aiPlanOwner(r)
 check:=func(permission string)bool{
  if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{return false}
  return s.agentLivePermissionAdmission(r.Context(),owner,permission)==nil
 }
 if !check(identity.PermissionSettingsRead){http.Error(w,"shared transcript access denied",403);return}
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"conversation storage unavailable",503);return}
 path:=strings.TrimPrefix(r.URL.Path,"/api/agent/shares")
 if path==""||path=="/"{
  if r.Method!=http.MethodGet{http.Error(w,"method not allowed",405);return}
  items,err:=store.ListSharedConversations(owner);if err!=nil{http.Error(w,"shared conversation list unavailable",503);return}
  if !check(identity.PermissionSettingsRead){http.Error(w,"shared transcript access revoked",403);return}
  writeJSON(w,200,map[string]any{"conversations":items});return
 }
 id:=strings.TrimPrefix(path,"/")
 if id==""||strings.Contains(id,"/"){http.NotFound(w,r);return}
 if r.Method==http.MethodPut{
  if !s.requireSharedActionPermission(w,r,identity.PermissionSettingsWrite,"agent.share.update",id){return}
  var req struct{
   Public bool `json:"public"`
   Usernames []string `json:"usernames"`
   ExpectedRevision uint64 `json:"expected_revision"`
   Confirm bool `json:"confirm_share"`
  }
  if !decodeAgentShareRequest(w,r,&req){return}
  if len(req.Usernames)>64||((req.Public||len(req.Usernames)>0)&&!req.Confirm){http.Error(w,"explicit transcript sharing consent required",400);return}
  // Check ownership before membership lookup. Only authenticated project
  // members named by the owner may be granted a private share.
  if _,err=store.Get(id,owner);err!=nil{http.NotFound(w,r);return}
  principal,_:=PrincipalFromContext(r.Context())
  recipients:=make([]string,0,len(req.Usernames))
  for _,name:=range req.Usernames{
   user,e:=s.Identity.UserByUsername(r.Context(),strings.TrimSpace(name))
   if e!=nil||!user.Enabled{http.Error(w,"recipient is not an active project member",400);return}
   member,e:=s.Identity.ProjectMember(r.Context(),principal.ProjectID,user.ID)
   if e!=nil||!member.Enabled||user.ID==principal.UserID{http.Error(w,"recipient is not another active project member",400);return}
   recipients=append(recipients,"user:"+string(user.ID))
  }
  if !check(identity.PermissionSettingsWrite){http.Error(w,"sharing authority revoked",403);return}
  share,e:=store.SetConversationSharing(id,owner,req.ExpectedRevision,req.Public,recipients)
  if errors.Is(e,agentchat.ErrNotFound){http.NotFound(w,r);return}
  if e!=nil{http.Error(w,"sharing change rejected; refresh and retry",409);return}
  writeJSON(w,200,map[string]any{"sharing":share});return
 }
 if r.Method!=http.MethodGet&&r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 source,err:=store.GetSharedConversation(id,owner);if err!=nil{http.NotFound(w,r);return}
 // Restore exact archived history when bounded and independently verified.
 // A partial archive view is labeled and never silently imported.
 history:=source.History
 complete:=source.HistoryArchiveParts==0&&source.PatchArchiveParts==0
 if !complete&&source.HistoryArchiveParts<=16&&source.PatchArchiveParts<=16{
  restored,_,_,reason,e:=store.RestoreOrderedHistory(source)
  if e==nil&&reason=="complete"&&restored.HistoryArchiveParts==0&&restored.PatchArchiveParts==0{history=restored.History;complete=true}
 }
 runs,e:=s.completedAgentRuns(source.Owner,source.ID)
 if e!=nil{http.Error(w,"conversation run history unavailable",409);return}
 for _,record:=range runs{
  // Unified histories are merged using the existing verified terminal
  // projection; don't transfer an active, queued, or waiting execution.
  switch record.Status{case agentrun.Completed,agentrun.Failed,agentrun.Stopped,agentrun.Interrupted:default:complete=false}
 }
 history=completedAgentRunHistory(history,runs,source.ID)
 // Recheck ACL and journal revision after loading archive/run data.
 current,e:=store.GetSharedConversation(id,owner)
 if e!=nil{http.NotFound(w,r);return}
 if current.Revision!=source.Revision||current.Sharing.Revision!=source.Sharing.Revision{http.Error(w,"conversation changed; refresh",409);return}
 canContinue:=complete&&source.Owner!=owner&&!agentchat.HasUnresolvedWork(source)&&source.PendingUserTurn==nil
 if source.ProviderRun!=nil{switch source.ProviderRun.Phase{case "completed","acknowledged","failed","cancelled":default:canContinue=false}}
 if r.Method==http.MethodGet{
  if !check(identity.PermissionSettingsRead){http.Error(w,"shared transcript access revoked",403);return}
  writeJSON(w,200,map[string]any{"id":source.ID,"title":source.Title,"owner":source.Owner,"revision":source.Revision,"sharing_revision":source.Sharing.Revision,"public":source.Sharing.Public,"history_complete":complete,"can_continue":canContinue,"history":agentchat.SharedTranscript(history),"read_only":true})
  return
 }
 if !s.requireSharedActionPermission(w,r,identity.PermissionSettingsWrite,"agent.share.continue",id){return}
 var req struct{
  ProviderID string `json:"provider_id"`
  ModelID string `json:"model_id"`
  ExpectedRevision uint64 `json:"expected_revision"`
  ExpectedSharingRevision uint64 `json:"expected_sharing_revision"`
  Confirm bool `json:"confirm_import"`
 }
 if !decodeAgentShareRequest(w,r,&req){return}
 if !req.Confirm||req.ExpectedRevision!=source.Revision||req.ExpectedSharingRevision!=source.Sharing.Revision||!canContinue{
  http.Error(w,"only a complete, settled shared transcript can be continued; refresh and resolve active work first",409);return
 }
 if source.ProviderRun!=nil{
  switch source.ProviderRun.Phase{case "completed","acknowledged","failed","cancelled":default:http.Error(w,"source provider delivery unresolved",409);return}
 }
 providers,e:=s.agentChatProviders();if e!=nil{http.Error(w,"recipient provider registry unavailable",503);return}
 p,e:=providers.Get(owner,req.ProviderID);if e!=nil{http.Error(w,"configure your own provider first",400);return}
 if _,ok:=p.FindModel(req.ModelID);!ok{http.Error(w,"recipient model not configured",400);return}
 key,e:=s.agentProviderGetKey(owner,p.ID);if e!=nil||len(key)==0{http.Error(w,"configure your own API key first",409);return}
 for i:=range key{key[i]=0}
 // ACL and source revision are rechecked atomically with recipient creation.
 if !check(identity.PermissionSettingsRead)||!check(identity.PermissionSettingsWrite){http.Error(w,"shared import authority revoked",403);return}
 x,e:=store.AcceptSharedContinuation(source,history,owner,p.ID,req.ModelID,agentSessionLimit)
 if e!=nil{http.Error(w,"cannot import complete transcript; share may have changed or recipient limit reached; original retained",409);return}
 writeJSON(w,201,map[string]any{"conversation_id":x.ID,"source_id":source.ID,"source_retained":true,"execution_enabled":false})
}
func decodeAgentShareRequest(w http.ResponseWriter,r *http.Request,dst any)bool{
 decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10));decoder.DisallowUnknownFields()
 if decoder.Decode(dst)!=nil{http.Error(w,"invalid share request",400);return false}
 var extra any
 if !errors.Is(decoder.Decode(&extra),io.EOF){http.Error(w,"exactly one share object required",400);return false}
 return true
}
