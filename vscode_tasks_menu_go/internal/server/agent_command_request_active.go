package server

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "sync"

 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Active entries are process-local cancellation handles only, not execution
// authority. Durable Begin plus the cross-daemon turn lease remain authoritative.
type cerActiveKey struct{ Namespace,Owner,Session,Call,Block,Digest string }
type cerActive struct{ ctx context.Context; cancel context.CancelFunc; console *commandrequest.Console }
var cerActiveExecutions=struct{
 sync.Mutex
 entries map[cerActiveKey]*cerActive
}{entries:map[cerActiveKey]*cerActive{}}

func(s *Server) cerKey(e commandrequest.Entry)cerActiveKey{
 return cerActiveKey{s.agentRuntimeNamespace(e.Scope.Workspace),e.Scope.Owner,e.Scope.SessionID,e.Scope.CallID,e.Block.ID,e.ApprovalDigest}
}
func(s *Server) cerRegister(parent context.Context,e commandrequest.Entry)(context.Context,func()bool,error){
 k:=s.cerKey(e)
 cerActiveExecutions.Lock()
 defer cerActiveExecutions.Unlock()
 if e.Status!=commandrequest.Running||e.ApprovalDigest==""||cerActiveExecutions.entries[k]!=nil{return nil,nil,errors.New("active command registration refused")}
 ctx,cancel:=context.WithCancel(parent)
 a:=&cerActive{ctx:ctx,cancel:cancel,console:&commandrequest.Console{}}
 cerActiveExecutions.entries[k]=a
 return commandrequest.WithLiveConsole(ctx,a.console),func()bool{
  cerActiveExecutions.Lock()
  stopped:=ctx.Err()!=nil
  if cerActiveExecutions.entries[k]==a{delete(cerActiveExecutions.entries,k)}
  cerActiveExecutions.Unlock()
  cancel()
  return stopped
 },nil
}
func(s *Server) cerActiveState(e commandrequest.Entry)(active,stopping bool){
 cerActiveExecutions.Lock()
 defer cerActiveExecutions.Unlock()
 a:=cerActiveExecutions.entries[s.cerKey(e)]
 return a!=nil,a!=nil&&a.ctx.Err()!=nil
}
func(s *Server) cerCancel(e commandrequest.Entry)bool{
 cerActiveExecutions.Lock()
 defer cerActiveExecutions.Unlock()
 a:=cerActiveExecutions.entries[s.cerKey(e)]
 if a==nil{return false}
 // An explicit legacy per-command stop also revokes a combined batch.
 // Normally its control is hidden while auto-send is active.
 if b:=s.cerAutoLookup(s.cerAutoScopeKey(e.Scope));b!=nil{b.mu.Lock();if !b.sending{b.cancelled=true};b.mu.Unlock()}
 a.cancel()
 return true
}

// Cancel must not wait for the execution's turn lease. It can only signal a
// matching process-local handle after re-reading the exact durable RUNNING
// entry under the owner-scoped Store lock. Never infer a PID or kill by name.
func(s *Server) agentCommandRequestCancelAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 w.Header().Set("Cache-Control","no-store")
 owner,authorized:=s.commandReviewOwner(w,r);if !authorized{return}
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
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
 if d.Decode(&a)!=nil||d.Decode(&extra)!=io.EOF||!a.ConfirmCancel{http.Error(w,"explicit cancellation confirmation required",400);return}
 if a.BatchID!=""{
  if !cerAutoID.MatchString(a.BatchID)||len(a.ArgumentsSHA256)!=64||a.BlockID!=""||a.ApprovalDigest!=""{http.Error(w,"invalid batch cancellation",400);return}
  if !s.Config.SharedServerEnabled{
   if _,err:=s.cerStandingSession(owner,id);err!=nil{http.Error(w,"conversation unavailable",404);return}
  }
  phase,revoked:=s.cerStandingCancelBatch(owner,id,s.cerAutoKey(owner,"session",id,callID),a.BatchID,a.ArgumentsSHA256)
  writeJSON(w,200,map[string]any{"auto_batch_phase":phase,"auto_execute_revoked":revoked});return
 }
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"journal unavailable",503);return}
 x,err:=store.Get(id,owner);if err!=nil{http.Error(w,"conversation unavailable",404);return}
 _,err=s.commandRequestBase(x,callID);if err!=nil{http.Error(w,"command scope unavailable",409);return}
 j,err:=store.ReadCommandRequest(id,x.Owner,callID)
 if err!=nil||j.Ledger.Revision!=a.Revision||j.ArgumentsSHA256!=a.ArgumentsSHA256{http.Error(w,"execution changed; refresh",409);return}
 e,ok:=commandRequestEntry(j,a.BlockID)
 if !ok||e.Status!=commandrequest.Running||e.ApprovalDigest!=a.ApprovalDigest||!s.cerCancel(e){
  http.Error(w,"exact active execution unavailable; refresh or reconcile",409);return
 }
 writeJSON(w,200,map[string]any{"cancel_requested":true,"note":"Cancellation signal requested. Wait for receipt; remote/detached process termination is not guaranteed."})
}

func(s *Server) cerLocalLiveTail(e commandrequest.Entry)(commandrequest.LiveConsoleTail,bool){
 cerActiveExecutions.Lock()
 a:=cerActiveExecutions.entries[s.cerKey(e)]
 cerActiveExecutions.Unlock()
 if a==nil||e.Status!=commandrequest.Running||a.console==nil{return commandrequest.LiveConsoleTail{},false}
 return a.console.LiveTail(),true
}

// The browser explicitly opts into one block's preview. Only the existing
// authenticated, owner-scoped journal GET reaches this helper. No raw output
// is added to AI history, and no executor or provider is triggered.
func(s *Server) cerAddLiveTail(r *http.Request,j agentchat.CommandRequestJournal,view map[string]any)map[string]any{
 id:=r.URL.Query().Get("live_console")
 if r.Method!=http.MethodGet||id==""{return view}
 e,ok:=commandRequestEntry(j,id)
 if !ok||e.Status!=commandrequest.Running{return view}
 if s.sharedCERAdmission(r.Context(),e.Scope.Owner,e.Block.Target)!=nil{return view}
 var tail commandrequest.LiveConsoleTail
 if e.Scope.SharedProjectID!=""{
  if !s.Config.SharedServerEnabled{return view}
  client,err:=s.sharedCERClient();if err!=nil{return view}
  tail,err=client.LiveTail(r.Context(),e,e.Scope);if err!=nil{return view}
 }else{
  if s.Config.SharedServerEnabled||e.Scope.Owner!="local"{return view}
  tail,ok=s.cerLocalLiveTail(e);if !ok{return view}
 }
 view["live_console_block"]=id
 view["live_console"]=tail
 return view
}
