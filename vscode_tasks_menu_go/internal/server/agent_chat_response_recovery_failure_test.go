package server

import (
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentResponseRecoveryFailureBackoffBoundToRevision(t *testing.T){
 x,err:=agentchat.NewSession("local",t.TempDir(),"project","provider","model",agentchat.Stateless)
 if err!=nil{t.Fatal(err)}
 x.Status="requesting_ai"
 x.Revision=1
 x.ProviderRun=&agentchat.ProviderRun{ID:"r1-e1"}
 key:=agentRequestKey(x.Workspace,x.Owner,x.ID)
 defer func(){agentResponseRecoveryFailures.Lock();delete(agentResponseRecoveryFailures.entries,key);agentResponseRecoveryFailures.Unlock()}()
 agentRememberResponseRecoveryFailure(x,agentchat.ErrInvalidSession)
 v:=agentResponseRecoveryFailureFor(x)
 if v==nil||v.Code!="invalid_session_projection"||v.Attempts!=1||!v.NextAt.After(time.Now()){t.Fatalf("missing backoff: %+v",v)}
 for i:=0;i<20;i++{agentRememberResponseRecoveryFailure(x,agentchat.ErrInvalidSession)}
 v=agentResponseRecoveryFailureFor(x)
 if v==nil||v.Attempts!=6||time.Until(v.NextAt)>5*time.Minute{t.Fatalf("unbounded backoff: %+v",v)}
 x.Revision++
 if agentResponseRecoveryFailureFor(x)!=nil{t.Fatal("stale recovery failure leaked into new revision")}
}
