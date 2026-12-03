package server

import (
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Counts are local observations in the retained diagnostic window. They
// are intentionally not lifetime totals, provider egress counts, evidence
// freshness, completion quality or authorization.
func agentContextMetrics(x agentchat.Session,traces []agentDebugTrace,after time.Time)map[string]any{
 events:=map[string]int{}
 for _,e:=range x.Events{
  if !after.IsZero()&&!e.At.After(after){continue}
  switch e.Kind{
  case "native_collect_observed","collect_repeated_shape","journal_recall_observed","journal_recall_failed","artifact_recall_observed","artifact_recall_failed","journal_pin_changed":events[e.Kind]++
  }
 }
 builds,reused:=0,0
 for _,tr:=range traces{
  if tr.SessionID!=x.ID{continue}
  for _,e:=range tr.Events{
   if !after.IsZero()&&!e.At.After(after){continue}
   if e.Stage!="provider_cache"{continue}
   switch e.Event{
   case "context.local_limit_projection":builds++
   case "context.accepted_window_projection":reused++
   }
  }
 }
 return map[string]any{
  "journal_scope":"retained visible journal events only; absent counts mean no observed event in window, not lifetime zero",
  "native_collect_observed":events["native_collect_observed"],
  "repeated_collect_shape":events["collect_repeated_shape"],
  "journal_recall_success":events["journal_recall_observed"],
  "journal_recall_failure":events["journal_recall_failed"],
  "artifact_recall_success":events["artifact_recall_observed"],
  "artifact_recall_failure":events["artifact_recall_failed"],
  "pin_operations_observed":events["journal_pin_changed"],
  "projection_scope":"retained in-memory debug events; successful builds, not provider attempts",
  "local_limit_projection_builds":builds,
  "accepted_window_projection_builds":reused,
 }
}
