package server

import (
 "context"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestStrandedToolStatusRecoversPendingPatchAfterCollectionGrant(t *testing.T){
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 off:=false;x.AutoCollection=&off;x.AutoPatch=true;x.Status="tool_unknown"
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if agentStrandedToolStatus(x)!="waiting_tool"||!agentAutoFeedbackNeedsWork(x){t.Fatal("stranded proposal not recoverable")}
 // Grant read permission independently, preserving the pending Patch.
 x,err=store.UpdateAutomation(id,"local",s.Workspace,x.Revision,"collection",true,"");if err!=nil{t.Fatal(err)}
 s.reconcileAgentSession(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Status!="waiting_tool"||x.ToolCalls[0].Status!="pending"||!agentPatchHasNoNativeAttempt(x.ToolCalls[0]){t.Fatalf("unsafe recovery: %+v",x.ToolCalls)}
 if _,ok:=agentAutoPatchCandidate(x);!ok{t.Fatal("already authorized Patch remains stranded")}
 x.AutoPatch=false
 if _,ok:=agentAutoPatchCandidate(x);ok{t.Fatal("COLLECT grant implicitly granted PATCH")}
}

func TestStrandedUnknownDoesNotBecomeExecutable(t *testing.T){
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.Status="tool_unknown";x.AutoPatch=true
 for _,mutate:=range []func(*agentchat.Session){
  func(y *agentchat.Session){y.ToolCalls[0].Status="unknown"},
  func(y *agentchat.Session){y.AppendEvent("tool_queuing","tool_queuing",y.ToolCalls[0].CallID,"")},
  func(y *agentchat.Session){y.EventSeq++},
  func(y *agentchat.Session){y.ToolCalls[0].QueuePath="patchs/old.zip"},
  func(y *agentchat.Session){y.ToolCalls[0].ArgumentsSHA256="wrong"},
 }{
  y:=x;y.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...);y.Events=append([]agentchat.SessionEvent(nil),x.Events...)
  mutate(&y);if agentRestoreStrandedToolStatus(&y){t.Fatal("ambiguous work restored")}
 }
 x.ToolCalls[0].Status="unknown";x.ToolCalls[0].Result="Native Patch selection is ambiguous"
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 s.AgentChatCall=nil
 res:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Continue","confirm_external":true,"expected_revision":x.Revision})
 if res.Code!=409||!strings.Contains(res.Body.String(),"Conversation requires tool recovery")||strings.Contains(res.Body.String(),"queued turn handoff"){t.Fatalf("misleading admission: %d %s",res.Code,res.Body)}
 y,err:=store.Get(id,"local");if err!=nil||y.Revision!=x.Revision||y.ToolCalls[0].Status!="unknown"{t.Fatal("ambiguous call changed on Send")}
}
