package server

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/http/httptest"
 "reflect"
 "strings"
 "time"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

type agentMessageQueueContextKey struct{}

func agentQueueReady(x agentchat.Session)bool{
 if x.Archived||x.PendingUserTurn!=nil||agentchat.HasUnresolvedWork(x){return false}
 switch x.Status{case "created","ready","completed":default:return false}
 return x.ProviderRun==nil||x.ProviderRun.Phase=="completed"
}
func agentQueueView(q agentchat.MessageQueue)map[string]any{
 entries:=make([]map[string]any,0,len(q.Entries))
 for _,e:=range q.Entries{
  entries=append(entries,map[string]any{"id":e.ID,"message":e.Message,"attachment_count":len(e.Attachments),"priority":e.Priority,"state":e.State,"provider_id":e.ProviderID,"model_id":e.ModelID})
 }
 return map[string]any{"revision":q.Revision,"mode":q.Mode,"paused":q.Paused,"entries":entries}
}
func agentQueueAttachmentWire(items []agentchat.QueuedMessageAttachment)[]agentAttachment{
 out:=make([]agentAttachment,0,len(items))
 for _,a:=range items{out=append(out,agentAttachment{Name:a.Name,MIME:a.MIME,Text:a.Text})}
 return out
}
func(s *Server) agentChatMessageQueueAPI(w http.ResponseWriter,r *http.Request,id string){
 owner:=aiPlanOwner(r)
 if s.Config.SharedServerEnabled{
  if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{http.Error(w,"verified login required",403);return}
  if s.agentLivePermissionAdmission(r.Context(),owner,agentMessageIOPermissions()...)!=nil{http.Error(w,"message queue access denied",403);return}
 }
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"message queue unavailable",500);return}
 x,err:=store.Get(id,owner);if err!=nil||x.Workspace!=s.Workspace{http.Error(w,"conversation not found",404);return}
 w.Header().Set("Cache-Control","no-store")
 if r.Method==http.MethodGet{
  q,e:=store.GetMessageQueue(id,owner);if e!=nil{http.Error(w,"message queue unavailable",500);return}
  writeJSON(w,200,agentQueueView(q));return
 }
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 raw,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,agentMessageBodyLimit));if err!=nil||!utf8.Valid(raw){http.Error(w,"invalid queue request",400);return}
 var a struct{
  Action string `json:"action"`
  ID string `json:"id,omitempty"`
  Mode string `json:"mode,omitempty"`
  Message string `json:"message,omitempty"`
  Attachments []agentAttachment `json:"attachments,omitempty"`
  ProviderID string `json:"provider_id,omitempty"`
  ModelID string `json:"model_id,omitempty"`
  ReasoningEffort string `json:"reasoning_effort,omitempty"`
  Priority bool `json:"priority,omitempty"`
  ConfirmExternal bool `json:"confirm_external,omitempty"`
 }
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&a)!=nil||d.Decode(new(any))!=io.EOF{http.Error(w,"invalid queue action",400);return}
 if x.Archived{http.Error(w,"conversation archived",409);return}
 if a.Action=="dispatch"{
  s.agentDispatchMessageQueue(w,r.Context(),store,x);return
 }
 var entry agentchat.QueuedMessage
 if a.Action=="enqueue"{
  if !a.ConfirmExternal||!agentchat.ValidQueuedMessageID(a.ID){http.Error(w,"explicit queue consent and request ID required",400);return}
  a.Message=strings.TrimSpace(a.Message)
  if a.Message==""||len(a.Message)>agentMessageTextLimit||strings.ContainsRune(a.Message,0){http.Error(w,"invalid queued message length",400);return}
  if _,e:=agentAttachmentContext(a.Attachments);e!=nil{http.Error(w,e.Error(),400);return}
  p,m,effort,e:=s.agentResolveTurnModel(owner,&x,a.ProviderID,a.ModelID,a.ReasoningEffort)
  if e!=nil||(a.ProviderID!=""&&p.ID!=a.ProviderID)||(a.ModelID!=""&&m.ID!=a.ModelID){http.Error(w,"queued provider selection unavailable or changed",409);return}
  if s.ConnectionSecrets==nil{http.Error(w,"credential store unavailable",503);return}
  key,e:=s.agentProviderGetKey(owner,p.ID);if e!=nil||len(key)==0{http.Error(w,"provider credential unavailable",503);return}
  entry=agentchat.QueuedMessage{ID:a.ID,Message:a.Message,ProviderID:p.ID,ModelID:m.ID,ReasoningEffort:effort,
   ConfigVersion:agentchat.RunProviderConfigVersion(p,m),CredentialFingerprint:agentchat.RunCredentialFingerprint(key),
   Priority:a.Priority,State:"queued",QueuedAt:time.Now().UTC()}
  for _,v:=range a.Attachments{entry.Attachments=append(entry.Attachments,agentchat.QueuedMessageAttachment{Name:strings.TrimSpace(v.Name),MIME:strings.ToLower(strings.TrimSpace(v.MIME)),Text:v.Text})}
 }
 // A crash before PREPARED can leave a claimed entry. Only an explicit
 // owner action with the turn lease can reset/remove that abandoned claim.
 var recoveryLease func()
 if a.Action=="promote"||a.Action=="remove"{
  q,e:=store.GetMessageQueue(id,owner);if e!=nil{http.Error(w,"message queue unavailable",500);return}
  for _,v:=range q.Entries{if v.ID==a.ID&&v.State=="dispatching"{
   unlock,ok:=s.lockAgentTurn(owner,id);if !ok{http.Error(w,"message is being admitted; retry after the turn releases",409);return}
   recoveryLease=unlock;defer recoveryLease();break
  }}
 }
 q,err:=store.EditMessageQueue(id,owner,func(q *agentchat.MessageQueue,current agentchat.Session)(bool,error){
  switch a.Action{
  case "mode":
   if a.Mode!="send"&&a.Mode!="queue"{return false,errors.New("invalid send mode")}
   if q.Mode==a.Mode{return false,nil};q.Mode=a.Mode;return true,nil
  case "pause","resume":
   paused:=a.Action=="pause";if q.Paused==paused{return false,nil};q.Paused=paused;return true,nil
  case "enqueue":
   for _,id:=range q.Admitted{if id==entry.ID{return false,nil}}
   if current.LastRequestKey==entry.ID{return false,nil}
   for _,h:=range current.History{if h.Type=="user"&&h.UserRequestID==entry.ID{return false,nil}}
   for _,old:=range q.Entries{if old.ID==entry.ID{
    if old.Message!=entry.Message||!reflect.DeepEqual(old.Attachments,entry.Attachments)||old.ProviderID!=entry.ProviderID||old.ModelID!=entry.ModelID||old.ReasoningEffort!=entry.ReasoningEffort{return false,errors.New("request ID reused with different message")}
    return false,nil
   }}
   if len(q.Entries)>=agentchat.MaxMessageQueueEntries{return false,errors.New("message queue is full (16 messages)")}
   q.Insert(entry);if entry.Priority{q.Paused=false};return true,nil
  case "promote","remove":
   for i,v:=range q.Entries{if v.ID==a.ID{
    if v.State=="dispatching"&&recoveryLease==nil{return false,errors.New("message is being admitted")}
    if a.Action=="promote"&&v.Priority&&v.State=="queued"{if q.Paused{q.Paused=false;return true,nil};return false,nil}
    q.Entries=append(q.Entries[:i],q.Entries[i+1:]...)
    if a.Action=="promote"{v.Priority=true;v.State="queued";q.Insert(v);q.Paused=false}
    return true,nil
   }}
   return false,nil // repeated remove/promote after durable admission
  default:return false,errors.New("invalid queue action")
  }
 })
 if err!=nil{http.Error(w,"message queue update refused: "+agentchat.SafeProviderText(err.Error()),409);return}
 writeJSON(w,200,agentQueueView(q))
}

// Dispatch uses the same authenticated message admission and provider lease.
// The queue is never a second provider execution lane.
func(s *Server) agentDispatchMessageQueue(w http.ResponseWriter,ctx context.Context,store *agentchat.Store,x agentchat.Session){
 if !agentQueueReady(x)||s.agentConversationRequiresRunContinuation(x.Owner,x.ID){writeJSON(w,200,map[string]any{"dispatched":false});return}
 q,err:=store.GetMessageQueue(x.ID,x.Owner);if err!=nil{http.Error(w,"message queue unavailable",409);return}
 e,ok:=q.Next();if !ok{writeJSON(w,200,map[string]any{"dispatched":false});return}
 raw,err:=json.Marshal(map[string]any{"message":e.Message,"attachments":agentQueueAttachmentWire(e.Attachments),"confirm_external":true,"expected_revision":x.Revision,"request_id":e.ID,"provider_id":e.ProviderID,"model_id":e.ModelID,"reasoning_effort":e.ReasoningEffort})
 if err!=nil{http.Error(w,"cannot encode queued message",400);return}
 req:=httptest.NewRequest(http.MethodPost,"/api/agent/sessions/"+x.ID+"/messages",bytes.NewReader(raw)).WithContext(context.WithValue(ctx,agentMessageQueueContextKey{},e.ID))
 s.agentChatAuthorizedMessage(w,req,x.ID,x.Owner,false)
}
// Called under the existing turn lease, before staging any provider request.
func agentClaimMessageQueue(store *agentchat.Store,x agentchat.Session,requestID string)(agentchat.QueuedMessage,error){
 var entry agentchat.QueuedMessage
 _,err:=store.EditMessageQueue(x.ID,x.Owner,func(q *agentchat.MessageQueue,current agentchat.Session)(bool,error){
  next,ok:=q.Next()
  if !ok||next.ID!=requestID||current.Revision!=x.Revision||!agentQueueReady(current){return false,agentchat.ErrStaleRevision}
  entry=next;q.Entries[0].State="dispatching";return true,nil
 })
 return entry,err
}
func agentFinishMessageQueueClaim(store *agentchat.Store,owner,id,requestID string){
 // Edit reconciles canonical admission first. If the message never entered
 // history, leave it explicitly blocked; do not loop on a permanent failure.
 _,_=store.EditMessageQueue(id,owner,func(q *agentchat.MessageQueue,_ agentchat.Session)(bool,error){
  for i,v:=range q.Entries{if v.ID==requestID&&v.State=="dispatching"{q.Entries[i].State="blocked";return true,nil}}
  return false,nil
 })
}
func(s *Server) agentMessageQueueWorker(ctx context.Context,store *agentchat.Store,id string)bool{
 if s.Config.SharedServerEnabled||ctx.Err()!=nil{return false}
 x,err:=store.Get(id,"local");if err!=nil||!agentQueueReady(x){return false}
 q,err:=store.GetMessageQueue(id,"local");if err!=nil{return true}
 if _,ok:=q.Next();!ok{return len(q.Entries)>0&&!q.Paused}
 s.agentDispatchMessageQueue(httptest.NewRecorder(),ctx,store,x)
 return true
}

func agentMessageQueueNeedsWork(store *agentchat.Store,x agentchat.Session)bool{
 if !agentQueueReady(x){return false}
 q,e:=store.GetMessageQueue(x.ID,x.Owner);if e!=nil{return false}
 _,ok:=q.Next();return ok
}
