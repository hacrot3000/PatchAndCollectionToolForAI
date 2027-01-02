package server

import (
 "crypto/sha256"
 "encoding/json"
 "fmt"
 "regexp"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
 "bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

const agentCollectionRepairBudget = 4
var agentCollectionFieldPattern = regexp.MustCompile(`action\[[0-9]+\](?:\.[a-zA-Z_][a-zA-Z_0-9]*|: git\.operations(?:\[[0-9]+\])?(?:\.[a-zA-Z_][a-zA-Z_0-9]*)?)?`)

func agentCollectionRepairError(observed string) (string,string,bool) {
 var d struct { Error struct { Code string `json:"code"`; Message string `json:"message"` } `json:"error"` }
 if json.Unmarshal([]byte(observed), &d)!=nil {return "","",false}
 switch d.Error.Code {
 case "COLLECT_SCHEMA_INVALID","INVALID_COLLECTION_REQUEST","COLLECTION_NO_PROGRESS","COLLECTION_IDENTITY_REJECTED","AI_MANIFEST_INVALID","AI_MANIFEST_UNAVAILABLE":
  return d.Error.Code,d.Error.Message,true
 }
 return "","",false
}

func agentCollectionRepairFeedback(code,message string,attempt int,unlimited ...bool) string {
 uncapped:=len(unlimited)>0&&unlimited[0]&&code!="COLLECTION_NO_PROGRESS"
 field:=agentCollectionFieldPattern.FindString(message)
 expected:="Use the required/allowed fields in the current native COLLECT schema."
 example:=""
 compact:=agentUCPCompactCollectEnabled()
 if compact{expected="Use one compact c string, new line per action header; search/research require the query on the next line. Omit project identity. Repair the original operation; request only missing grammar."}
 dbRepair:=(code=="INVALID_COLLECTION_REQUEST"||code=="COLLECT_SCHEMA_INVALID"||code=="UCC_SYNTAX")&&strings.Contains(strings.ToLower(message),"database_select")
 sshRepair:=(code=="INVALID_COLLECTION_REQUEST"||code=="COLLECT_SCHEMA_INVALID"||code=="UCC_SYNTAX")&&(strings.Contains(message,"SSH transport")||strings.Contains(message,"SSH profile_name")||strings.Contains(message,"local mode must not specify SSH")||strings.Contains(message,"SSH cwd")||strings.Contains(message,"profile_name must name an exact saved SSH profile"))
 misplacedRoute:=strings.Contains(message,"SSH transport/profile_name options must precede command argv")
 if misplacedRoute {
  expected="Determine whether transport/profile_name was intended as routing metadata or a literal argv token. Routing options precede the executable; literal arguments use whole JSON-quoted tokens or ext native argv. Preserve the original execution mode and target; do not infer SSH or switch to read."
  example=""
 }else if sshRepair {
  if compact{expected=ucc.SSHReadGuidance;example=agentRepairUCCExample(ucc.SSHReadExample)}else{expected="Native SSH read action: explicit transport=ssh, exact saved profile_name, execution=read and argv on the same action; no local aliases or shell fallback.";example=agentRepairNativeExample(ucc.SSHReadExample)}
 }else if dbRepair {
  if compact{expected=ucc.DatabaseSelectGuidance;example=agentRepairUCCExample(ucc.DatabaseSelectExample);message+="; use db followed by a single-line native JSON AST in c"}else{expected="Native database_select action uses profile, select, from and optional structured where/limit, not SQL.";example=agentRepairNativeExample(ucc.DatabaseSelectExample);message+="; use one database_select action inside actions"}
  message+="; repair using the provided example; for missing grammar only request Manifest DATABASE_SELECT_ACTIVE_BUILDER.md. No SQL or rerun of completed work."
 }else if code=="AI_MANIFEST_INVALID"||code=="AI_MANIFEST_UNAVAILABLE"{
  expected="Manifest requires exact name; omit part or use a valid 1-based part. For unknown names request catalog first."
  example=`{"name":"catalog"}`
 }else if code=="COLLECT_SCHEMA_INVALID"&&strings.Contains(message,"executable outside read-only whitelist"){
  expected="For eligible standalone local commands, explicit execution=run belongs on the command action; omitted execution defaults to read. UCC: cmd execution=run before argv. Current execution consent is required."
  example=`{"actions":[{"type":"command","execution":"run","argv":["python3","known-existing-script.py"],"tail_lines":80}]}`
  if compact{example=agentRepairUCCExample("cmd execution=run tail_lines=80 python3 known-existing-script.py")}
 }else if strings.Contains(message,"duplicate JSON key"){
  expected="Keep exactly one value per JSON field, including nested objects; preserve the original operation. Do not guess which conflicting value was intended."
  example=""
 }else if strings.Contains(message,"pin operations")||strings.Contains(message,"pin/unpin")||strings.Contains(message,"pins takes no arguments")||strings.Contains(message,"invalid journal digest"){
  expected="Pin/unpin/pins each require a separate call with only c. pin J plus exact 64 lowercase hex SHA256; unpin the same digest; pins takes no arguments. Use only existing journal evidence; never invent a digest."
  example=agentRepairUCCExample("pins")
 }else if strings.Contains(message,"recall ")||strings.Contains(message,"journal recall"){
  expected="Recall is a separate compact c call: recall F/H/L start:end (1-based inclusive lines, end-start<=400), recall C path start:end, recall J<full SHA256> start:end (bytes, <=16 KiB). Quote paths with spaces. Use only existing handles; pin/unpin J and pins are separate calls; Unified pins are run-scoped."
  example=agentRepairUCCExample("recall F1 1:40")
 }else if compact&&(strings.Contains(message,"invalid read range")||strings.Contains(message,"read requires path and optional separate start:end")){
  expected=ucc.RangeReadGuidance;example=agentRepairUCCExample(ucc.RangeReadExample)
 }else if compact&&(strings.Contains(message,"search missing query line")||strings.Contains(message,"search query missing")||strings.Contains(message,"search requires at least one path")||strings.Contains(message,"search/research unexpected trailing operand")){
  expected=ucc.SearchGuidance;example=agentRepairUCCExample(ucc.SearchExample)
 }else if strings.Contains(message,"git.operations")||strings.Contains(message,"git requires operation")||strings.Contains(message,"is not read-only allowlisted"){
  expected="Use native git.operations objects with op. show/diff_ref_worktree require ref; diff_refs requires from and to; switch requires explicit existing local branch and native guards. Preserve original operation, never invent refs, never use raw argv or substitute status for a different operation."
  example=agentRepairNativeExample(ucc.GitReadExample)
  if compact{expected=ucc.GitGuidance;example=agentRepairUCCExample(ucc.GitReadExample)}
 }else if strings.Contains(message,"requires address or name/symbol")||strings.Contains(message,"decompile.")||strings.Contains(message,"ida.")||strings.Contains(message,"ghidra."){
  expected=ucc.DecompileGuidance
  example=agentRepairNativeExample(ucc.DecompileExample)
  if compact{example=agentRepairUCCExample(ucc.DecompileExample)}
 }else if compact&&strings.Contains(message,"quote the entire argv token"){
  expected="Options belong before the executable. After it, quote the entire literal argument with JSON double quotes or use ext native argv array; do not change execution mode or routing."
  example=agentRepairUCCExample(`cmd grep -F -- "key=value with spaces" known.log`)
 }else if compact&&strings.Contains(message,"cmd requires argv tokens"){
  expected="cmd requires an executable and argv tokens after any key=value options; no shell syntax. Use a dedicated read action when available; keep execution consent unchanged.";example=agentRepairUCCExample("cmd pwd")
 }else if strings.Contains(message,"UCC_"){
  expected="UCC: one verb and operands per action header; search/research query on the next line. Use the exact grammar for the original verb. If missing, call taskdeck_ai_manifest with arguments {\"name\":\"UCC\"}; no unrelated read or shell inference."
  example=""
 }else if strings.Contains(message,"paths must be a non-empty array"){
  expected="Non-empty JSON array of project-relative strings. Native action indexes are one-based."
  example=`{"actions":[{"type":"pack","paths":["known-relative-file"]}]}`
  if compact{expected+=" UCC: pack requires at least one known project-relative path; quote paths containing spaces.";example=agentRepairUCCExample("pack known-relative-file")}
 }else if strings.Contains(message,"project")&&strings.Contains(message,"identity"){
  field="project";expected="Typed calls omit project; standalone text must use the verified object with key and id, never a string."
 }else if compact&&(strings.Contains(message,"compact collection field")||strings.Contains(message,"compact ai_context")||strings.Contains(message,"request_full_sync")){
  expected="Use c as a nonempty JSON string; optional limits object and ai_context.request_full_sync boolean only. Remove unsupported fields; preserve original action."
  example=""
 }
 semantic:=regexp.MustCompile(`\[[0-9]+\]`).ReplaceAllString(message,"[]")
 digest:=sha256.Sum256([]byte(code+"\n"+semantic))
 action:="Repair the original invalid field; preserve valid actions, never invent paths. Examples demonstrate shapes only."
 if code=="AI_MANIFEST_INVALID"||code=="AI_MANIFEST_UNAVAILABLE"{action="No document delivered. Correct the requested name/part; request catalog once if unknown, then the exact available document part. Do not repeat an unavailable request or switch to unrelated help."}
 if attempt>=2 && code!="AI_MANIFEST_INVALID" && code!="AI_MANIFEST_UNAVAILABLE" {action+=" Consult only missing grammar via taskdeck_ai_manifest with arguments {\"name\":\"UCC\"}; do not repeat already delivered help. Then repair the same operation."}
 if attempt>=3 && code!="AI_MANIFEST_INVALID" && code!="AI_MANIFEST_UNAVAILABLE" {action+=" Submit only one small native action at a time."}
 if !uncapped&&attempt>=4 {action+=" Last automatic repair opportunity: correct the original request if a distinct valid correction exists, or checkpoint unresolved work without claiming completion."}
 if misplacedRoute {
  action="Pre-execution ambiguous routing/argv. Correct only the rejected original command after verifying its intended target and execution mode. If SSH routing was intended, use explicit transport=ssh, exact saved profile_name and read mode only if the original request was an authorized SSH read. Otherwise preserve local mode and literal argv. No new authorization, no fallback, no replay of completed or UNKNOWN work."
 }else if sshRepair {
  action="Pre-execution routing error. Repair the original read using explicit transport=ssh, exact saved profile_name and execution=read on the same action. Use the exact quoted profile name in the supplied example. Check remote pwd if login directory is unknown; no local aliases, absolute /home operand, fallback or permission bypass. Do not replay completed or UNKNOWN work."
 }
 if sshRepair&&!misplacedRoute&&compact{action+=" Use ext JSON for profile names with spaces."}
 if dbRepair {
  shape:="serialize it as one JSON object immediately after db in c";if !compact{shape="place it in one native database_select action inside actions"}
  action="Pre-execution SELECT rejection, not a database execution/test FAIL. Reuse the verified SELECT AST, "+shape+", and replace placeholder profile/table/column/value with verified values. Correct only the read query within retry budget. Do not rerun a completed command or battle; no PATCH, write permission, shell or SQL fallback. Request only missing Manifest document parts; do not repeat identical help requests."
  if !uncapped&&attempt>=agentCollectionRepairBudget {action+=" Last repair opportunity; checkpoint missing evidence if no distinct valid correction remains."}
 }
 if code=="COLLECT_SCHEMA_INVALID"&&strings.Contains(message,"executable outside read-only whitelist"){
  action="Preflight rejected before execution: this is not a test FAIL. Check the ORIGINAL command action and currently advertised schema. If execution was missing or misplaced, correct it in a fresh native COLLECT request for the same case, with current consent and the existing repair budget. If execution=run was already correct, do not resend equivalent calls: use available read-only runtime/version diagnostics or report the precise installed contract/runtime mismatch. No PATCH/UCE/shell bypass. Respect explicit owner stop-on-tool-error instructions."
  if !uncapped&&attempt>=agentCollectionRepairBudget {action+=" Last automatic repair opportunity; checkpoint the unresolved case if no distinct valid correction exists."}
 }
 if uncapped {
  action=strings.ReplaceAll(action," within retry budget","")
  action=strings.ReplaceAll(action," and the existing repair budget","")
  if attempt>=agentCollectionRepairBudget{action+=" Prior corrections failed: change the approach using the actual diagnostic, do not resend an equivalent rejected request. Continue other feasible work or report a real blocker."}
 }
 allowed:=uncapped||attempt<=agentCollectionRepairBudget
 if !allowed {action="Automatic Collection repair budget exhausted; resume from the preserved conversation checkpoint. This rejected call provided no evidence."}
 // NO_PROGRESS may refer to a previously executed valid read, so do not
 // claim that it was never queued. Only schema preflight proves no queue.
 raw:=map[string]any{"status":"REJECTED","error":map[string]any{"code":code,"message":message,"retry_allowed":allowed,"action":action},
  "validation":map[string]any{"field":field,"expected":expected,"example":example,"error_fingerprint":fmt.Sprintf("%x",digest)},"repair_attempt":attempt}
 if code!="COLLECTION_NO_PROGRESS" {raw["executed"]=false;raw["queued"]=false}
 b,_:=json.Marshal(raw)
 return string(b)
}

// Count the consecutive invalid observations belonging to the exact run
// parent. Changed request metadata or alternating errors do not reset it.
func agentRunCollectionRepairCount(history []agentchat.HistoryItem,parent string) int {
 calls:=map[string]bool{}
 for _,item:=range history {
  if item.Type=="function_call"&&(item.Name=="taskdeck_collect_workspace"||item.Name==agentchat.AIManifestToolName||item.Name=="taskdeck_edit"||item.Name=="taskdeck_submit_patch")&&item.ParentTurnID==parent {calls[item.CallID]=true}
 }
 n:=0
 for i:=len(history)-1;i>=0;i--{
  item:=history[i]
  if item.Type=="user" {break}
  if item.Type!="function_call_output"{continue}
  if !calls[item.CallID]{break}
  if _,_,ok:=agentCollectionRepairError(item.Content);ok{n++;continue}
  if agentNonretryableNativeDenial(item.Content){n++;continue}
  if agentManifestSuccessfulHelp(item.Content){continue}
  if agentRepairableDenialOutput(item.Content){n++;continue}
  break
 }
 return n
}

// Ignore display-only request and action metadata, not scope, arguments,
// limits, project identity or execution-affecting ai_context fields.
func agentCollectionRequestFingerprint(raw []byte)string{
 if digest,err:=collectionprogress.CanonicalRequestFingerprint(raw);err==nil{return digest}
 // Uncanonicalizable requests retain an exact-byte identity for the
 // existing repair path, not proof of reusable source coverage.
 return fmt.Sprintf("%x",sha256.Sum256(raw))
}

func agentConsecutiveMatchingCollectionReads(history []agentchat.HistoryItem,call agentchat.HistoryItem,request []byte,identity patchtool.ProjectIdentity)int{
 calls:=map[string]agentchat.HistoryItem{}
 for _,it:=range history{if it.Type=="function_call"{calls[it.CallID]=it}}
 count:=0
 signature:=agentCollectionRequestFingerprint(request)
 for i:=len(history)-1;i>=0;i--{
  it:=history[i]
  if it.Type=="user"{break}
  if it.Type!="function_call_output"{continue}
  prior,ok:=calls[it.CallID]
  if !ok||prior.Name!=call.Name||prior.ParentTurnID!=call.ParentTurnID{break}
  raw,err:=agentNativeCollectionRequest(prior.Arguments,identity,false)
  if err!=nil||agentCollectionRequestFingerprint(raw)!=signature{break}
  var observation struct{Error struct{Code string `json:"code"`} `json:"error"`}
  if json.Unmarshal([]byte(it.Content),&observation)!=nil{break}
  if observation.Error.Code!=""&&observation.Error.Code!="COLLECTION_NO_PROGRESS"{break}
  count++
 }
 return count
}


// Only canonical tool outputs count. Successful grammar/doc reads are not
// source progress and cannot clear a preceding syntax denial window.
func agentManifestSuccessfulHelp(raw string)bool{
 var v struct{Status string;Name string;Content string;Catalog json.RawMessage}
 if json.Unmarshal([]byte(raw),&v)!=nil{return false}
 switch v.Status{case "help","catalog","delivered_part","ok","part","document","full_sync":return v.Content!=""||len(v.Catalog)>0}
 return false
}
func agentConsecutiveNativeRepairOutputs(history []agentchat.HistoryItem)int{
 names:=map[string]string{}
 for _,item:=range history{if item.Type=="function_call"{names[item.CallID]=item.Name}}
 n:=0
 for i:=len(history)-1;i>=0;i--{
  item:=history[i]
  if item.Type=="user"{break}
  if item.Type!="function_call_output"{continue}
  if _,_,ok:=agentCollectionRepairError(item.Content);ok{n++;continue}
  if agentNonretryableNativeDenial(item.Content){n++;continue}
  if agentRepairableDenialOutput(item.Content){n++;continue}
  if names[item.CallID]==agentchat.AIManifestToolName&&agentManifestSuccessfulHelp(item.Content){continue}
  break
 }
 return n
}

func agentRepairUCCExample(program string)string{
 body,_:=json.Marshal(map[string]string{"c":program});return string(body)
}

 // Known nonretryable native admission or historical lookup refusals.
 // These are not a fresh native execution result or permission. Do not
 // widen this allowlist to transport failures, UNKNOWN writes or arbitrary
 // nested error codes.
func agentNonretryableNativeDenialCode(code string)bool{
 switch code{
 case "COLLECTION_BINDING_FAILED","COLLECTION_NOT_AUTHORIZED","COLLECT_EXECUTION_NOT_AUTHORIZED","AI_MANIFEST_NOT_AUTHORIZED","DB_TOOL_UNAVAILABLE","UCR_RECALL_UNAVAILABLE","UCR_JOURNAL_MODE_UNAVAILABLE","JOURNAL_PIN_UNAVAILABLE":return true
 }
 return false
}
func agentNonretryableNativeDenial(raw string)bool{
 var d struct{Error struct{Code string;RetryAllowed *bool `json:"retry_allowed"`} `json:"error"`}
 return json.Unmarshal([]byte(raw),&d)==nil&&d.Error.RetryAllowed!=nil&&!*d.Error.RetryAllowed&&agentNonretryableNativeDenialCode(d.Error.Code)
}

 // Derive legacy envelopes from the same validated compact example.
func agentRepairNativeExample(program string)string{
 compiled,err:=ucc.CompileRequest(program)
 if err!=nil{return ""}
 var req struct{Actions []json.RawMessage `json:"actions"`}
 if json.Unmarshal(compiled,&req)!=nil||len(req.Actions)!=1{return ""}
 body,_:=json.Marshal(req)
 return string(body)
}
