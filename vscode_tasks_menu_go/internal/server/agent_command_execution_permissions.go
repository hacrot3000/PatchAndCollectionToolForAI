package server

import (
 "encoding/json"
 "io"
 "net/http"
 "sort"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// A revoke-only endpoint: no generic standing authorization can be
// created here. The owner can revoke while a script holds the turn lease.
type cerStandingGrantView struct{
 ID string `json:"id"`
 TargetType string `json:"target_type"`
 ProfileID string `json:"profile_id,omitempty"`
 TargetLabel string `json:"target_label"`
}
func cerStandingGrantID(key cerStandingKey)string{
 raw,_:=json.Marshal(key)
 return agentchat.BodyDigest(raw)
}
func(s *Server) cerStandingSession(owner,id string)(agentchat.Session,error){
 if s.Config.SharedServerEnabled||owner!="local"{return agentchat.Session{},agentchat.ErrNotFound}
 store,err:=s.agentChatStore();if err!=nil{return agentchat.Session{},err}
 x,err:=store.Get(id,owner)
 if err!=nil{return x,err}
 if x.Workspace!=s.agentOwnerWorkspace()||x.Workspace!=s.Workspace{return x,agentchat.ErrNotFound}
 return x,nil
}
func(s *Server) cerStandingMatchesSession(key cerStandingKey,x agentchat.Session)bool{
 return key.Namespace==s.agentRuntimeNamespace(s.Workspace)&&key.Owner==x.Owner&&key.Project==x.ProjectID&&key.Session==x.ID
}
func(s *Server) cerStandingList(x agentchat.Session)[]cerStandingGrantView{
 out:=make([]cerStandingGrantView,0)
 cerStanding.Lock();defer cerStanding.Unlock()
 for key:=range cerStanding.grants{
  if s.cerStandingMatchesSession(key,x){out=append(out,cerStandingGrantView{ID:cerStandingGrantID(key),TargetType:key.TargetType,ProfileID:key.Profile,TargetLabel:key.Label})}
 }
 sort.Slice(out,func(i,j int)bool{
  if out[i].TargetType!=out[j].TargetType{return out[i].TargetType<out[j].TargetType}
  if out[i].TargetLabel!=out[j].TargetLabel{return out[i].TargetLabel<out[j].TargetLabel}
  return out[i].ID<out[j].ID
 })
 return out
}
func(s *Server) cerStandingRevoke(x agentchat.Session,id string,all bool){
 cerStanding.Lock();defer cerStanding.Unlock()
 for key:=range cerStanding.grants{
  if s.cerStandingMatchesSession(key,x)&&(all||cerStandingGrantID(key)==id){delete(cerStanding.grants,key)}
 }
}
func(s *Server) agentCommandExecutionPermissionsAPI(w http.ResponseWriter,r *http.Request,id string){
 w.Header().Set("Cache-Control","no-store")
 if r.Method!=http.MethodGet&&r.Method!=http.MethodDelete{http.Error(w,"method not allowed",405);return}
 owner,authorized:=s.commandReviewOwner(w,r);if !authorized{return}
 if s.Config.SharedServerEnabled||owner!="local"{http.Error(w,"automatic command permissions are local-owner only",403);return}
 x,err:=s.cerStandingSession(owner,id)
 if err!=nil{http.Error(w,"conversation unavailable",404);return}
 if r.Method==http.MethodDelete{
  var req struct{All bool `json:"all"`;GrantID string `json:"grant_id,omitempty"`}
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));dec.DisallowUnknownFields()
  var extra any
  if dec.Decode(&req)!=nil||dec.Decode(&extra)!=io.EOF||req.All==(req.GrantID!="")||(!req.All&&len(req.GrantID)!=64){http.Error(w,"specify all or one exact grant",400);return}
  // No turn lease: revocation linearizes against automatic Begin and Send.
  s.cerStandingRevoke(x,req.GrantID,req.All)
 }
 writeJSON(w,200,map[string]any{"enabled":x.CommandRequestEnabled&&!x.Archived,"grants":s.cerStandingList(x)})
}
