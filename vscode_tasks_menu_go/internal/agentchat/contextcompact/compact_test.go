package contextcompact

import (
 "encoding/json"
 "strings"
 "fmt"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestNewPatchReceiptOnlyOnceThenSummary(t *testing.T){
 code:=strings.Repeat("python patch mutates source\n",500)
 patch:=agentchat.HistoryItem{Type:"function_call",CallID:"patch-1",Name:"taskdeck_submit_patch",Arguments:fmt.Sprintf(`{"name":"Fix PHP CLI","patch_python":%q}`,code)}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:"patch-1",Content:`{"status":"PASS","run_id":"run-44","rc":0}`}
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Fix PHP CLI"},patch,result}
 visible,stats:=Build(history,Policy{MaxInputTokens:32768})
 if stats.SummarizedPatches!=1 {t.Fatalf("completed patch must compact: %+v",stats)}
 content:=fmt.Sprint(visible)
 if strings.Contains(content,"python patch mutates source") || strings.Contains(content,`"status":"PASS","run_id"`){
  t.Fatal("completed historical Patch source/result must not be sent a second time")
 }
 if !strings.Contains(content,"Fix PHP CLI")||!strings.Contains(content,"PASS")||!strings.Contains(content,"run-44"){
  t.Fatalf("historic Patch metadata missing: %s",content)
 }
 // A pending provider Patch call stays in full to pair with the exact new
 // function_call_output; no compacted assistant text can replace it.
 pending:=[]agentchat.HistoryItem{{Type:"user",Content:"Fix PHP CLI"},patch}
 immediate:=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"patch-1",Content:result.Content}}
 visible, _=Build(pending,Policy{MaxInputTokens:32768,Next:immediate})
 if !strings.Contains(fmt.Sprint(visible),"python patch mutates source"){t.Fatal("new Patch tool output lost its pending function-call arguments")}
 if immediate[0].Content!=result.Content{t.Fatal("new Patch result was modified")}
}

func TestRecentCollectionsSelectedBySafeTokenBudgetAndOlderEvidenceSummarized(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Study the repository and repair three modules."}}
 for i:=0;i<26;i++{
  id:=fmt.Sprintf("read-%d",i)
  path:=fmt.Sprintf("src/%02d/module.php",i)
  history=append(history,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:fmt.Sprintf(`{"actions":[{"type":"read","path":%q}]}`,path)},
   agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:fmt.Sprintf(`{"results":[{"files":[{"path":%q,"content":%q}]}]}`,path,strings.Repeat("<?php\nfunction f() {}\n",190))})
 }
 original:=history[2].Content
 next:=[]agentchat.HistoryItem{{Type:"user",Content:"Continue task; do not stop"}}
 visible,stats:=Build(history,Policy{MaxInputTokens:25000,CollectionPercent:30,Next:next,Instructions:strings.Repeat("policy ",200)})
 if stats.RecentFullCollections<=0 || stats.RecentFullCollections>=26 || stats.SummarizedCollections<=0{
  t.Fatalf("expected adaptive N, not all or nothing: %+v",stats)
 }
 joined:=fmt.Sprint(visible)
 if !strings.Contains(joined,"src/00/module.php")||!strings.Contains(joined,"evidence:") {
  t.Fatalf("old observations missing path/evidence list: %s",joined)
 }
 if !strings.Contains(joined,"read-25") {t.Fatal("latest full Collection lost its pair")}
 if history[2].Content!=original {t.Fatal("canonical history mutated")}
 if stats.BudgetExceeded {t.Fatalf("context exceeded conservative budget: %+v",stats)}
 for i,v:=range visible{
  if v.Type=="function_call_output"{
   found:=false
   for _,call:=range visible[:i]{if call.Type=="function_call"&&call.CallID==v.CallID{found=true;break}}
   if !found{t.Fatalf("orphan output %q",v.CallID)}
  }
 }
}
func TestUtf8SummariesAndArchiveCheckpoint(t *testing.T){
 hist:=[]agentchat.HistoryItem{{Type:"user",Content:"Original task: giữ nguyên tiếng Việt"},
  {Type:"function_call",CallID:"c",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"read","path":"a.py"}]}`},
  {Type:"function_call_output",CallID:"c",Content:`{"results":[{"files":[{"path":"a.py","content":"Xin chào thế giới"}]}]}`}}
 got,_:=Build(hist,Policy{MaxInputTokens:4000,ArchivedItems:300,ArchivedParts:2})
 s:=fmt.Sprint(got)
 if !strings.Contains(s,"Original task")||!strings.Contains(s,"300 older history")||!strings.Contains(s,"Xin chào"){
  t.Fatalf("UTF-8 or checkpoint lost: %s",s)
 }
}

func TestHistoricalOrphanPatchIsNotReplayedButAuditRemains(t *testing.T){
 // Mirrors the real 2026-11-23 debug report: call_0354... appears at
 // history index 3 with NO output; 81 subsequent history records include
 // legitimate completed Patch/Collection exchanges. The provider rejected
 // the old implementation with HTTP 400 "No tool output found".
 orphanID:="call_03541687963626754fe4b9e1"
 oldPatch:=agentchat.HistoryItem{Type:"function_call",CallID:orphanID,
  Name:"taskdeck_submit_patch",Arguments:`{"name":"old-unfinished","patch_python":"print('never confirmed')"}`}
 history:=[]agentchat.HistoryItem{
  {Type:"user",Content:"Original task"},
  {Type:"user",Content:"Continue"},
  {Type:"user",Content:"Continue"},
  oldPatch,
  {Type:"user",Content:"Prior attempt interrupted; continue without reapplying"},
 }
 for i:=0;i<38;i++{
  id:=fmt.Sprintf("collect-%d",i)
  history=append(history,
   agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"search","query":"FBB"}]}`},
   agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:`{"status":"INCOMPLETE","partial_evidence":true}`})
 }
 if len(history)!=81{t.Fatalf("fixture must reflect real 81-item context: %d",len(history))}
 origArgs:=history[3].Arguments
 next:=[]agentchat.HistoryItem{{Type:"user",Content:"Continue current task"}}
 got,stats:=Build(history,Policy{MaxInputTokens:65536,Next:next})
 all:=fmt.Sprint(got)
 if strings.Contains(all,oldPatch.Arguments){t.Fatal("orphan Patch source replayed to model")}
 if !strings.Contains(all,orphanID)||!strings.Contains(all,"UNRESOLVED historical tool call")||
  !strings.Contains(all,"Execution status UNKNOWN"){
  t.Fatalf("orphan Patch was silently discarded or falsely marked executed: %s",all)
 }
 for _,item:=range got{if item.Type=="function_call"&&item.CallID==orphanID{
  t.Fatal("orphan function_call reached provider input; would trigger HTTP 400")
 }}
 if stats.BudgetExceeded{t.Fatalf("context compaction failed: %+v",stats)}
 if history[3].Arguments!=origArgs||history[3].CallID!=orphanID{
  t.Fatal("canonical audit history was mutated during context repair")
 }
}
func TestOrphanOutputCompactedAndCurrentFeedbackRemainsExact(t *testing.T){
 historical:=[]agentchat.HistoryItem{
  {Type:"user",Content:"test"},
  {Type:"function_call_output",CallID:"old-output",Content:`{"status":"PASS"}`},
  {Type:"user",Content:"continue"},
  {Type:"function_call",CallID:"pending-patch",Name:"taskdeck_submit_patch",
   Arguments:`{"name":"new patch","patch_python":"print('ok')"}`},
 }
 next:=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"pending-patch",Content:`{"status":"FAIL","rc":3}`}}
 got,_:=Build(historical,Policy{MaxInputTokens:32768,Next:next})
 visible:=fmt.Sprint(got)
 if !strings.Contains(visible,"UNPAIRED historical tool feedback"){
  t.Fatalf("orphan output not catalogued: %s",visible)
 }
 for _,v:=range got {
  if v.Type=="function_call_output"&&v.CallID=="old-output"{t.Fatal("orphan output reached provider")}
 }
 if got[len(got)-1].Type!="function_call"||got[len(got)-1].CallID!="pending-patch"{
  t.Fatal("fresh pending Patch call was lost; next verified output cannot pair")
 }
 if next[0].Content!=`{"status":"FAIL","rc":3}`{t.Fatal("new verified Patch feedback modified")}
}

func TestRecentCatalogRetainedAcrossRecompaction(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Finish inventory"}}
 for i:=0;i<45;i++{
  id:=fmt.Sprintf("read-%d",i)
  history=append(history,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:fmt.Sprintf(`{"actions":[{"type":"range","path":"file-%d.go","start_line":10,"end_line":20}]}`,i)},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:fmt.Sprintf(`{"status":"FAIL","run_id":"native-%d","result_text":"artifact-%d.txt","error":{"code":"COLLECT_SCHEMA_INVALID","message":"invalid field"},"padding":%q}`,i,i,strings.Repeat("x",50000))})
 }
 first,_:=Build(history,Policy{MaxInputTokens:32768})
 text:=fmt.Sprint(first)
 for _,want:=range []string{"file-44.go","native-44","artifact-44.txt","COLLECT_SCHEMA_INVALID","lines=10-20"}{
  if !strings.Contains(text,want){t.Fatalf("recent evidence missing %s",want)}
 }
 second,_:=Build(first,Policy{MaxInputTokens:24000})
 if !strings.Contains(fmt.Sprint(second),"native-44"){t.Fatal("recent catalog lost during retry compaction")}
 if strings.Contains(fmt.Sprint(second),strings.Repeat("x",100)){t.Fatal("full old result replayed")}
}

func TestPriorityCatalogPreservesPatchAndUnknownAfterLongCollectionAndRetry(t *testing.T) {
 history:=[]agentchat.HistoryItem{
  {Type:"user",Content:"Original objective"},
  {Type:"function_call",CallID:"old-patch",Name:"taskdeck_submit_patch",Arguments:`{"name":"Fix safety","patch_python":"print('private source')"}`},
  {Type:"function_call_output",CallID:"old-patch",Content:`{"status":"PASS","run_id":"native-old"}`},
  {Type:"function_call",CallID:"orphan-patch",Name:"taskdeck_submit_patch",Arguments:`{"name":"Unconfirmed","patch_python":"print('never replay')"}`},
 }
 for i:=0;i<70;i++{
  id:=fmt.Sprintf("collection-%d",i)
  history=append(history,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:fmt.Sprintf(`{"actions":[{"type":"read","path":"file-%d.go"}]}`,i)},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:strings.Repeat("source",8000)})
 }
 before:=fmt.Sprint(history)
 for _,budget:=range []int{32768,18000,10000}{
  visible,stats:=Build(history,Policy{MaxInputTokens:budget})
  for i:=0;i<2;i++{
   joined:=fmt.Sprint(visible)
   for _,want:=range []string{"Original objective","Prior Native Patch","native-old","orphan-patch","Execution status UNKNOWN","file-69.go"}{
    if !strings.Contains(joined,want){t.Fatalf("budget=%d recompaction=%d lost %q",budget,i,want)}
   }
   if strings.Contains(joined,"private source")||strings.Contains(joined,"never replay")||strings.Contains(joined,strings.Repeat("source",100)){t.Fatal("historical source leaked")}
   if stats.BudgetExceeded{t.Fatalf("budget=%d: %+v",budget,stats)}
   visible,stats=Build(visible,Policy{MaxInputTokens:budget})
  }
 }
 if fmt.Sprint(history)!=before{t.Fatal("canonical history mutated")}
}


func TestCurrentTextFallbackReceiptsDoNotConsumeHumanInstructionBudget(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Original owner goal"}}
 for i:=0;i<20;i++{
  history=append(history,agentchat.HistoryItem{Type:"assistant",Content:`{"project":{"key":"p","id":"id"},"actions":[{"type":"file","path":"a"}]}`},agentchat.HistoryItem{Type:"user",Content:agentchat.NativeCollectionTextObservationPrefix+fmt.Sprintf(`{"status":"INCOMPLETE","text":%q}`,strings.Repeat("large-receipt-",3000))})
 }
 history=append(history,agentchat.HistoryItem{Type:"user",Content:"Keep my latest instruction"})
 next:=agentchat.HistoryItem{Type:"user",Content:agentchat.NativeCollectionTextObservationPrefix+`{"status":"PASS","marker":"current receipt"}`}
 visible,stats:=Build(history,Policy{MaxInputTokens:24000,Next:[]agentchat.HistoryItem{next}})
 got:=fmt.Sprint(visible)
 if stats.BudgetExceeded||stats.SummarizedCollections!=20||strings.Contains(got,"large-receipt-")||!strings.Contains(got,"Original owner goal")||!strings.Contains(got,"Keep my latest instruction"){t.Fatalf("bad fallback projection: %+v",stats)}
 if !strings.Contains(next.Content,"current receipt"){t.Fatal("current receipt changed")}
}

func TestFailedPatchDiagnosticsSurviveRecompaction(t *testing.T) {
 call:=agentchat.HistoryItem{Type:"function_call",CallID:"failed-call",Name:"taskdeck_submit_patch",Arguments:`{"name":"tracker"}`}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"status":"FAIL","run_id":"failed-run","failure_reason":"anchor mismatch","diagnosis_kind":"source_drift","mutation_state":"UNKNOWN","failure_evidence":"native_protocol_excerpt"}`}
 first,_:=Build([]agentchat.HistoryItem{{Type:"user",Content:"Fix tracker"},call,result},Policy{MaxInputTokens:24000})
 second,_:=Build(first,Policy{MaxInputTokens:24000})
 for _,history:=range [][]agentchat.HistoryItem{first,second} {
  visible:=fmt.Sprint(history)
  for _,want:=range []string{"failed-call","failed-run","anchor mismatch","source_drift","UNKNOWN","native_protocol_excerpt"} {if !strings.Contains(visible,want){t.Fatalf("missing %s: %s",want,visible)}}
  for _,item:=range history {if item.Type=="function_call_output" {t.Fatal("historical feedback replayed")}}
 }
}

func TestHistoricalFailureCatalogDedupRetainsRichExactReceipt(t *testing.T){
 call:=agentchat.HistoryItem{Type:"function_call",CallID:"failed-call",Name:"taskdeck_submit_patch",Arguments:`{"name":"tracker"}`}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"status":"FAIL","run_id":"failed-run","failure_reason":"anchor mismatch"}`}
 raw:=historicalFailurePrefix+fmt.Sprintf(`{"call_id":"failed-call","run_id":"failed-run","receipt_sha256":"%s%s","failure_reason":"anchor mismatch"}`,digest(result.Content),strings.Repeat("0",48))
 entries:=selectCatalog([]string{patchSummary(call,result),raw,raw},7400)
 if len(entries)!=1||entries[0]!=raw{t.Fatalf("duplicate historical evidence: %+v",entries)}
}


func TestChangingEvidenceCatalogDoesNotSplitStablePrefixOrCurrentReceipt(t *testing.T){
 goal:=agentchat.HistoryItem{Type:"user",Content:"Original task"}
 stable:=agentchat.HistoryItem{Type:"user",Content:"Stable second owner instruction"}
 oldCall:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"old",Arguments:`{"name":"old"}`}
 oldOut:=agentchat.HistoryItem{Type:"function_call_output",CallID:"old",Content:`{"status":"FAIL","run_id":"old-run"}`}
 pending:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"next",Arguments:`{"actions":[]}`}
 next:=agentchat.HistoryItem{Type:"function_call_output",CallID:"next",Content:"exact current receipt"}
 history:=[]agentchat.HistoryItem{goal,stable,oldCall,oldOut,pending}
 for _,parts:=range []uint64{1,2}{
  got,_:=Build(history,Policy{MaxInputTokens:32768,ArchivedItems:parts*10,ArchivedParts:parts,Next:[]agentchat.HistoryItem{next}})
  if len(got)<4||got[0]!=goal||got[1]!=stable||got[len(got)-1]!=pending{t.Fatalf("prefix or pending pair changed: %+v",got)}
  body,err:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Instructions:"stable instructions",Mode:agentchat.Stateless,History:got,Next:[]agentchat.HistoryItem{next}})
  if err!=nil||!strings.Contains(string(body),"exact current receipt"){t.Fatalf("invalid current tool pair: %v",err)}
 }
}


func TestLifecycleCatalogSurvivesMinimalAndFullHistory(t *testing.T){
 old:=lifecycleEvidencePrefix+`{"call_id":"failed","run_id":"native-1","predecessor_disposition":"unknown"}`
 current:=lifecycleEvidencePrefix+`{"call_id":"failed","run_id":"native-1","predecessor_disposition":"retired","lifecycle":{"next_action":"inspect_source_then_propose","successor_admission":"native_planning_required"}}`
 another:=lifecycleEvidencePrefix+`{"call_id":"other","run_id":"native-2","predecessor_disposition":"retained"}`
 pending:=agentchat.HistoryItem{Type:"function_call",CallID:"read-now",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[]}`}
 output:=agentchat.HistoryItem{Type:"function_call_output",CallID:pending.CallID,Content:`{"status":"PASS","exact":"new receipt"}`}
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Fix and retest"},
  {Type:"assistant",Content:lifecycleCatalogHeader+old},
  {Type:"assistant",Content:strings.Repeat("old optional narration ",2000)},
  pending,{Type:"assistant",Content:lifecycleCatalogHeader+current+"\n"+another}}
 original:=fmt.Sprint(history)
 policy:=Policy{MaxInputTokens:4096,Minimal:true,Next:[]agentchat.HistoryItem{output},ArchivedItems:30,ArchivedParts:1}
 compacted,_:=Build(history,policy)
 for _,visible:=range [][]agentchat.HistoryItem{compacted,FullHistory(history,policy)}{
  if len(visible)==0||fmt.Sprint(visible[len(visible)-1])!=fmt.Sprint(pending){t.Fatal("pending call must directly precede current receipt")}
  all:=fmt.Sprint(visible)
  if strings.Count(all,current)!=1||strings.Count(all,another)!=1||strings.Contains(all,old){
   t.Fatalf("missing, stale or duplicated lifecycle evidence: %s",all)
  }
  for _,it:=range visible{if it.Type=="function_call_output"{t.Fatal("current receipt replayed")}}
 }
 if fmt.Sprint(history)!=original||fmt.Sprint(policy.Next[0])!=fmt.Sprint(output){t.Fatal("canonical history or next receipt modified")}
}

func TestLifecycleCatalogIsBoundedAndJSONIsNotTruncated(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Continue"}}
 for i:=0;i<5;i++{
  line:=fmt.Sprintf("%s{\"call_id\":\"c%d\",\"run_id\":\"r%d\",\"predecessor_disposition\":\"retired\"}",lifecycleEvidencePrefix,i,i)
  history=append(history,agentchat.HistoryItem{Type:"assistant",Content:lifecycleCatalogHeader+line})
 }
 history=append(history,agentchat.HistoryItem{Type:"assistant",Content:lifecycleCatalogHeader+lifecycleSelectionPrefix+"archive_scan_incomplete"})
 _,note:=splitLifecycleCatalog(history)
 if strings.Count(note.Content,lifecycleEvidencePrefix)!=3||strings.Count(note.Content,lifecycleSelectionPrefix)!=1||strings.Contains(note.Content,"\"run_id\":\"r0\""){
  t.Fatalf("unbounded or incorrectly selected catalog: %s",note.Content)
 }
 for _,line:=range strings.Split(note.Content,"\n"){
  if strings.HasPrefix(line,lifecycleEvidencePrefix)&&!json.Valid([]byte(strings.TrimPrefix(line,lifecycleEvidencePrefix))){t.Fatal("JSON evidence truncated")}
 }
}


// Historical catalog is deliberately a transient, untrusted projection at
// the last pending-safe boundary. A long cached prefix must remain exact
// even when the catalog changes; do not move it to the start, freeze it,
// or put it between a pending call and its current receipt.
func TestFullHistoryLifecycleChangesOnlyPendingSafeTail(t *testing.T){
 prefix:=[]agentchat.HistoryItem{{Type:"user",Content:"goal"},{Type:"assistant",Content:strings.Repeat("stable evidence ",1000)}}
 call:=agentchat.HistoryItem{Type:"function_call",CallID:"read",Name:"taskdeck_collect_workspace",Arguments:"{}"}
 p:=Policy{Next:[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"read",Content:"exact current receipt"}}}
 makeHistory:=func(state string)[]agentchat.HistoryItem{
  return append(append([]agentchat.HistoryItem(nil),prefix...),call,agentchat.HistoryItem{Type:"assistant",Content:lifecycleCatalogHeader+lifecycleEvidencePrefix+`{"call_id":"old","run_id":"native","predecessor_disposition":"`+state+`"}`})
 }
 a:=FullHistory(makeHistory("unknown"),p)
 b:=FullHistory(makeHistory("retired"),p)
 if len(a)!=4||len(b)!=4||a[0]!=b[0]||a[1]!=b[1]||a[2]==b[2]||a[3]!=call||b[3]!=call||!strings.Contains(b[2].Content,"retired")||strings.Contains(b[2].Content,"unknown"){t.Fatal("lifecycle refresh disturbed stable prefix or pending receipt")}
 for _,api:=range []string{"responses","chat_completions"}{
  raw,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted",History:b,Next:p.Next})
  if e!=nil||strings.Count(string(raw),"exact current receipt")!=1{t.Fatal("lost receipt",e)}
  if api=="chat_completions"{if _,e=agentchat.BuildChatCompletionsRequest(raw);e!=nil{t.Fatal(e)}}
 }
}

func TestCompactCollectionSummaryRetainsRecallAndDiagnosticMeaning(t *testing.T){
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read-c",Arguments:`{"c":"read src/a.go 10:20"}`}
 canonical:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"source":"native_patch_tool_collect","status":"INCOMPLETE","native_status":"INCOMPLETE","evidence_verified":true,"partial_evidence_available":true,"text_excerpt_truncated":true,"ucr_bound":"C17 D1=src 1:L9","text_excerpt":"line source"}`}
 wire:=agentchat.CompactProviderHistory([]agentchat.HistoryItem{call,canonical})[1]
 for _,out:=range []agentchat.HistoryItem{canonical,wire}{
  summary:=collectionSummary(call,out)
  for _,want:=range []string{"src/a.go","10:20","INCOMPLETE","C17","L9","partial=true","clipped=true","recall existing receipt","not proof of success"}{
   if !strings.Contains(summary,want){t.Fatalf("missing %s: %s",want,summary)}
  }
  if strings.Contains(summary,"line source"){t.Fatal("historical summary leaked omitted source")}
 }
 diagnostic:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"s":"REJECTED","r":"UCC_UNKNOWN","e":"invalid verb","q":false,"x":false,"a":true}`}
 got:=collectionSummary(call,diagnostic)
 if !strings.Contains(got,"UCC_UNKNOWN")||!strings.Contains(got,"executed=false")||!strings.Contains(got,"queued=false")||strings.Contains(got,"clipped="){t.Fatal("diagnostic confused with coverage",got)}
 recall:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"t":"recalled bytes","x":true}`}
 got=collectionSummary(call,recall)
 if !strings.Contains(got,"clipped=true")||strings.Contains(got,"status=")||strings.Contains(got,"verified="){t.Fatal("recall summary invented status",got)}
}

func TestCompactCollectionBudgetUsesWireButKeepsCanonicalPairs(t *testing.T){
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:`{"c":"read src/a.go"}`}
 out:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:`{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"ucr_bound":"C1 D1=src 1:L1","text_excerpt":"useful source","unused_metadata":"`+strings.Repeat("x",20000)+`"}`}
 goal:=agentchat.HistoryItem{Type:"user",Content:"Original goal"}
 history:=[]agentchat.HistoryItem{goal,call,out}
 next:=agentchat.HistoryItem{Type:"user",Content:"Continue"}
 got,stats:=Build(history,Policy{MaxInputTokens:10000,CompactCollection:true,Next:[]agentchat.HistoryItem{next}})
 if len(got)!=3||got[0]!=goal||got[1]!=call||got[2]!=out||stats.RecentFullCollections!=1||stats.BudgetExceeded{t.Fatal("compact estimate discarded useful evidence",stats)}
 if history[2]!=out{t.Fatal("canonical receipt changed")}
 body,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Instructions:"trusted",Mode:agentchat.Stateless,EnableCompactCollectionTool:true,History:got,Next:[]agentchat.HistoryItem{next}})
 if e!=nil||!strings.Contains(string(body),"useful source")||strings.Contains(string(body),"unused_metadata"){t.Fatal("final compact wire lost evidence",e)}
}

func TestActualLimitCompactionPreservesAllOwnerInstructions(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"Original task"}}
 var owner []agentchat.HistoryItem
 for i:=0;i<20;i++{
  it:=agentchat.HistoryItem{Type:"user",Content:fmt.Sprintf("Owner restriction %d: preserve distinct constraint",i)}
  owner=append(owner,it)
  history=append(history,it,agentchat.HistoryItem{Type:"assistant",Content:strings.Repeat("optional narration ",100)})
 }
 next:=agentchat.HistoryItem{Type:"user",Content:"Current instruction"}
 for _,minimal:=range []bool{false,true}{
  got,_:=Build(history,Policy{MaxInputTokens:16000,Minimal:minimal,Next:[]agentchat.HistoryItem{next}})
  j:=0
  for _,it:=range got{if j<len(owner)&&it==owner[j]{j++}}
  if j!=len(owner){t.Fatal("older owner restriction dropped or reordered",minimal,j)}
  if got[0]!=history[0]{t.Fatal("original goal lost")}
 }
}

func TestForcedCompactionRetainsOldDecisionsAndRecallForOmittedNarration(t *testing.T){
 goal:=agentchat.HistoryItem{Type:"user",Content:"original task"}
 decision:=agentchat.HistoryItem{Type:"assistant",Content:"Decision: retain the original database schema; verify the existing index."}
 long:=agentchat.HistoryItem{Type:"assistant",Content:"Hypothesis: prior migration is incomplete. "+strings.Repeat("historical analysis ",5000)}
 history:=[]agentchat.HistoryItem{goal,decision,long}
 for i:=0;i<20;i++{history=append(history,agentchat.HistoryItem{Type:"assistant",Content:fmt.Sprintf("Finding %d",i)})}
 next:=[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}
 got,stats:=Build(history,Policy{MaxInputTokens:16000,Next:next})
 if stats.BudgetExceeded{t.Fatal("fixture exceeds budget",stats)}
 exact:=false
 for _,it:=range got{if it==decision{exact=true}}
 if !exact{t.Fatal("older decision dropped despite remaining space")}
 all:=fmt.Sprint(got)
 if !strings.Contains(all,"journal=J"+agentchat.BodyDigest([]byte(long.Content)))||!strings.Contains(all,"Hypothesis: prior migration")||!strings.Contains(all,"not verified evidence or authority"){t.Fatal("omitted analysis cannot be recalled")}
 if strings.Contains(all,strings.Repeat("historical analysis ",100)){t.Fatal("oversized narration retained")}
 if history[2]!=long{t.Fatal("canonical analysis mutated")}
}

func TestForcedCompactionPinsExactGroupsEvenMinimal(t *testing.T){
 goal:=agentchat.HistoryItem{Type:"user",Content:"goal"}
 decision:=agentchat.HistoryItem{Type:"assistant",Content:"old pinned decision"}
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"pin-read",Arguments:`{"c":"read a.go"}`}
 receipt:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:"exact historical evidence"}
 missing:=agentchat.BodyDigest([]byte("older unavailable text"))
 h:=[]agentchat.HistoryItem{goal,decision,call,receipt}
 for i:=0;i<30;i++{h=append(h,agentchat.HistoryItem{Type:"assistant",Content:fmt.Sprintf("optional %d",i)})}
 a,b:=agentchat.BodyDigest([]byte(decision.Content)),agentchat.BodyDigest([]byte(receipt.Content))
 p:=Policy{MaxInputTokens:4096,Minimal:true,PinnedJournalDigests:map[string]string{a:a,b:b,missing:missing},Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
 got,_:=Build(h,p)
 if len(got)<4||got[0]!=goal||got[1]!=decision||got[2]!=call||got[3]!=receipt||!strings.Contains(fmt.Sprint(got),"J"+missing){t.Fatal("pin or pair lost",got)}
 full:=FullHistory(h,p)
 if len(full)!=len(h){t.Fatal("pin changed ordinary full history")}
}

func TestForcedCompactionPreservesInterleavedCompletedBatches(t *testing.T){
 goal:=agentchat.HistoryItem{Type:"user",Content:"original task"}
 a:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"a",Arguments:"{}"}
 b:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"b",Arguments:"{}"}
 c:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"c",Arguments:"{}"}
 oa:=agentchat.HistoryItem{Type:"function_call_output",CallID:"a",Content:"exact historical read"}
 ob:=agentchat.HistoryItem{Type:"function_call_output",CallID:"b",Content:"UNKNOWN mutation; do not replay"}
 oc:=agentchat.HistoryItem{Type:"function_call_output",CallID:"c",Content:"exact final historical read"}
 restriction:=agentchat.HistoryItem{Type:"user",Content:"Never change other files"}
 batch:=[]agentchat.HistoryItem{a,b,oa,c,restriction,ob,oc}
 h:=append([]agentchat.HistoryItem{goal},batch...)
 h=append(h,agentchat.HistoryItem{Type:"assistant",Content:strings.Repeat("optional old analysis ",5000)})
 next:=[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}
 for _,minimal:=range []bool{false,true}{
  got,_:=Build(h,Policy{MaxInputTokens:4096,Minimal:minimal,Next:next})
  if len(got)<len(batch)+1||got[0]!=goal{t.Fatal("batch missing",got)}
  for i,it:=range batch{if got[i+1]!=it{t.Fatal("interleaved pair or owner instruction changed",i)}}
  if _,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"policy",History:got,Next:next});e!=nil{t.Fatal("invalid recovered pairs",e)}
 }
}
