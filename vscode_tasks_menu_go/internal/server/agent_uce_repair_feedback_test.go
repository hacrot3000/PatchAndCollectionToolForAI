package server

import (
 "encoding/json"
 "errors"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestOMPUCEDenialUsesExistingRepairWindow(t *testing.T) {
 feedback:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodeNoChange,Op:"OP2",Line:3,Msg:"private source"})
 if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,"UCE_NO_CHANGE")||strings.Contains(feedback,"private source"){t.Fatal(feedback)}
 var receipt map[string]any
 if err:=json.Unmarshal([]byte(feedback),&receipt);err!=nil||receipt["patch_queued"]!=false||receipt["patch_executed"]!=false {t.Fatalf("bad denial: %s",feedback)}
 var history []agentchat.HistoryItem
 for i:=0;i<agentMaxConsecutiveDenials;i++{history=append(history,agentchat.HistoryItem{Type:"function_call_output",Content:feedback})}
 if agentConsecutiveDenialOutputs(history)!=agentMaxConsecutiveDenials{t.Fatal("UCE denials bypass existing guard")}
 history=append(history,agentchat.HistoryItem{Type:"user",Content:"new task"})
 if agentConsecutiveDenialOutputs(history)!=0{t.Fatal("user input did not reset repair window")}
 if agentRepairableDenialOutput(agentRejectedPatchFeedback("USER_REJECTED","owner rejected",false)){t.Fatal("owner refusal became repairable")}
}

func TestOMPInvalidUCEFeedbackHasTypedRepair(t *testing.T){
 _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:`{"e":"r F1:2"}`},true)
 if err==nil{t.Fatal("incomplete body accepted")}
 feedback:=agentUCERejectionFeedback(err)
 if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,"UCE_SYNTAX")||!strings.Contains(feedback,"op=OP1"){t.Fatal(feedback)}
}

// Run under the normal ^TestAgent server CI selection, not just OMP-specific
// suites. Exercise the actual wire normalizer and denial receipt.
func TestAgentUCEEnvelopeDenialGivesExactRepairWithoutSourceRecall(t *testing.T){
 for _,tc:=range []struct{name,raw,want string}{
  {"empty","","UCE_ENVELOPE_SIZE"},
  {"object","[]","UCE_ENVELOPE_OBJECT"},
  {"field",`{"patch_python":"private-input-marker"}`,"UCE_ENVELOPE_FIELD"},
  {"duplicate",`{"e":"d F1:1","e":"d F1:2"}`,"UCE_ENVELOPE_FIELD"},
  {"extra",`{"e":"d F1:1","name":"private-input-marker"}`,"UCE_ENVELOPE_FIELD"},
  {"null",`{"e":null}`,"UCE_ENVELOPE_STRING"},
  {"wrong_type",`{"e":42}`,"UCE_ENVELOPE_STRING"},
  {"trailing",`{"e":"d F1:1"} {"e":"d F1:2"}`,"UCE_ENVELOPE_OBJECT"},
 }{
  t.Run(tc.name,func(t *testing.T){
   _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:tc.raw},true)
   if err==nil{t.Fatal("invalid envelope accepted")}
   feedback:=agentUCERejectionFeedback(err)
   if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,tc.want)||
    !strings.Contains(feedback,"No new COLLECT needed")||strings.Contains(feedback,"private-input-marker")||
    strings.Contains(feedback,"fresh targeted COLLECT"){t.Fatal(feedback)}
   var receipt struct{Status string `json:"status"`;Reason string `json:"reason_code"`;Queued *bool `json:"patch_queued"`;Executed *bool `json:"patch_executed"`}
   if json.Unmarshal([]byte(feedback),&receipt)!=nil||receipt.Status!="REJECTED"||receipt.Reason!="UCE_INVALID"||
    receipt.Queued==nil||*receipt.Queued||receipt.Executed==nil||*receipt.Executed{t.Fatal("unsafe denial",feedback)}
   if len(feedback)>512{t.Fatal("envelope denial too verbose",len(feedback))}
  })
 }
 // Program failures still receive their existing typed diagnostics.
 _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:`{"e":"r F1:2"}`},true)
 if err==nil||!strings.Contains(agentUCERejectionFeedback(err),"UCE_SYNTAX"){t.Fatal("program diagnostics lost")}
}

func TestAgentUCERejectionExplainsReasonAndNextOnCompactWire(t *testing.T){
 for _,tc:=range []struct{code uce.ErrorCode;msg,why,next string}{
  {uce.CodeUnseen,"historical delivery proof missing; targeted native COLLECT required","no confirmed historical delivery proof","newly returned F/H/Q"},
  {uce.CodeScope,"reference belongs to another owner/session/workspace","different owner, conversation or workspace","discard this ref"},
  {uce.CodeScope,"whole-file edit needs full verified coverage","requires full verified coverage","use local r/d/s"},
  {uce.CodeSyntax,"missing + content body; use d for deletion","missing or orphaned literal body","no new COLLECT needed"},
  {uce.CodeConflict,"private source marker","overlap or conflict","original-snapshot ranges"},
  {uce.CodeNoChange,"private source marker","byte-identical","do not repeat"},
 }{
  raw:=agentUCERejectionFeedback(&uce.UCError{Code:tc.code,Op:"Fndi",Line:2,Msg:tc.msg})
  var canonical map[string]any
  if json.Unmarshal([]byte(raw),&canonical)!=nil||canonical["patch_queued"]!=false||canonical["patch_executed"]!=false||canonical["reason_code"]!="UCE_INVALID"{t.Fatal(raw)}
  msg,_:=canonical["message"].(string)
  if !strings.Contains(msg,"why=")||!strings.Contains(msg,tc.why)||!strings.Contains(msg,"next=")||!strings.Contains(msg,tc.next)||strings.Contains(msg,"private source marker"){t.Fatal(msg)}
  compact,ok:=agentchat.CompactUCEFeedback(raw)
  var wire map[string]any
  if !ok||json.Unmarshal([]byte(compact),&wire)!=nil||wire["e"]!=msg||wire["q"]!=false||wire["x"]!=false{t.Fatal("compact projection lost correction",compact)}
 }
}


func TestAgentUCEPredecessorRepairKeepsExactReasonOnWire(t *testing.T){
 for _,tc:=range []struct{reason,want string}{
  {"provider_feedback_unconfirmed_do_not_replay","do not replay provider feedback"},
  {"native_transaction_recovery_required","COLLECT cannot resolve the transaction"},
  {"native_retirement_unconfirmed","inspect the exact run History"},
  {"mutation_not_proven_unchanged_collect_fresh_source","fresh independent edit"},
  {"exact_ledger_call_unavailable","do not keep retrying rev"},
 }{
  raw:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodePredecessor,Msg:"exact unchanged retired predecessor required; reason="+tc.reason})
  if agentUCEDenialCode(raw)!="UCE_PREDECESSOR"||!strings.Contains(raw,"reason="+tc.reason)||!strings.Contains(raw,tc.want){t.Fatal(raw)}
  compact,ok:=agentchat.CompactUCEFeedback(raw)
  if !ok||!strings.Contains(compact,"reason="+tc.reason)||!strings.Contains(compact,tc.want){t.Fatal(compact)}
  var x agentchat.Session
  agentRecordUCEDenialDiagnostic(&x,"call",raw)
  if len(x.Events)!=1{t.Fatal("missing denial audit")}
  rows:=agentSafeDebugJournalEvents(x.Events)
  if rows[0]["uce_code"]!="UCE_PREDECESSOR"{t.Fatal(rows)}
 }
 raw:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodePredecessor,Msg:"exact unchanged retired predecessor required; reason=PRIVATE_SOURCE"})
 if strings.Contains(raw,"PRIVATE_SOURCE"){t.Fatal("arbitrary detail leaked")}
 rows:=agentSafeDebugJournalEvents([]agentchat.SessionEvent{{Kind:"uce_denial_diagnostic",Detail:"UCE_PRIVATE_SOURCE"}})
 if rows[0]["uce_code"]!=nil||rows[0]["detail_sha256"]==nil{t.Fatal("unknown reason exposed")}
}


func TestAgentUCECollectMissingCatalogKeepsNativeEvidence(t *testing.T){
 raw:="{\"source\":\"native_patch_tool_collect\",\"status\":\"PASS\",\"evidence_verified\":true,\"text_excerpt\":\"real observation\",\"text_excerpt_truncated\":false}"
 for _,tc:=range []struct{err error;want string}{
  {nil,"NO_VERIFIED_REFS"},{errors.New("private-registry-location"),"CATALOG_UNAVAILABLE"},
 }{
  result:=agentUCECollectWithoutCatalog(raw,tc.err)
  var obj map[string]any
  if json.Unmarshal([]byte(result),&obj)!=nil||obj["status"]!="PASS"||obj["evidence_verified"]!=true||
   obj["text_excerpt"]!="real observation"||obj["uce_coverage_status"]!=tc.want||obj["uce_catalog"]!=nil||
   strings.Contains(result,"private-registry-location"){t.Fatal(result)}
  wire,ok:=agentchat.CompactNativeCollectionObservation(result)
  var compact map[string]any
  if !ok||json.Unmarshal([]byte(wire),&compact)!=nil||compact["g"]!=tc.want||compact["h"]!=obj["uce_next"]{t.Fatal(wire)}
 }
 clipped:=strings.Replace(raw,"false","true",1)
 catalog:=withUCECatalog(clipped,"UCE refs (immutable; delivered coverage only):\nFn1 a.txt seen=1:2")
 var obj map[string]any
 if json.Unmarshal([]byte(catalog),&obj)!=nil||obj["uce_coverage_status"]!="PARTIAL_CATALOG"||obj["text_excerpt_truncated"]!=true{t.Fatal(catalog)}
 if agentUCECollectWithoutCatalog(catalog,errors.New("later"))!=catalog{t.Fatal("bound catalog rewritten")}
 if agentUCECollectWithoutCatalog(strings.Replace(raw,"PASS","FAILED",1),nil)!=strings.Replace(raw,"PASS","FAILED",1){t.Fatal("failed read overwritten")}
}

func TestAgentUCERepeatAcrossVerifiedNativeReads(t *testing.T){
 denial:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodeUnseen,Op:"Fn1",Msg:"historical delivery proof missing; targeted native COLLECT required"})
 args:="{\"e\":\"d Fn1:1\"}"
 var h []agentchat.HistoryItem
 h=append(h,agentchat.HistoryItem{Type:"user",Content:"Fix source"})
 for _,id:=range []string{"a","b","c"}{
  h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:uce.ToolName,Arguments:args},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:denial},
   agentchat.HistoryItem{Type:"function_call",CallID:"read-"+id,Name:"taskdeck_collect_workspace",Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:"read-"+id,Content:"{\"source\":\"native_patch_tool_collect\",\"status\":\"PASS\",\"evidence_verified\":true}"})
 }
 target:=agentchat.HistoryItem{Type:"function_call",CallID:"next",Name:uce.ToolName,Arguments:args}
 check:=func(items []agentchat.HistoryItem,target agentchat.HistoryItem,want int){
  t.Helper()
  w:=agentScopedDenialWindow(append(append([]agentchat.HistoryItem(nil),items...),target),target.CallID,denial,"","")
  if w.Repeats!=want{t.Fatalf("repeats=%d want=%d window=%+v",w.Repeats,want,w)}
  if want>=agentMaxConsecutiveDenials{
   if !agentReliabilityRepairable(denial)||w.Unmatched!=0||agentDenialRepairBlock(w,true)!=""{t.Fatal("verified no-execution denial stopped unlimited feedback")}
   if agentDenialRepairBlock(w,false)!="repair_repeated_denial"{t.Fatal("explicit bounded retry policy lost")}
   unsafe:=w;unsafe.Unmatched++
   if agentDenialRepairBlock(unsafe,true)==""{t.Fatal("unverified prior history bypassed")}
  }
 }
 check(h,target,3)
 next:=target;next.Arguments="{\"e\":\"d Fn2:1\"}"
 check(h,next,0)
 check(append(append([]agentchat.HistoryItem(nil),h...),agentchat.HistoryItem{Type:"user",Content:"New owner instruction"}),target,0)
 check(append(append([]agentchat.HistoryItem(nil),h...),agentchat.HistoryItem{Type:"function_call",CallID:"patch",Name:uce.ToolName},agentchat.HistoryItem{Type:"function_call_output",CallID:"patch",Content:"{\"s\":\"PASS\"}"}),target,0)
 repaired:=agentEscalateRepairReceipt(append(h,target),target.CallID,denial,"","")
 if !strings.Contains(repaired,"same operation and denial")||!strings.Contains(repaired,"actual UCE catalog"){t.Fatal(repaired)}
}

func TestAgentUCEEscalationDoesNotConfuseReferenceOrSourceSyntax(t *testing.T){
 for _,tc:=range []struct{code uce.ErrorCode;msg,want,unwanted string}{
  {uce.CodeBadReference,"no active @F/@H selection","exact existing selection","obtain one targeted fresh native COLLECT"},
  {uce.CodeSyntaxRegression,"virtual error","virtual edited source failed validation","Syntax-only errors"},
 }{
  denial:=agentUCERejectionFeedback(&uce.UCError{Code:tc.code,Msg:tc.msg})
  var h []agentchat.HistoryItem
  for _,id:=range []string{"a","b"}{
   h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:uce.ToolName,Arguments:"{\"e\":\"bad\"}"},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:denial})
  }
  h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:"c",Name:uce.ToolName,Arguments:"{\"e\":\"other\"}"})
  got:=agentEscalateRepairReceipt(h,"c",denial,"","")
  if !strings.Contains(got,tc.want)||strings.Contains(got,tc.unwanted){t.Fatal(got)}
 }
}

func TestAgentSourceAwareRedactionKeepsRuntimeCode(t *testing.T){
 for _,line:=range []string{
  "    token = secrets.token_hex(8)",
  "    token = secrets.token_urlsafe(32) # runtime",
  "password = os.getenv(\"DB_PASSWORD\")",
  "api_key = os.environ['API_KEY']",
  "token = os.environ.get(\"APP_TOKEN\")",
 }{
  source:="before\n"+line+"\nafter\n"
  if got:=scrubAIContext(source,4096);got!=source{t.Fatalf("runtime expression changed: %q",got)}
 }
 for _,tc:=range []struct{source,secret string}{
  {"password=fixture-secret","fixture-secret"},
  {"token=\"fixture-token\"","fixture-token"},
  {"password=\"fixture secret with spaces\"","fixture secret with spaces"},
  {"token = os.getenv(\"APP_TOKEN\", \"fixture-fallback\")","fixture-fallback"},
  {"Authorization: Bearer fixture-bearer","fixture-bearer"},
  {"passwd=fixture-pass","fixture-pass"},
 }{
  got:=scrubAIContext(tc.source,4096)
  if got==tc.source||!strings.Contains(got,"[REDACTED]"){t.Fatalf("no masking: %q",tc.source)}
  if strings.Contains(got,tc.secret){t.Fatalf("credential leaked: %q",got)}
 }
 masked:="token = <REDACTED>\n"
 if got:=scrubAIContext(masked,4096);got!=masked{t.Fatal("native mask spelling changed",got)}
}

func TestAgentUCEHiddenSourceAdviceSurvivesCompactProjection(t *testing.T){
 for _,marker:=range []string{"[REDACTED]","<REDACTED>","[UCE SOURCE REDACTED]"}{
  src:=map[string]any{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt":"Path: fixture.py\n1: "+marker,"text_excerpt_truncated":false}
  raw,_:=json.Marshal(src)
  for _,catalog:=range []string{"","UCE refs (immutable; delivered coverage only):\nFn1 other.py seen=1:2"}{
   got:=agentUCECollectWithoutCatalog(string(raw),nil)
   want:="SOURCE_REDACTED"
   if catalog!=""{got=withUCECatalog(string(raw),catalog);want="PARTIAL_REDACTED_CATALOG"}
   var body map[string]any
   if json.Unmarshal([]byte(got),&body)!=nil||body["uce_coverage_status"]!=want||body["uce_next"]!=agentUCEHiddenSourceAdvice{t.Fatal(got)}
   if catalog!=""&&body["uce_catalog"]!=catalog{t.Fatal("valid unrelated catalog lost")}
   compact,ok:=agentchat.CompactNativeCollectionObservation(got)
   var wire map[string]any
   if !ok||json.Unmarshal([]byte(compact),&wire)!=nil||wire["g"]!=want||wire["h"]!=agentUCEHiddenSourceAdvice{t.Fatal(compact)}
  }
 }
}

func TestAgentJavaSanitizerConflictPreservesExactSource(t *testing.T){
 mask:=`    cleaned = cleaned.replaceAll("(?m)(\\btoken:\\s*)\"[^\"]*\"", "$1\"<redacted>\"");`
 source:="class Example {\n<<<<<<< HEAD\n    int a = 1;\n=======\n    int a = 2;\n>>>>>>> develop\n"+mask+"\n}\n"
 if got:=scrubAIContext(source,4096);got!=source{t.Fatal("Java sanitizer or conflict was altered",got)}
 numbered:="7: "+mask+"\n"
 if got:=scrubAIContext(numbered,4096);got!=numbered{t.Fatal("numbered source altered",got)}
 sameLine:=mask+" String token = \"fixture-secret\";"
 got:=scrubAIContext(sameLine,4096)
 if !strings.Contains(got,mask)||strings.Contains(got,"fixture-secret")||!strings.Contains(got,"[REDACTED]"){t.Fatal("adjacent credential was not independently masked",got)}
}

func TestAgentSourceProofLimitAdviceSurvivesWire(t *testing.T){
 src:=map[string]any{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt":"[UCE SOURCE PROOF UNAVAILABLE] SOURCE_SNAPSHOT_TOO_LARGE.","text_excerpt_truncated":false}
 raw,_:=json.Marshal(src)
 for _,catalog:=range []string{"","UCE refs (immutable; delivered coverage only):\nFn1 other.java seen=1:2"}{
  got:=agentUCECollectWithoutCatalog(string(raw),nil)
  want:="SOURCE_PROOF_UNAVAILABLE"
  if catalog!=""{got=withUCECatalog(string(raw),catalog);want="PARTIAL_SOURCE_PROOF"}
  var body map[string]any
  if json.Unmarshal([]byte(got),&body)!=nil||body["uce_coverage_status"]!=want||body["uce_next"]!=agentUCEMissingProofAdvice{t.Fatal(got)}
  compact,ok:=agentchat.CompactNativeCollectionObservation(got)
  var wire map[string]any
  if !ok||json.Unmarshal([]byte(compact),&wire)!=nil||wire["g"]!=want||wire["h"]!=agentUCEMissingProofAdvice{t.Fatal(compact)}
 }
}

func TestAgentUCEProofRedactionMetadataIsNotSyntaxError(t *testing.T) {
 raw := `{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt":"no visible placeholder","source_masking":"ON"}`
 rejected := &agentUCEProofRejection{}
 rejected.add(1,"SOURCE_REDACTED (worker masking=ON)")
 result := agentUCECollectWithoutCatalog(raw,rejected)
 var obj map[string]any
 if json.Unmarshal([]byte(result),&obj)!=nil||obj["uce_coverage_status"]!="SOURCE_REDACTED"||
  !strings.Contains(result,"Do not copy, reconstruct, or edit masked rows")||obj["uce_catalog"]!=nil {
  t.Fatal(result)
 }
}
