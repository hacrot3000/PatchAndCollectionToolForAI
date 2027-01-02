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
 Reasons map[string]int `json:"reasons,omitempty"`
 ParserReasons map[string]int `json:"parser_reasons,omitempty"`
 FirstObserved int `json:"first_observed_in_owner_turn"`
 FirstPass int `json:"first_observed_pass"`
 RepairFollowups int `json:"same_tool_repair_followups"`
 RepairPass int `json:"same_tool_repair_followup_pass"`
 RepeatedDenials int `json:"exact_repeated_denials"`
 EquivalentDenials int `json:"equivalent_repeated_denials"`
}
func agentToolReliability(history []agentchat.HistoryItem)map[string]any{
 return agentToolReliabilityScoped(history,"","")
}

func agentToolReliabilityScoped(history []agentchat.HistoryItem,runID,parent string)map[string]any{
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
  if runID!=""&&(p.call.OriginRunID!=runID||p.output.OriginRunID!=runID||p.call.ParentTurnID!=parent||p.output.ParentTurnID!=parent){continue}
  name:=agentReliabilityTool(*p.call)
  if name==""{continue}
  c:=counts[name];if c==nil{c=&agentToolReliabilityCount{};counts[name]=c}
  c.Observed++
  if code:=agentReliabilityReason(p.output.Content);code!=""{if c.Reasons==nil{c.Reasons=map[string]int{}};c.Reasons[code]++}
  if code:=agentReliabilityParserReason(p.output.Content);code!=""{if c.ParserReasons==nil{c.ParserReasons=map[string]int{}};c.ParserReasons[code]++}
  switch agentReliabilityOutcome(p.output.Content){
  case "PASS":c.Pass++
  case "REJECTED":c.Rejected++
  case "FAIL":c.Failed++
  case "INCOMPLETE":c.Incomplete++
  case "UNKNOWN":c.Unknown++
  default:c.Unclassified++
  }
 }

 // First observed per tool after visible owner prompt; not a logical
 // operation ID. Only immediate same-tool outcomes are repair followups.
 type priorDenial struct{tool,args,reason,fingerprint,provider,model string}
 var prior priorDenial
 seen:=map[string]bool{}
 anchored:=false
 for i:=range history{
  h:=&history[i]
  if h.Type=="user"{
   if h.OriginRunID==""&&!strings.HasPrefix(h.Content,agentchat.NativeCollectionTextObservationPrefix)&&(runID==""||h.ParentTurnID==parent){
    anchored=true;seen=map[string]bool{};prior=priorDenial{}
   }else{prior=priorDenial{};anchored=false}
   continue
  }
  if h.Type!="function_call_output"{continue}
  p:=pairs[h.CallID]
  if p.bad||p.call==nil||p.output!=h{prior=priorDenial{};anchored=false;continue}
  if runID!=""&&(p.call.OriginRunID!=runID||h.OriginRunID!=runID||p.call.ParentTurnID!=parent||h.ParentTurnID!=parent){prior=priorDenial{};continue}
  tool:=agentReliabilityTool(*p.call)
  c:=counts[tool]
  if c==nil{prior=priorDenial{};continue}
  outcome:=agentReliabilityOutcome(h.Content)
  if anchored&&!seen[tool]{seen[tool]=true;c.FirstObserved++;if outcome=="PASS"{c.FirstPass++}}
  args:=agentchat.BodyDigest([]byte(p.call.Arguments))
  reason:=agentReliabilityReason(h.Content)
  denial:=agentReliabilityRepairable(h.Content)
  fingerprint:=""
  if denial{fingerprint=agentDenialFingerprint(p.call.Name,p.call.Arguments,h.Content)}
  if prior.tool==tool&&prior.provider==p.call.ProviderID&&prior.model==p.call.ModelID{
   c.RepairFollowups++
   if outcome=="PASS"{c.RepairPass++}
   if denial&&reason!=""&&prior.reason==reason&&prior.args==args{c.RepeatedDenials++}
   if fingerprint!=""&&prior.fingerprint==fingerprint{c.EquivalentDenials++}
  }
  prior=priorDenial{}
  if denial{prior=priorDenial{tool:tool,args:args,reason:reason,fingerprint:fingerprint,provider:p.call.ProviderID,model:p.call.ModelID}}
 }
 return map[string]any{"scope":"retained canonical call/output pairs; first observed per tool after visible owner prompt, not lifetime or logical-task first attempt; repair followup is immediate same-tool result after repairable preflight denial, not proven task recovery","tools":counts,"unmatched_or_ambiguous":unmatched}
}
func agentReliabilityTool(h agentchat.HistoryItem)string{
 switch h.Name{
 case "taskdeck_edit":return "uce"
 case "taskdeck_submit_patch":return "patch"
 case agentchat.AIManifestToolName:return "manifest"
 case agentdb.ExecuteTool:return "database_write"
 case agentdb.PermissionTool:return "database_permission"
 case "taskdeck_collect_workspace":
  if req,ok,_:=agentParseCompactRecall(h.Arguments);ok{if req.Operation!=""{return "pin"};return "recall"}
  var args struct{C string `json:"c"`;Actions []struct{Type string `json:"type"`}}
  if json.Unmarshal([]byte(h.Arguments),&args)==nil{
   // Do not assign mixed batches to a single operation subtype.
   if len(args.Actions)==1{
    switch args.Actions[0].Type{case "command":return "command";case "database_select":return "database_read"}
   }else if len(args.Actions)==0&&!strings.Contains(strings.TrimSpace(args.C),"\n"){
    fields:=strings.Fields(args.C);if len(fields)>0{switch strings.ToLower(fields[0]){case "cmd","command":return "command";case "db","database_select":return "database_read";case "ext":
     var action struct{Type string}
     rest:=strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(args.C),fields[0]))
     if json.Unmarshal([]byte(rest),&action)==nil{switch action.Type{case "command":return "command";case "database_select":return "database_read"}}
    }}
   }
  }
  return "collect"
 }
 return ""
}
func agentReliabilityOutcome(raw string)string{
 var v struct{Status string `json:"status"`;S string `json:"s"`;Source string `json:"source"`;Partial bool `json:"partial"`; P json.RawMessage `json:"p"`; PartialEvidence bool `json:"partial_evidence_available"`; Clipped bool `json:"text_excerpt_truncated"`; X json.RawMessage `json:"x"`; Content string `json:"content"`; T json.RawMessage `json:"t"`; Catalog json.RawMessage `json:"catalog"`; C json.RawMessage `json:"c"`}
 if json.Unmarshal([]byte(raw),&v)!=nil{return ""}
 status:=v.Status;if status==""{status=v.S}
 switch status{
 case "PASS":
  if v.Partial||v.PartialEvidence||v.Clipped||string(v.P)=="true"{return "INCOMPLETE"}
  // Compact x means clipping on read receipts, but execution on UCE.
  if string(v.X)=="true"&&(v.Source=="native_patch_tool_collect"||v.Source=="native_collection_recall"||v.Source=="journal_recall"||len(v.T)>0){return "INCOMPLETE"}
  return "PASS"
 case "help","delivered_part","ok","part","document","full_sync":
  var compactText string
  _=json.Unmarshal(v.T,&compactText)
  if v.Content!=""||compactText!=""{return "PASS"}
  return ""
 case "catalog":
  var catalog []json.RawMessage
  if json.Unmarshal(v.Catalog,&catalog)==nil&&len(catalog)>0{return "PASS"}
  if json.Unmarshal(v.C,&catalog)==nil&&len(catalog)>0{return "PASS"}
  return ""
 case "REJECTED","not_found","exhausted":return "REJECTED"
 case "FAIL","FAILED","PREFLIGHT_FAIL":return "FAIL"
 case "INCOMPLETE","PARTIAL":return "INCOMPLETE"
 case "UNKNOWN":return "UNKNOWN"
 }
 // Generic nested error may include an uncertain execution outcome. Do
 // not classify it as a preflight rejection without an explicit status.
 return ""
}

func agentReliabilityReason(raw string)string{
 var v struct{Code string;Reason string `json:"reason_code"`;Message string;Error struct{Code string}}
 if json.Unmarshal([]byte(raw),&v)!=nil{return ""}
 code:=v.Error.Code;if code==""{code=v.Code};if code==""{code=v.Reason}
 if code=="UCE_INVALID"{fields:=strings.Fields(v.Message);if len(fields)>0&&(strings.HasPrefix(fields[0],"code=UCE_")||strings.HasPrefix(fields[0],"UCE_")&&strings.HasSuffix(fields[0],":")){code=strings.TrimSuffix(strings.TrimPrefix(fields[0],"code="),":")}}
 if agentNonretryableNativeDenialCode(code){return code}
 switch code{
 case "MULTIPLE_TOOL_CALLS","COLLECT_SCHEMA_INVALID","INVALID_COLLECTION_REQUEST","COLLECTION_NO_PROGRESS","COLLECTION_IDENTITY_REJECTED","AI_MANIFEST_INVALID","AI_MANIFEST_UNAVAILABLE","NATIVE_COLLECTION_FAILED","COLLECTION_RESULT_UNAVAILABLE",
 "UCE_INVALID","UCE_UNSEEN","UCE_REF_EXPIRED","UCE_BAD_REF","UCE_SCOPE","UCE_DRIFT","UCE_SYNTAX","UCE_UNKNOWN_OP","UCE_LIMIT","UCE_UNSUPPORTED","UCE_CONFLICT","UCE_COMMAND_DENIED","UCE_SYNTAX_REGRESSION","UCE_NO_CHANGE","UCE_BOUNDARY_ECHO","UCE_STALE_CANDIDATE","UCE_PREDECESSOR","UCE_ENVELOPE_SIZE","UCE_ENVELOPE_OBJECT","UCE_ENVELOPE_FIELD","UCE_ENVELOPE_STRING",
 "DB_INVALID_ARGUMENTS","DB_PROFILE_UNAVAILABLE","DB_CONNECTION_FAILED","DB_PERMISSION_REQUIRED","DB_EFFECT_PERMISSION_REQUIRED","DB_WRITE_INTERRUPTED","DB_WRITE_UNCONFIRMED","AGENT_DATABASE_ROLLED_BACK","AGENT_DATABASE_COMMIT_UNKNOWN","AGENT_DATABASE_INDIRECT_WRITE","AGENT_DATABASE_FK_CASCADE","AGENT_DATABASE_TRIGGER_UNSAFE":return code
 }
 return ""
}

// Only fixed parser enums are exported. Never export arbitrary error strings,
// paths, patterns or argument values from a diagnostic.
func agentReliabilityParserReason(raw string)string{
 switch agentReliabilityReason(raw){case "INVALID_COLLECTION_REQUEST","COLLECT_SCHEMA_INVALID":default:return ""}
 var v struct{Error struct{Message string}}
 if json.Unmarshal([]byte(raw),&v)!=nil{return ""}
 fields:=strings.Fields(v.Error.Message)
 if len(fields)<2||fields[0]!="ucc:"{return ""}
 switch fields[1]{case "UCC_SYNTAX","UCC_UNKNOWN","UCC_LIMIT","UCC_BAD_REF","UCC_UNSUPPORTED":return fields[1]}
 return ""
}

func agentReliabilityRepairable(raw string)bool{
 if agentRepairableDenialOutput(raw){
  var v struct{Queued *bool `json:"patch_queued"`;Executed *bool `json:"patch_executed"`}
  return json.Unmarshal([]byte(raw),&v)==nil&&v.Queued!=nil&&!*v.Queued&&v.Executed!=nil&&!*v.Executed
 }
 var v struct{Status string;Queued,Executed *bool;Error struct{RetryAllowed bool `json:"retry_allowed"`}}
 if json.Unmarshal([]byte(raw),&v)!=nil||v.Status!="REJECTED"||v.Queued==nil||*v.Queued||v.Executed==nil||*v.Executed||!v.Error.RetryAllowed{return false}
 _,_,ok:=agentCollectionRepairError(raw)
 return ok
}
