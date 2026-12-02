package server

import (
 "encoding/json"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// Retained exact call/output pairs only. Counts are neither lifetime totals
// nor proof that a proposed operation was executed. No prompt, argument,
// source, path or model-controlled error string is exported.
type agentToolReliabilityCount struct {
 Observed int `json:"observed"`
 Pass int `json:"pass"`
 Rejected int `json:"rejected"`
 Failed int `json:"failed"`
 Incomplete int `json:"incomplete"`
 Unknown int `json:"unknown"`
 Unclassified int `json:"unclassified"`
}
func agentToolReliability(history []agentchat.HistoryItem)map[string]any{
 type pair struct{call,output *agentchat.HistoryItem;bad bool}
 pairs:=map[string]pair{}
 for i:=range history{
  h:=&history[i];if h.CallID==""{continue}
  p:=pairs[h.CallID]
  switch h.Type{
  case "function_call":if p.call!=nil||p.output!=nil{p.bad=true};p.call=h
  case "function_call_output":if p.call==nil||p.output!=nil{p.bad=true};p.output=h
  default:continue
  }
  pairs[h.CallID]=p
 }
 counts:=map[string]*agentToolReliabilityCount{}
 unmatched:=0
 for _,p:=range pairs{
  if p.bad||p.call==nil||p.output==nil{unmatched++;continue}
  name:=agentReliabilityTool(*p.call)
  if name==""{continue}
  c:=counts[name];if c==nil{c=&agentToolReliabilityCount{};counts[name]=c}
  c.Observed++
  switch agentReliabilityOutcome(p.output.Content){
  case "PASS":c.Pass++
  case "REJECTED":c.Rejected++
  case "FAIL":c.Failed++
  case "INCOMPLETE":c.Incomplete++
  case "UNKNOWN":c.Unknown++
  default:c.Unclassified++
  }
 }
 return map[string]any{"scope":"retained canonical call/output pairs in visible journal only; not lifetime or first-attempt rates","tools":counts,"unmatched_or_ambiguous":unmatched}
}
func agentReliabilityTool(h agentchat.HistoryItem)string{
 switch h.Name{
 case "taskdeck_edit":return "uce"
 case "taskdeck_submit_patch":return "patch"
 case agentchat.AIManifestToolName:return "manifest"
 case agentdb.ExecuteTool:return "database_write"
 case agentdb.PermissionTool:return "database_permission"
 case "taskdeck_collect_workspace":
  if _,ok,_:=agentParseCompactRecall(h.Arguments);ok{return "recall"}
  var args struct{C string `json:"c"`;Actions []struct{Type string `json:"type"`}}
  if json.Unmarshal([]byte(h.Arguments),&args)==nil{
   // Do not assign mixed batches to a single operation subtype.
   if len(args.Actions)==1{
    switch args.Actions[0].Type{case "command":return "command";case "database_select":return "database_read"}
   }else if len(args.Actions)==0&&!strings.Contains(strings.TrimSpace(args.C),"\n"){
    fields:=strings.Fields(args.C);if len(fields)>0{switch fields[0]{case "cmd","command":return "command";case "db","database_select":return "database_read"}}
   }
  }
  return "collect"
 }
 return ""
}
func agentReliabilityOutcome(raw string)string{
 var v struct{Status string `json:"status"`;S string `json:"s"`;Error struct{Code string `json:"code"`} `json:"error"`}
 if json.Unmarshal([]byte(raw),&v)!=nil{return ""}
 status:=v.Status;if status==""{status=v.S}
 switch status{
 case "PASS","help","catalog","delivered_part":return "PASS"
 case "REJECTED","not_found","exhausted":return "REJECTED"
 case "FAIL","FAILED","PREFLIGHT_FAIL":return "FAIL"
 case "INCOMPLETE","PARTIAL":return "INCOMPLETE"
 case "UNKNOWN":return "UNKNOWN"
 }
 // Generic nested error may include an uncertain execution outcome. Do
 // not classify it as a preflight rejection without an explicit status.
 return ""
}
