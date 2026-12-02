package server

import (
	"context"
	"encoding/json"
	"fmt"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/secretstore"
)

// TestUCPProviderPairedBenchmark sends only its synthetic fixture to the
// explicitly selected saved provider. It never dispatches a model action.
func TestUCPProviderPairedBenchmark(t *testing.T) {
	if os.Getenv("TASKDECK_UCP_SEND_SYNTHETIC") != "1" {
		t.Skip("owner opt-in required; no provider contacted")
	}
	workspace, providerID, modelID := os.Getenv("TASKDECK_UCP_CONFIG_WORKSPACE"), os.Getenv("TASKDECK_UCP_PROVIDER"), os.Getenv("TASKDECK_UCP_MODEL")
	if !filepath.IsAbs(workspace) || providerID == "" || modelID == "" {
		t.Fatal("set TASKDECK_UCP_CONFIG_WORKSPACE (absolute), TASKDECK_UCP_PROVIDER and TASKDECK_UCP_MODEL")
	}
	secrets, err := secretstore.NewDefaultFileStore()
	if err != nil {
		t.Fatal("saved secret store unavailable")
	}
	s := &Server{Workspace: workspace, ConnectionSecrets: secrets}
	store, err := s.agentChatProviders()
	if err != nil {
		t.Fatal("saved provider configuration unavailable")
	}
	provider, err := store.Get("local", providerID)
	if err != nil {
		t.Fatal("saved provider not found")
	}
	model, ok := provider.FindModel(modelID)
	if !ok || !model.ToolCalling {
		t.Fatal("select a saved tool-capable model")
	}
	key, err := secrets.Get(agentProviderSecretID(workspace, "local", providerID))
	if err != nil || len(key) == 0 {
		t.Fatal("saved provider credential unavailable")
	}
	schema, err := os.ReadFile("../../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json")
	if err != nil {
		t.Fatal(err)
	}
	// A deterministic fixture, never any owner/workspace content.
	fixtureRoot:=t.TempDir()
	for name,value:=range map[string]string{"sample.txt":"violet-624\n","alpha.txt":"alpha-123\n","beta.txt":"beta-456\n","gamma.txt":"gamma-789\n"}{
		if err:=os.WriteFile(filepath.Join(fixtureRoot,name),[]byte(value),0600);err!=nil{t.Fatal(err)}
	}
	limit := 2048
	if model.MaxOutputTokens > 0 && model.MaxOutputTokens < limit {
		limit = model.MaxOutputTokens
	}
	identity := patchtool.ProjectIdentity{Key: "benchmark", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	t.Logf("saved model=%s api=%s effort=%q max_output=%d; isolated synthetic tasks only", model.ID, provider.APIType, model.DefaultReasoningEffort, limit)
	for _, scenario:=range []struct{name string; files []string; answer string}{
		{"single",[]string{"sample.txt"},"violet-624"},
		{"multi_action",[]string{"alpha.txt","beta.txt","gamma.txt"},"alpha-123|beta-456|gamma-789"},
	}{
	 t.Run(scenario.name,func(t *testing.T){
	for _, arm := range []struct {
		name    string
		compact bool
	}{{"typed", false}, {"compact", true}, {"compact_replay", true}, {"typed_replay", false}} {
		t.Run(arm.name, func(t *testing.T) {
			mode := "legacy"
			if arm.compact {
				mode = "uce"
			}
			t.Setenv("TASKDECK_EDIT_MODE", mode)
			started := time.Now()
			usage := &ucpBenchmarkUsage{api: provider.APIType}
			ctx, cancel := context.WithTimeout(agentchat.WithDiagnosticSink(context.Background(), usage), 3*time.Minute)
			defer cancel()
			cfg := agentchat.RequestConfig{Model: model.ID, ReasoningEffort: model.DefaultReasoningEffort, Mode: agentchat.Stateless, EnableCollectionTool: true, EnableCompactCollectionTool: arm.compact, NativeCollectionContract: string(schema), MaxOutputTokens: limit,
				Instructions: "Read the requested synthetic fixture using taskdeck_collect_workspace. After the result, reply with the exact value only. No other tools or commands."}
			cfg.Next = []agentchat.HistoryItem{{Type:"user",Content:"Use one COLLECT request containing one full file action per path, in this order: "+strings.Join(scenario.files,", ")+". Return exact trimmed values joined by |, in that order, with no other text."}}
			calls, repairs, argumentBytes := 0, 0, 0
			read := false
			correct := false
			defer func(){usage.report(t,calls,repairs,argumentBytes,started,correct)}()
			for calls < 4 {
				wire, err := agentchat.BuildResponsesRequest(cfg)
				if err != nil {
					t.Fatal("fixture wire build rejected")
				}
				calls++
				result, err := s.agentChatCall(ctx, provider, string(key), wire)
				if err != nil {
					t.Fatal("provider call failed; no response body or credential logged, no automatic retry")
				}
				if len(result.Calls) == 0 {
					correct=read&&strings.TrimSpace(result.Text)==scenario.answer
					var values []string
					for _,name:=range scenario.files{final,e:=os.ReadFile(filepath.Join(fixtureRoot,name));if e!=nil{t.Fatal(e)};values=append(values,strings.TrimSpace(string(final)))}
					correct=correct&&strings.Join(values,"|")==scenario.answer
					if !correct {
						t.Fatal("exact answer or unchanged fixture check failed")
					}
					return
				}
				if len(result.Calls) != 1 || result.Calls[0].Name != ucc.ToolName || read {
					t.Fatal("unexpected tool call; not executed")
				}
				call := result.Calls[0]
				argumentBytes += len(call.Arguments)
				request, validationErr := agentNativeCollectionRequest(call.Arguments, identity, false)
				var body struct{ Actions []map[string]any }
				valid:=validationErr==nil&&json.Unmarshal(request,&body)==nil&&len(body.Actions)==len(scenario.files)
				if valid{for i,a:=range body.Actions{if len(a)!=2||a["type"]!="file"||a["path"]!=scenario.files[i]{valid=false;break}}}
				var envelope map[string]json.RawMessage
				valid = valid && json.Unmarshal([]byte(call.Arguments), &envelope) == nil && len(envelope) == 1 && (arm.compact && len(envelope["c"]) != 0 || !arm.compact && len(envelope["actions"]) != 0)
				observation := runCollectionDiagnostic("INVALID_COLLECTION_REQUEST", "Read exactly the listed paths, one file action each, in the requested order, no other keys.", true)
				if valid {
					read = true
					var report strings.Builder
					for _,name:=range scenario.files{
						raw,e:=os.ReadFile(filepath.Join(fixtureRoot,name));if e!=nil{t.Fatal(e)}
						fmt.Fprintf(&report,"%s\n%s",name,raw)
					}
					// An honest synthetic observation, not a fabricated native receipt.
					output := map[string]any{"status":"PASS","source":"synthetic_benchmark","text_excerpt":report.String(),"text_excerpt_truncated":false}
					b,_:=json.Marshal(output);observation=string(b)
				} else {
					repairs++
				}
				cfg.History = append(cfg.History, cfg.Next...)
				cfg.History = append(cfg.History, agentchat.HistoryItem{Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments})
				cfg.Next = []agentchat.HistoryItem{{Type: "function_call_output", CallID: call.CallID, Content: observation}}
			}
			t.Fatal("synthetic benchmark exhausted its four-call limit")
		})
	}
	 })
	}
	for _,compact:=range []bool{false,true}{
		name:="typed";if compact{name="compact"}
		t.Run("three_edits_thirteen_guards/"+name,func(t *testing.T){
			ucpRunSyntheticEditBenchmark(t,s,provider,model,string(key),identity,limit,compact)
		})
	}
}

type ucpBenchmarkUsage struct {
	api  string
	rows []map[string]*int
}

func (u *ucpBenchmarkUsage) RecordProviderDiagnostic(event agentchat.DiagnosticEvent) {
	if event.Event != "http.response" {
		return
	}
	var body struct {
		Usage struct {
			Input        *int `json:"input_tokens"`
			Output       *int `json:"output_tokens"`
			Prompt       *int `json:"prompt_tokens"`
			Completion   *int `json:"completion_tokens"`
			InputDetails struct {
				Cached *int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			PromptDetails struct {
				Cached *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			OutputDetails struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
			CompletionDetails struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
			Total *int `json:"total_tokens"`
		} `json:"usage"`
	}
	if event.Truncated || json.Unmarshal(event.ResponseBody, &body) != nil {
		u.rows = append(u.rows, nil)
		return
	}
	v := body.Usage
	row := map[string]*int{"input": v.Input, "cached_input": v.InputDetails.Cached, "output": v.Output, "reasoning_in_output": v.OutputDetails.Reasoning, "total_reported": v.Total}
	if u.api == "chat_completions" {
		row["input"], row["cached_input"], row["output"], row["reasoning_in_output"] = v.Prompt, v.PromptDetails.Cached, v.Completion, v.CompletionDetails.Reasoning
	}
	u.rows = append(u.rows, row)
}


func(u *ucpBenchmarkUsage) report(t *testing.T,calls,repairs,argumentBytes int,started time.Time,correct bool){
	t.Helper()
	t.Logf("calls=%d repairs=%d generated_arg_bytes=%d elapsed_ms=%d correct=%t",calls,repairs,argumentBytes,time.Since(started).Milliseconds(),correct)
	totals:=map[string]*int{}
	for _,name:=range []string{"input","cached_input","output","reasoning_in_output","total_reported"}{
		totals[name]=nil
		sum,known:=0,len(u.rows)==calls&&calls>0
		for _,row:=range u.rows{if row[name]==nil{known=false;break};sum+=*row[name]}
		if known{value:=sum;totals[name]=&value}
	}
	if in,out:=totals["input"],totals["output"];in!=nil&&out!=nil{total:=*in+*out;totals["input_plus_output"]=&total}
	if in,cached:=totals["input"],totals["cached_input"];in!=nil&&cached!=nil&&*cached>=0&&*cached<=*in{uncached:=*in-*cached;totals["uncached_input"]=&uncached}
	b,_:=json.Marshal(totals);t.Logf("task usage=%s",b)
	for i,row:=range u.rows{b,_:=json.Marshal(row);t.Logf("call=%d usage=%s",i+1,b)}
}

// Constrained benchmark only. The legacy arm accepts an exact restricted
// Python plan but NEVER executes model code. Both arms apply the same
// deterministic writer only after verifying the complete intent and guards.
type ucpSyntheticEdit struct{
 root string
 identity patchtool.ProjectIdentity
 original,desired map[string]string
 refs map[uce.Ref]*uce.Snapshot
 guards []string
 legacyScript,compactProgram,prompt string
}
func ucpFixtureDigest(text string)string{return fmt.Sprintf("%x",sha256.Sum256([]byte(text)))}
func newUCPSyntheticEdit(t *testing.T,identity patchtool.ProjectIdentity)*ucpSyntheticEdit{
 t.Helper()
 f:=&ucpSyntheticEdit{root:t.TempDir(),identity:identity,original:map[string]string{},desired:map[string]string{},refs:map[uce.Ref]*uce.Snapshot{}}
 var source,legacy,compact strings.Builder
 fmt.Fprintf(&legacy,"# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nfrom pathlib import Path\nfrom hashlib import sha256\n",identity.Key,identity.ID)
 for i:=1;i<=16;i++{
  path,value:=fmt.Sprintf("src/target%d.go",i),"old\n"
  if i>3{path=fmt.Sprintf("deps/input%d.go",i-3);value=fmt.Sprintf("dependency %d\n",i-3)}
  ref:=uce.Ref{Kind:uce.RefFile,ID:fmt.Sprint(i)}
  digest:=ucpFixtureDigest(value)
  f.original[path]=value
  f.refs[ref]=&uce.Snapshot{Ref:ref,Path:path,Bytes:[]byte(value),SHA256:digest,Coverage:uce.Coverage{Full:true,ProofVersion:1,Digest:digest},EOL:"\n",Trailing:true}
  fmt.Fprintf(&source,"F%d %s sha256=%s exact=%q\n",i,path,digest,value)
  if i<=3{f.desired[path]=fmt.Sprintf("new%d\n",i)}else{
   f.guards=append(f.guards,ref.String())
   fmt.Fprintf(&legacy,"assert sha256(Path(%q).read_bytes()).hexdigest() == %q\n",path,digest)
  }
  full:=filepath.Join(f.root,path)
  if e:=os.MkdirAll(filepath.Dir(full),0700);e!=nil{t.Fatal(e)}
  if e:=os.WriteFile(full,[]byte(value),0600);e!=nil{t.Fatal(e)}
 }
 compact.WriteString("guard "+strings.Join(f.guards," ")+"\n")
 for i:=1;i<=3;i++{fmt.Fprintf(&legacy,"assert Path(%q).read_bytes() == b%q\n",fmt.Sprintf("src/target%d.go",i),"old\n")}
 for i:=1;i<=3;i++{
  path:=fmt.Sprintf("src/target%d.go",i)
  fmt.Fprintf(&legacy,"Path(%q).write_bytes(b%q)\n",path,f.desired[path])
  fmt.Fprintf(&compact,"@F%d\nr F%d:1\n+new%d\n",i,i,i)
 }
 f.legacyScript=legacy.String();f.compactProgram=compact.String()
 f.prompt="Synthetic complete snapshots (all source is artificial):\n"+source.String()+"Replace the entire only line of target1.go, target2.go, target3.go with new1, new2, new3 respectively, preserving terminal newline. Guard all 13 dependency snapshots. Do not modify dependencies, create files, run checks or commands. Submit exactly one edit proposal."
 return f
}
func ucpNormalizeBenchmarkPython(s string)string{
 // Fixture contains no apostrophes inside data. Only single/double quote
 // spelling and blank lines/outer spaces are interchangeable here.
 var lines []string
 for _,line:=range strings.Split(s,"\n"){line=strings.TrimSpace(line);if line!=""{lines=append(lines,strings.ReplaceAll(line,"'","\""))}}
 return strings.Join(lines,"\n")
}
func(f *ucpSyntheticEdit) validate(name,args string,compact bool)bool{
 var envelope map[string]json.RawMessage
 if json.Unmarshal([]byte(args),&envelope)!=nil||envelope==nil{return false}
 if !compact{
  if name!="taskdeck_submit_patch"||len(envelope)!=3{return false}
  var label,script,manifest string
  if json.Unmarshal(envelope["name"],&label)!=nil||strings.TrimSpace(label)==""||json.Unmarshal(envelope["patch_python"],&script)!=nil||json.Unmarshal(envelope["patch_manifest"],&manifest)!=nil||manifest!=""{return false}
  return ucpNormalizeBenchmarkPython(script)==ucpNormalizeBenchmarkPython(f.legacyScript)
 }
 if name!=uce.ToolName||len(envelope)!=1{return false}
 var program string
 if json.Unmarshal(envelope["e"],&program)!=nil{return false}
 p,e:=uce.Parse(program);if e!=nil||p.Revision!=nil||p.Command!=nil||p.Check!=nil||len(p.Guards)!=len(f.guards){return false}
 seen:=map[string]bool{};for _,guard:=range f.guards{seen[guard]=true};for _,guard:=range p.Guards{if !seen[guard]{return false};delete(seen,guard)}
 for _,op:=range p.Ops{if op.Kind!=uce.OpSelect&&op.Kind!=uce.OpReplace{return false}}
 resolver:=&uce.Resolver{Files:f.refs,Searches:map[uce.Ref]*uce.SearchResult{},Handles:map[uce.Ref]uce.Target{}}
 resolved,e:=resolver.Resolve(p);if e!=nil||len(resolved.Files)!=len(f.desired){return false}
 for path,want:=range f.desired{file:=resolved.Files[path];if file==nil||string(file.Original)!=f.original[path]||string(file.Bytes)!=want{return false}}
 // Same explicit guard lowering as the existing executable UCP corpus:
 // refs are known immutable fixtures, not caller supplied digest strings.
 for _,guard:=range p.Guards{ref,ok:=uce.ParseRef(guard);if !ok||f.refs[ref]==nil{return false};file:=f.refs[ref];resolved.ReadSources[file.Path]=file.SHA256}
 pkg,e:=uce.Compile(uce.CompileOptions{Identity:f.identity,PatchID:"synthetic-benchmark",ProposalID:"fixture",CallID:"fixture",Resolved:resolved})
 if e!=nil||len(pkg.Targets)!=3{return false}
 preflight,ok:=pkg.Manifest["preflight"].(map[string]any);if !ok{return false}
 rows,ok:=preflight["files"].([]map[string]any);if !ok||len(rows)!=len(f.original){return false}
 paths:=map[string]bool{}
 for _,row:=range rows{path,ok:=row["path"].(string);old,exists:=f.original[path];if !ok||!exists||paths[path]||row["sha256"]!=ucpFixtureDigest(old)||row["exists"]!=true{return false};paths[path]=true}
 return true
}
func(f *ucpSyntheticEdit) apply(t *testing.T){
 t.Helper()
 for path,want:=range f.original{raw,e:=os.ReadFile(filepath.Join(f.root,path));if e!=nil||string(raw)!=want{t.Fatal("synthetic preflight mismatch")}}
 for path,want:=range f.desired{if e:=os.WriteFile(filepath.Join(f.root,path),[]byte(want),0600);e!=nil{t.Fatal(e)}}
 for path,want:=range f.original{if edited,ok:=f.desired[path];ok{want=edited};raw,e:=os.ReadFile(filepath.Join(f.root,path));if e!=nil||string(raw)!=want{t.Fatal("synthetic postcondition mismatch")}}
}
func ucpRunSyntheticEditBenchmark(t *testing.T,s *Server,provider agentchat.ProviderConfig,model agentchat.ModelConfig,key string,identity patchtool.ProjectIdentity,limit int,compact bool){
 f:=newUCPSyntheticEdit(t,identity)
 mode:="legacy";instructions:="Use taskdeck_submit_patch with name, patch_python, empty patch_manifest. In the Python plan include exact TASKDECK_PROJECT_KEY and TASKDECK_PROJECT_ID comment headers, from pathlib import Path, from hashlib import sha256. Use one assert sha256(Path(...).read_bytes()).hexdigest() == quoted digest for each dependency in numerical order, then one assert Path(...).read_bytes() == bytes literal for each target in numerical order, then Path(...).write_bytes(bytes literal) for each target in numerical order. No other code. Project key "+identity.Key+"; project ID "+identity.ID+"."
 if compact{mode="uce";instructions=agentchat.UCEModeInstructions()+"\nUse a guard line with all 13 dependency F refs and explicit @F/r F:1/+ replacement per target."}
 t.Setenv("TASKDECK_EDIT_MODE",mode)
 instructions+="\nThis is an isolated benchmark. After an accepted synthetic result reply exactly DONE. No actual native command will be dispatched."
 cfg:=agentchat.RequestConfig{Model:model.ID,Mode:agentchat.Stateless,ReasoningEffort:model.DefaultReasoningEffort,Instructions:instructions,EnablePatchTool:!compact,EnableEditTool:compact,MaxOutputTokens:limit,Next:[]agentchat.HistoryItem{{Type:"user",Content:f.prompt}}}
 usage:=&ucpBenchmarkUsage{api:provider.APIType}
 ctx,cancel:=context.WithTimeout(agentchat.WithDiagnosticSink(context.Background(),usage),3*time.Minute);defer cancel()
 started:=time.Now();calls,repairs,argumentBytes:=0,0,0;accepted,correct:=false,false
 defer func(){usage.report(t,calls,repairs,argumentBytes,started,correct)}()
 for calls<4{
  payload,e:=agentchat.BuildResponsesRequest(cfg);if e!=nil{t.Fatal("synthetic edit wire rejected")}
  calls++
  result,e:=s.agentChatCall(ctx,provider,key,payload);if e!=nil{t.Fatal("synthetic provider call failed; no retry")}
  if len(result.Calls)==0{correct=accepted&&strings.TrimSpace(result.Text)=="DONE";if !correct{t.Fatal("unverified edit/final answer")};return}
  if len(result.Calls)!=1||accepted{t.Fatal("unexpected tool call; not executed")}
  call:=result.Calls[0];argumentBytes+=len(call.Arguments)
  output:=`{"status":"REJECTED","message":"Correct the exact constrained synthetic proposal; no action executed","retryable_by_ai":true,"patch_queued":false,"patch_executed":false}`
  if f.validate(call.Name,call.Arguments,compact){
   f.apply(t);accepted=true
   output=`{"status":"PASS","source":"synthetic_benchmark","message":"All three exact bytes and thirteen unchanged guards verified by deterministic fixture; no native execution"}`
  }else{repairs++}
  cfg.History=append(cfg.History,cfg.Next...)
  cfg.History=append(cfg.History,agentchat.HistoryItem{Type:"function_call",CallID:call.CallID,Name:call.Name,Arguments:call.Arguments})
  cfg.Next=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:call.CallID,Content:output}}
 }
 t.Fatal("synthetic edit benchmark exhausted its four-call limit")
}
func TestAgentUCPSyntheticEditBenchmarkGuardedIntent(t *testing.T){
 identity:=patchtool.ProjectIdentity{Key:"benchmark",ID:"4fb18d97-cbc2-433b-8234-538b32ed0189"}
 for _,compact:=range []bool{false,true}{
  f:=newUCPSyntheticEdit(t,identity)
  build:=func(raw string)(string,string){
   if compact{b,_:=json.Marshal(map[string]string{"e":raw});return uce.ToolName,string(b)}
   b,_:=json.Marshal(map[string]string{"name":"edit","patch_python":raw,"patch_manifest":""});return "taskdeck_submit_patch",string(b)
  }
  raw:=f.legacyScript;if compact{raw=f.compactProgram}
  name,args:=build(raw);if !f.validate(name,args,compact){t.Fatal("matched fixture rejected",compact)}
  bad:=strings.Replace(raw,"new3","wrong",1);name,args=build(bad);if f.validate(name,args,compact){t.Fatal("wrong target bytes accepted")}
  if compact{bad=strings.Replace(raw," F16","",1)}else{bad=strings.Replace(raw,ucpFixtureDigest("dependency 13\n"),strings.Repeat("0",64),1)}
  name,args=build(bad);if f.validate(name,args,compact){t.Fatal("missing/wrong guard accepted")}
  f.apply(t)
 }
}
