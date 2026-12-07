package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentCollectionReadPHPThenProposeVietnamesePatch(t *testing.T) {
 historicalAgentModeFixture(t,"legacy")
	s, id := newAgentConversationFixture(t, "stateless")
	original := "<?php echo 'Hello World';\n"
	if err := os.WriteFile(filepath.Join(s.Workspace, "helloworld.php"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil { t.Fatal(err) }
	py := fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nfrom pathlib import Path\np=Path('helloworld.php')\np.write_text(p.read_text().replace('Hello World', 'Xin chào thế giới'))\n", identity.Key, identity.ID)
	rawPatch, err := json.Marshal(map[string]string{"name":"Translate helloworld.php greeting to Vietnamese", "patch_python":py})
	if err != nil { t.Fatal(err) }
	deadlines := make([]time.Time, 0, 2)
	round := 0
	s.AgentChatCall = func(ctx context.Context, _ agentchat.ProviderConfig, _ string, raw []byte) (agentchat.ResponsesResult, error) {
		round++
		deadline, ok := ctx.Deadline()
		if !ok { t.Fatal("provider request has no per-call timeout") }
		deadlines = append(deadlines, deadline)
		if round == 1 {
			time.Sleep(35*time.Millisecond)
			return agentchat.ResponsesResult{ResponseID:"inspect-php", OutputTokens:71, Calls:[]agentchat.FunctionCall{{
				CallID:"read-php", Name:"taskdeck_collect_workspace",
				Arguments:`{"actions":[{"type":"read","path":"helloworld.php"}]}`,
			}}}, nil
		}
		if round != 2 { t.Fatalf("unexpected provider call: %d", round) }
		var payload struct {
			Input []map[string]any `json:"input"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil { t.Fatal(err) }
		found := false
		for _, item := range payload.Input {
			if item["type"]=="function_call_output" && item["call_id"]=="read-php" {
				// The JSON encoder may escape PHP's leading '<' as \\u003c.
				// Compare the decoded file contents, not the raw JSON string.
				var observed struct {
					Results []struct {
						Files []struct{ Content string `json:"content"`; Path string `json:"path"` } `json:"files"`
					} `json:"results"`
				}
				if err:=json.Unmarshal([]byte(fmt.Sprint(item["output"])),&observed);err!=nil { t.Fatal(err) }
				for _, result:=range observed.Results {
					for _, file:=range result.Files {
						if file.Path=="helloworld.php" && file.Content==original { found=true }
					}
				}
			}
		}
		if !found { t.Fatalf("Collection read result missing from provider continuation: %+v", payload.Input) }
		return agentchat.ResponsesResult{ResponseID:"propose-vi", OutputTokens:249, Calls:[]agentchat.FunctionCall{{
			CallID:"patch-vi", Name:"taskdeck_submit_patch", Arguments:string(rawPatch),
		}}}, nil
	}
	w := invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"trong file helloworld.php, hãy đổi câu chào sang tiếng Việt","confirm_external":true,"expected_revision":1})
	if w.Code!=200 || round!=2 || !strings.Contains(w.Body.String(),"waiting_tool") {
		t.Fatalf("edit failed after Collection: HTTP %d, %d calls: %s",w.Code,round,w.Body)
	}
	if !deadlines[1].After(deadlines[0]) {
		t.Fatal("Collection provider call reused the initial request's deadline")
	}
	content,err:=os.ReadFile(filepath.Join(s.Workspace,"helloworld.php"))
	if err!=nil || string(content)!=original { t.Fatal("unapproved Patch modified the PHP file") }
	store,err:=s.agentChatStore()
	if err!=nil { t.Fatal(err) }
	saved,err:=store.Get(id,"local")
	if err!=nil { t.Fatal(err) }
	wantUsage:=map[string]int{"read-php":71,"patch-vi":249}
	for _,item:=range saved.History{
		if item.Type!="function_call"{continue}
		if want,ok:=wantUsage[item.CallID];ok{
			if item.RequestOutputTokens!=want||item.RequestOutputEstimated{t.Fatalf("wrong per-response usage for %s: %d estimated=%t",item.CallID,item.RequestOutputTokens,item.RequestOutputEstimated)}
			delete(wantUsage,item.CallID)
		}
	}
	if len(wantUsage)!=0{t.Fatal("missing per-tool usage",wantUsage)}
	if len(saved.ToolCalls)!=1 || saved.ToolCalls[0].Status!="pending" || saved.ToolCalls[0].Name!="taskdeck_submit_patch" {
		t.Fatalf("no native Patch proposal after Collection: %+v",saved.ToolCalls)
	}
}

func TestAgentCollectionLegacyTextFallbackStaysStatelessAcrossRounds(t *testing.T) {
	s, id := newAgentConversationFixture(t, "previous_response")
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err!=nil { t.Fatal(err) }
	request, err := json.Marshal(agentCollectionArguments{Project: identity, Actions: []agentCollectionAction{{Type:"ls",Path:"."}}})
	if err!=nil { t.Fatal(err) }
	calls := 0
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, raw []byte) (agentchat.ResponsesResult,error) {
		calls++
		var payload map[string]any
		if err:=json.Unmarshal(raw,&payload);err!=nil {t.Fatal(err)}
		if calls>1 {
			if _,ok:=payload["previous_response_id"];ok {
				t.Fatalf("stateless fallback reused an unstored previous_response_id on round %d",calls)
			}
			if len(payload["input"].([]any))<2 {t.Fatal("full history missing after text-only Collection fallback")}
		}
		if calls<=2 {return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("raw-%d",calls),Text:string(request)},nil}
		return agentchat.ResponsesResult{ResponseID:"done",Text:"Inspected project root"},nil
	}
	w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"inspect project root","confirm_external":true,"expected_revision":1})
	if w.Code!=200 || calls!=3 { t.Fatalf("stateful fallback failed: %d %s; calls=%d",w.Code,w.Body,calls) }
	store,err:=s.agentChatStore()
	if err!=nil { t.Fatal(err) }
	saved,err:=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	if saved.PreviousResponseID!="" {
		t.Fatalf("unstored previous_response_id leaked into next turn: %q",saved.PreviousResponseID)
	}
}

func TestAgentCollectionProviderFailurePreservesObservationAndTrace(t *testing.T) {
	s,id:=newAgentConversationFixture(t,"stateless")
	count:=0
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
		count++
		if count==1 {return agentchat.ResponsesResult{ResponseID:"read-1",Calls:[]agentchat.FunctionCall{{
			CallID:"collect-1",Name:"taskdeck_collect_workspace",
			Arguments:`{"actions":[{"type":"ls","path":"."}]}`,
		}}},nil}
		return agentchat.ResponsesResult{},&agentchat.ProviderError{
			Code:"PROVIDER_HTTP_400",Stage:"provider_http",Message:"Provider rejected continuation format",
			HTTPStatus:400,Ambiguous:false,
		}
	}
	w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"inspect project root","confirm_external":true,"expected_revision":1})
	if w.Code!=502 || count!=2 || !strings.Contains(w.Body.String(),"PROVIDER_HTTP_400") ||
		!strings.Contains(w.Body.String(),"provider_http") || strings.Contains(w.Body.String(),`"ambiguous":true`) {
		t.Fatalf("lost precise provider failure: %d %s",w.Code,w.Body)
	}
	store,err:=s.agentChatStore()
	if err!=nil {t.Fatal(err)}
	saved,err:=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	if saved.Status!="failed" || len(saved.ToolCalls)!=0 {
		t.Fatalf("Collection failure unexpectedly submitted a Patch: %+v",saved)
	}
	found:=false
	for _,item:=range saved.History {
		if item.Type=="function_call_output" && item.CallID=="collect-1" {found=true}
	}
	if !found {t.Fatal("verified Collection observation was lost after provider HTTP failure")}
}

func TestAgentCollectionMalformedReadRequestIsRepairable(t *testing.T) {
	s,id:=newAgentConversationFixture(t,"stateless")
	if err:=os.WriteFile(filepath.Join(s.Workspace,"helloworld.php"),[]byte("<?php echo 'Hello World';\n"),0600);err!=nil {t.Fatal(err)}
	calls:=0
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,body []byte)(agentchat.ResponsesResult,error) {
		calls++
		switch calls {
		case 1:
			return agentchat.ResponsesResult{ResponseID:"bad-read",Calls:[]agentchat.FunctionCall{{
				CallID:"bad-1",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"write","path":"helloworld.php"}]}`,
			}}},nil
		case 2:
			var payload struct{ Input []map[string]any `json:"input"` }
			if err:=json.Unmarshal(body,&payload);err!=nil {t.Fatal(err)}
			found:=false
			for _,item:=range payload.Input {
				if item["type"]=="function_call_output" && item["call_id"]=="bad-1" &&
					strings.Contains(fmt.Sprint(item["output"]),"NATIVE_COLLECTION_SCHEMA_REJECTED") {found=true}
			}
			if !found {t.Fatal("malformed read was not returned as a repairable tool error")}
			return agentchat.ResponsesResult{ResponseID:"fixed-read",Calls:[]agentchat.FunctionCall{{
				CallID:"read-2",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"read","path":"helloworld.php"}]}`,
			}}},nil
		case 3:
			return agentchat.ResponsesResult{ResponseID:"answer-read",Text:"Read the PHP greeting; ready to propose a patch."},nil
		}
		t.Fatalf("unexpected Collection round %d",calls)
		return agentchat.ResponsesResult{},nil
	}
	w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"Read helloworld.php and translate its greeting","confirm_external":true,"expected_revision":1})
	if w.Code!=200 || calls!=3 {t.Fatalf("malformed request terminated the turn: %d %s",w.Code,w.Body)}
	if _,err:=os.Stat(filepath.Join(s.Workspace,"helloworld.php"));err!=nil {t.Fatal("read-only Collection damaged project file")}
}

func TestAgentCollectionLocalFailuresHaveConcreteErrorStage(t *testing.T) {
	err:=&agentCollectionLocalError{Stage:"request_build",Round:2,Cause:fmt.Errorf("too many items")}
	data:=debugErrorJSON(err,"trace-correct","COLLECTION_CONTINUATION_FAILED","tool_execution","generic")
	body,_:=json.Marshal(data)
	for _,value:=range []string{"COLLECTION_REQUEST_BUILD_FAILED","request_build",`"round":2`,`"ambiguous":false`} {
		if !strings.Contains(string(body),value) {t.Fatalf("missing specific diagnostic %q: %s",value,body)}
	}
}

func TestAgentCollectionUnlimitedRetriesTimeoutAndHTTP499WithoutDuplicateRead(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore()
 if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil{t.Fatal(err)}
 x.RetryMode=agentchat.RetryUnlimited
 x,err=store.Save(x,x.Revision)
 if err!=nil{t.Fatal(err)}
 oldDelay:=agentRetryDelay
 agentRetryDelay=time.Millisecond
 defer func(){agentRetryDelay=oldDelay}()
 calls:=0
 var original []byte
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:
   return agentchat.ResponsesResult{ResponseID:"collection",Calls:[]agentchat.FunctionCall{{
    CallID:"read-once",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"ls","path":"."}]}`,
   }}},nil
  case 2:
   original=append([]byte(nil),payload...)
   return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"CONNECT_TIMEOUT",Stage:"provider_http",Retryable:true,Ambiguous:true}
  case 3:
   if string(payload)!=string(original){t.Fatal("continuation changed after first retry")}
   return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"PROVIDER_HTTP_499",Stage:"provider_http",HTTPStatus:499,Message:"context canceled"}
  case 4:
   if string(payload)!=string(original){t.Fatal("continuation changed after HTTP 499")}
   return agentchat.ResponsesResult{ResponseID:"completed",Text:"Collection finished"},nil
  }
  t.Fatalf("unexpected provider call %d",calls)
  return agentchat.ResponsesResult{},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
  map[string]any{"message":"inspect project root","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200||calls!=4{t.Fatalf("Collection failed: %d %d %s",w.Code,calls,w.Body)}
 saved,err:=store.Get(id,"local")
 if err!=nil{t.Fatal(err)}
 observations:=0
 for _,item:=range saved.History{if item.Type=="function_call_output"&&item.CallID=="read-once"{observations++}}
 if observations!=1||saved.Status!="completed"{t.Fatalf("Collection duplicate read: %d, status=%s",observations,saved.Status)}
}

func TestAgentCollectionContinuesWithoutRoundLimitToPatchProposal(t *testing.T){
 historicalAgentModeFixture(t,"legacy")
 for _,tc:=range []struct{name string;pages int;patch bool;goal string}{
  {"55_useful_pages_then_pending_patch",55,true,"Implement a fix after inspecting enough source pages and propose one patch"},
  {"100_read_only_pages",100,false,"Audit this source read-only; do not modify any file"},
 }{
  t.Run(tc.name,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
   // The old fixture contained one line, so most requests could return
   // empty pages. Every page now has distinct non-empty source evidence.
   var source strings.Builder
   marker:=func(n int)string{return fmt.Sprintf("CLP20_SOURCE_PAGE_%03d",n)}
   for i:=1;i<=tc.pages;i++{
    fmt.Fprintf(&source,"// %s\n",marker(i))
   }
   original:=source.String()
   if err:=os.WriteFile(filepath.Join(s.Workspace,"main.php"),[]byte(original),0600);err!=nil{t.Fatal(err)}
   patchCode:=fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nprint('noop')\n",identity.Key,identity.ID)
   raw,_:=json.Marshal(map[string]string{"name":"After paged research","patch_python":patchCode})
   count,reads,advisories:=0,0,0
   originalCollector:=s.AgentCollectionCall
   s.AgentCollectionCall=func(root string,p patchtool.ProjectIdentity,args []byte)string{
    reads++
    return originalCollector(root,p,args)
   }
   exact:=map[string]string{}
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    count++
    if count>1{
     var req struct{
      Input []map[string]any `json:"input"`
      Instructions string `json:"instructions"`
     }
     if err:=json.Unmarshal(payload,&req);err!=nil{t.Fatal(err)}
     const prefix="Collection advisory metadata (not new evidence or authorization): "
     present:=strings.Contains(req.Instructions,prefix)
     wantAdvice:=tc.patch&&(count==6||count==11)
     if present!=wantAdvice{t.Fatalf("unexpected advisory at read %d, got %t want %t",count-1,present,wantAdvice)}
     if present{
      advisories++
      if strings.Count(req.Instructions,prefix)!=1{t.Fatal("duplicate advisory")}
      line:=strings.SplitN(strings.SplitN(req.Instructions,prefix,2)[1],"\n",2)[0]
      var v struct{Reads int `json:"native_reads"`;Intent string `json:"intent"`;Reason string `json:"reason"`}
      if json.Unmarshal([]byte(line),&v)!=nil||v.Reads!=count-1||v.Intent!="implementation"||(count==6&&v.Reason!="assess_readiness")||(count==11&&v.Reason!="bound_next_scope"){t.Fatalf("invalid advisory: %s",line)}
      if strings.Contains(line,"CLP20_SOURCE_PAGE")||len(line)>768{t.Fatal("advisory contains source or exceeds bound")}
     }
     key:=fmt.Sprintf("read-%d",count-1)
     n:=0
     for _,row:=range req.Input{
      if row["type"]=="function_call_output"&&row["call_id"]==key{
       n++
       receipt,_:=row["output"].(string)
       if !strings.Contains(receipt,marker(count-1)){t.Fatalf("page %d returned no useful evidence",count-1)}
       exact[key]=receipt
      }
     }
     if n!=1{t.Fatalf("expected exact current Collection #%d once, got %d",count-1,n)}
    }
    if count<=tc.pages{
     return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("inspect-%d",count),Calls:[]agentchat.FunctionCall{{
      CallID:fmt.Sprintf("read-%d",count),Name:"taskdeck_collect_workspace",
      Arguments:fmt.Sprintf(`{"actions":[{"type":"read","path":"main.php","start_line":%d,"max_lines":1}]}`,count),
     }}},nil
    }
    if count==tc.pages+1{
     if tc.patch{return agentchat.ResponsesResult{ResponseID:"patch-after-inspection",Calls:[]agentchat.FunctionCall{{
      CallID:"patch-56",Name:"taskdeck_submit_patch",Arguments:string(raw),
     }}},nil}
     return agentchat.ResponsesResult{ResponseID:"audit-complete",Text:"Read-only audit complete; no changes made."},nil
    }
    t.Fatalf("unexpected extra provider call %d",count)
    return agentchat.ResponsesResult{},nil
   }
   w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
    map[string]any{"message":tc.goal,"confirm_external":true,"expected_revision":1})
   wantAdvisories:=0;if tc.patch{wantAdvisories=2}
   if advisories!=wantAdvisories{t.Fatalf("advisories %d want %d",advisories,wantAdvisories)}
   if w.Code!=200||count!=tc.pages+1||reads!=tc.pages{
    t.Fatalf("agent stopped before completing useful reads: status %d calls %d reads %d: %s",w.Code,count,reads,w.Body)
   }
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   saved,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   all:=[]agentchat.HistoryItem{}
   for part:=uint64(1);part<=saved.HistoryArchiveParts;part++{
    archived,err:=store.ArchivedCollectionHistory(id,"local",part);if err!=nil{t.Fatal(err)}
    all=append(all,archived...)
   }
   all=append(all,saved.History...)
   seen:=map[string]bool{}
   for _,row:=range all{
    if row.Type!="function_call_output"{continue}
    if seen[row.CallID]||exact[row.CallID]==""||exact[row.CallID]!=row.Content{t.Fatalf("lost/duplicated/changed canonical read %s",row.CallID)}
    seen[row.CallID]=true
   }
   if len(seen)!=tc.pages{t.Fatalf("lost persistent read history: got %d want %d",len(seen),tc.pages)}
   guard,ok:=saved.ReadCollectionGuard()
   if !ok||guard.Counters.NativeReads!=uint64(tc.pages)||guard.Counters.Observed!=uint64(tc.pages){t.Fatal("guard lost actual read count")}
   if tc.patch{
    if len(saved.ToolCalls)!=1||saved.ToolCalls[0].Status!="pending"||saved.Status!="waiting_tool"{t.Fatal("55 reads did not reach normal Patch approval")}
   }else if len(saved.ToolCalls)!=0||saved.Status!="completed"{t.Fatal("read-only audit did not finish without a Patch")}
   value,err:=os.ReadFile(filepath.Join(s.Workspace,"main.php"))
   if err!=nil||string(value)!=original{t.Fatal("Collection bypassed approval and modified project")}
  })
 }
}

func TestAgentCollectionIdenticalReadsYieldRecoverableWarningWithoutStopping(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 calls,reads,warnings:=0,0,0
 const unchanged=`{"results":[{"type":"ls","entries":["a"]}]}`
 const changed=`{"results":[{"type":"ls","entries":["a","new-file"]}]}`
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{
  reads++
  if reads>=3{return changed}
  return unchanged
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if strings.Contains(string(payload),strings.TrimSpace(repeatedCollectionRequestAdvice)){warnings++}
  if calls<=4{
   return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("read-loop-%d",calls),
    Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("repeat-%d",calls),
     Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"ls","path":"."}]}`}}},nil
  }
  if calls==5{return agentchat.ResponsesResult{ResponseID:"recovered",Text:"I will inspect a narrower path before proposing a Patch."},nil}
  t.Fatalf("unexpected continuation count %d",calls);return agentchat.ResponsesResult{},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
  map[string]any{"message":"inspect the project and make progress","confirm_external":true,"expected_revision":1})
 if w.Code!=200 || calls!=5 || reads!=4 || warnings!=1 {
  t.Fatalf("request pattern must advise without skipping changed source: HTTP %d calls=%d reads=%d warnings=%d body=%s",w.Code,calls,reads,warnings,w.Body)
 }
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 saved,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 outputs:=0
 for _,row:=range saved.History{
  if row.Type!="function_call_output"{continue}
  outputs++
  want:=unchanged;if outputs>=3{want=changed}
  if row.Content!=want{t.Fatalf("canonical receipt changed: %s",row.Content)}
 }
 if outputs!=4||len(saved.ToolCalls)!=0{t.Fatal("lost read evidence or executed unapproved Patch")}
 g,ok:=saved.ReadCollectionGuard()
 if !ok||g.Counters.Requested!=4||g.Counters.Observed!=4||g.Counters.NativeReads!=4||g.Counters.UnknownEvidence!=4||g.Counters.DuplicateEvidence!=0{
  t.Fatalf("request-shape heuristic became verified evidence: %+v",g)
 }
}

func TestAgentCollectionMalformedProjectStringReturnsRepairFeedback(t *testing.T) {
	s,id := newAgentConversationFixture(t,"stateless")
	identity,err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {t.Fatal(err)}
	requests,reads:=0,0
	s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte) string {
		reads++
		return `{"results":[{"type":"ls","entries":[]}]}`
	}
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
		requests++
		switch requests {
		case 1:
			return agentchat.ResponsesResult{ResponseID:"bad-project",Text:`{"project":"wrong-shape","actions":[{"type":"ls","path":"."}]}`},nil
		case 2:
			if reads!=0 || !strings.Contains(string(payload),"Collection rejected before any file read") || !strings.Contains(string(payload),"not a string") {t.Fatal("malformed request executed or repair feedback missing")}
			fixed,_:=json.Marshal(map[string]any{"project":identity,"actions":[]map[string]string{{"type":"ls","path":"."}}})
			return agentchat.ResponsesResult{ResponseID:"fixed-project",Text:string(fixed)},nil
		case 3:
			if reads!=1 {t.Fatal("corrected request not executed exactly once")}
			return agentchat.ResponsesResult{ResponseID:"done",Text:"Inspection complete."},nil
		default:
			t.Fatalf("unexpected request %d",requests)
			return agentchat.ResponsesResult{},nil
		}
	}
	w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"Inspect workspace","confirm_external":true,"expected_revision":1})
	if w.Code!=200 || requests!=3 || reads!=1 {t.Fatalf("repair failed HTTP %d requests=%d reads=%d body=%s",w.Code,requests,reads,w.Body)}
}


// Alternating request shapes receive bounded advice, not a proofless skip.
func TestAgentCollectionAlternatingReadsAdviseWithoutProoflessSkip(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 reads,calls,warnings:=0,0,0
 const receipt=`{"results":[{"type":"ls","entries":[]}]}`
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte) string{
  reads++
  return receipt
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if strings.Contains(string(payload),strings.TrimSpace(repeatedCollectionRequestAdvice)){warnings++}
  if calls<=6{
   path:="src"
   if calls%2==1{path="."}
   return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("alternate-%d",calls),Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("alt-%d",calls),Name:"taskdeck_collect_workspace",Arguments:fmt.Sprintf(`{"actions":[{"type":"ls","path":%q}]}`,path)}}},nil
  }
  if calls==7{return agentchat.ResponsesResult{ResponseID:"recovered",Text:"Reuse the previous evidence."},nil}
  t.Fatalf("unexpected provider call %d",calls)
  return agentchat.ResponsesResult{},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Inspect project","confirm_external":true,"expected_revision":1})
 if w.Code!=200||reads!=6||calls!=7||warnings!=2{t.Fatalf("HTTP=%d native reads=%d provider calls=%d warnings=%d body=%s",w.Code,reads,calls,warnings,w.Body)}
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 outputs:=0
 for _,row:=range x.History{if row.Type=="function_call_output"{outputs++;if row.Content!=receipt{t.Fatal("receipt mutated")}}}
 if outputs!=6{t.Fatalf("expected six exact receipts, got %d",outputs)}
}
