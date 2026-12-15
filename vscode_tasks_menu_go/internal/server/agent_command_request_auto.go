package server

import (
 "context"
 "errors"
 "sync"
 "regexp"
 "time"

 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// This is a one-shot live batch, not an Automation grant. The caller holds
// the usual conversation lease throughout. Restart never resumes auto-send.
type cerAutoKey struct{ Namespace,Owner,Lane,ID,Call string }
type cerAutoBatch struct{
 mu sync.Mutex
 id,digest string
 cancelled,sending,finished bool
}
type cerAutoContextKey struct{}
type cerAutoEarlyCancel struct{key cerAutoKey;id,digest string}
var cerAutoBatches=struct{
 sync.Mutex
 entries map[cerAutoKey]*cerAutoBatch
 early map[cerAutoEarlyCancel]time.Time
}{entries:map[cerAutoKey]*cerAutoBatch{},early:map[cerAutoEarlyCancel]time.Time{}}
var cerAutoID=regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
var errCERAutoCancelled=errors.New("automatic command batch cancelled")
func(s *Server) cerAutoKey(owner,lane,id,call string)cerAutoKey{
 return cerAutoKey{s.agentOwnerJournalRuntimeNamespace(),owner,lane,id,call}
}
func(s *Server) cerAutoScopeKey(scope commandrequest.Scope)cerAutoKey{
 if scope.RunID!=""{return s.cerAutoKey(scope.Owner,"run",scope.RunID,scope.CallID)}
 return s.cerAutoKey(scope.Owner,"session",scope.SessionID,scope.CallID)
}
func(s *Server) cerAutoStart(ctx context.Context,key cerAutoKey,id,digest string)(context.Context,*cerAutoBatch,func(),error){
 if !cerAutoID.MatchString(id)||digest==""{return ctx,nil,nil,errors.New("invalid batch identity")}
 cerAutoBatches.Lock();defer cerAutoBatches.Unlock()
 if cerAutoBatches.entries[key]!=nil{return ctx,nil,nil,errors.New("batch already active")}
 b:=&cerAutoBatch{id:id,digest:digest}
 // A Cancel arriving before registration must also prevent dispatch.
 early:=cerAutoEarlyCancel{key,id,digest}
 if expiry,ok:=cerAutoBatches.early[early];ok{b.cancelled=time.Now().Before(expiry);delete(cerAutoBatches.early,early)}
 cerAutoBatches.entries[key]=b
 return context.WithValue(ctx,cerAutoContextKey{},b),b,func(){
  b.mu.Lock();b.finished=true;b.mu.Unlock()
  cerAutoBatches.Lock();defer cerAutoBatches.Unlock()
  if cerAutoBatches.entries[key]==b{delete(cerAutoBatches.entries,key)}
 },nil
}
func(s *Server) cerAutoLookup(key cerAutoKey)*cerAutoBatch{
 cerAutoBatches.Lock();defer cerAutoBatches.Unlock()
 return cerAutoBatches.entries[key]
}
func(s *Server) cerAutoCancel(key cerAutoKey,id,digest string)string{
 cerAutoBatches.Lock()
 b:=cerAutoBatches.entries[key]
 if b==nil&&cerAutoID.MatchString(id)&&len(digest)==64{
  // Bounded, short-lived cancellation intent. It grants nothing and
  // cannot change another batch, an existing receipt or a completed Send.
  now:=time.Now()
  for k,expiry:=range cerAutoBatches.early{if !now.Before(expiry){delete(cerAutoBatches.early,k)}}
  if len(cerAutoBatches.early)<256{cerAutoBatches.early[cerAutoEarlyCancel{key,id,digest}]=now.Add(2*time.Minute)}
 }
 cerAutoBatches.Unlock()
 if b==nil||b.id!=id||b.digest!=digest{return "not_active"}
 b.mu.Lock();defer b.mu.Unlock()
 if b.sending||b.finished{return "too_late"}
 b.cancelled=true
 return "cancelled"
}
func(b *cerAutoBatch) stopped()bool{
 if b==nil{return false}
 b.mu.Lock();defer b.mu.Unlock()
 return b.cancelled
}
// Serialize cancel with the durable Begin of each block. Once Begin commits,
// that block is admitted and will finish normally; cancel cannot kill it.
func cerAutoBegin(ctx context.Context,begin func()error)error{
 b,_:=ctx.Value(cerAutoContextKey{}).(*cerAutoBatch)
 if b==nil{return begin()}
 b.mu.Lock();defer b.mu.Unlock()
 if b.cancelled||b.sending{return errCERAutoCancelled}
 return begin()
}
// Linearization point: once the owner-authorized Send is committed to
// admission, a later Cancel cannot retract it. Do not hold the lock during
// provider I/O. Errors leave the normal manual reconciliation path intact.
func(b *cerAutoBatch) commitSend()bool{
 b.mu.Lock();defer b.mu.Unlock()
 if b.cancelled||b.sending{return false}
 b.sending=true
 return true
}
func(s *Server) cerAutoView(base commandrequest.Scope,v map[string]any){
 b:=s.cerAutoLookup(s.cerAutoScopeKey(base))
 if b==nil{return}
 b.mu.Lock();defer b.mu.Unlock()
 if b.finished{return}
 v["auto_batch_id"]=b.id
 phase:="running"
 if b.cancelled{phase="cancelled"}else if b.sending{phase="sending"}
 v["auto_batch_phase"]=phase
}
