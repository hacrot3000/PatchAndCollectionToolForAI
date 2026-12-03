package server

import (
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)
func TestAgentContextMetricsRetainedWindowAndShape(t *testing.T){
 a:=newCollectionRequestAdvisories()
 req:=[]byte(`{"actions":[{"type":"file","path":"a"}]}`)
 for i:=0;i<5;i++{
  advice,repeated:=a.ObserveRepeat(req)
  if repeated!=(i>0)||(advice!="")!=(i==2){t.Fatal("repeat classification",i,repeated,advice)}
 }
 now:=time.Now().UTC()
 x:=agentchat.Session{ID:"session",Events:[]agentchat.SessionEvent{
  {Kind:"native_collect_observed",At:now},
  {Kind:"collect_repeated_shape",At:now},
  {Kind:"journal_recall_observed",At:now},
  {Kind:"artifact_recall_failed",At:now},
  {Kind:"journal_recall_failed",At:now.Add(-time.Second)},
  {Kind:"collect_started",At:now},
 }}
 traces:=[]agentDebugTrace{{SessionID:x.ID,Events:[]agentDebugEvent{
  {Stage:"provider_cache",Event:"context.local_limit_projection",At:now},
  {Stage:"provider_cache",Event:"context.accepted_window_projection",At:now},
  {Stage:"provider_cache",Event:"context.local_limit_projection",At:now.Add(-time.Second)},
 }},{SessionID:"foreign",Events:[]agentDebugEvent{{Stage:"provider_cache",Event:"context.local_limit_projection",At:now}}}}
 got:=agentContextMetrics(x,traces,now.Add(-time.Millisecond))
 for key,want:=range map[string]int{"native_collect_observed":1,"repeated_collect_shape":1,"journal_recall_success":1,"journal_recall_failure":0,"artifact_recall_failure":1,"local_limit_projection_builds":1,"accepted_window_projection_builds":1}{
  if got[key]!=want{t.Fatal(key,got[key],want)}
 }
}
