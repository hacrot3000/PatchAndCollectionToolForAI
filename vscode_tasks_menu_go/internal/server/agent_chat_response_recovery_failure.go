package server

import (
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// This is advisory process-local telemetry only. It cannot authorize a
// provider retry, replay native work, or change the canonical journal.
type agentResponseRecoveryFailure struct {
 Revision uint64 `json:"-"`
 RunID string `json:"-"`
 Code string `json:"code"`
 Attempts int `json:"attempts"`
 NextAt time.Time `json:"next_at"`
}

var agentResponseRecoveryFailures=struct{
 sync.Mutex
 entries map[string]agentResponseRecoveryFailure
}{entries:make(map[string]agentResponseRecoveryFailure)}

func agentResponseRecoveryFailureFor(x agentchat.Session)*agentResponseRecoveryFailure{
 return agentResponseRecoveryFailureInScope(x.Workspace,x)
}
func (s *Server) agentResponseRecoveryFailureFor(x agentchat.Session)*agentResponseRecoveryFailure{
 return agentResponseRecoveryFailureInScope(s.agentRuntimeNamespace(x.Workspace),x)
}
func agentResponseRecoveryFailureInScope(scope string,x agentchat.Session)*agentResponseRecoveryFailure{
 if x.Status!="requesting_ai"||x.ProviderRun==nil{return nil}
 key:=agentRequestKey(scope,x.Owner,x.ID)
 agentResponseRecoveryFailures.Lock()
 defer agentResponseRecoveryFailures.Unlock()
 v,ok:=agentResponseRecoveryFailures.entries[key]
 if !ok||v.Revision!=x.Revision||v.RunID!=x.ProviderRun.ID{return nil}
 return &v
}

func agentRememberResponseRecoveryFailure(x agentchat.Session,err error){
 agentRememberResponseRecoveryFailureInScope(x.Workspace,x,err)
}
func (s *Server) agentRememberResponseRecoveryFailure(x agentchat.Session,err error){
 agentRememberResponseRecoveryFailureInScope(s.agentRuntimeNamespace(x.Workspace),x,err)
}
func agentRememberResponseRecoveryFailureInScope(scope string,x agentchat.Session,err error){
 if x.ProviderRun==nil||err==nil{return}
 key:=agentRequestKey(scope,x.Owner,x.ID)
 agentResponseRecoveryFailures.Lock()
 defer agentResponseRecoveryFailures.Unlock()
 entries:=agentResponseRecoveryFailures.entries
 v:=entries[key]
 if v.Revision!=x.Revision||v.RunID!=x.ProviderRun.ID{v=agentResponseRecoveryFailure{Revision:x.Revision,RunID:x.ProviderRun.ID}}
 if v.Attempts<6{v.Attempts++}
 delay:=30*time.Second*time.Duration(1<<uint(v.Attempts-1))
 if delay>5*time.Minute{delay=5*time.Minute}
 v.Code=agentchat.ProviderResponseSaveErrorCode(err)
 v.NextAt=time.Now().UTC().Add(delay)
 if _,ok:=entries[key];!ok&&len(entries)>=256{
  oldest:="";var at time.Time
  for k,entry:=range entries{if oldest==""||entry.NextAt.Before(at){oldest=k;at=entry.NextAt}}
  delete(entries,oldest)
 }
 entries[key]=v
}
