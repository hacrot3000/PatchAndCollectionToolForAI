package server

import (
 "encoding/json"
 "fmt"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentCacheEpochAppendAndPolicyReset(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"Original task"}}}
  p:=agentchat.ProviderConfig{APIType:api}
  model:=agentchat.ModelConfig{MaxInputTokens:65536}
  c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"Trusted policy",EnableCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"Continue"}}}
  first,e,_,err:=agentBuildContextEpoch(x,model,p,c,nil,true)
  if err!=nil||e==nil{t.Fatalf("first epoch: %v",err)}
  x.History=append(x.History,c.Next...)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"})
  c.Next=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"read",Content:"native receipt"}}
  second,next,reason,err:=agentBuildContextEpoch(x,model,p,c,e,true)
  if err!=nil||next==nil||reason!="append_only"||e.ID!=next.ID{t.Fatalf("reuse %s: %v",reason,err)}
  var a,b struct{Instructions string;Input []json.RawMessage}
  if json.Unmarshal(first,&a)!=nil||json.Unmarshal(second,&b)!=nil{t.Fatal("invalid payload")}
  if a.Instructions!=b.Instructions||len(a.Input)>=len(b.Input){t.Fatal("prefix did not remain stable")}
  for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("old wire input changed")}}
  if strings.Count(string(second),"native receipt")!=1{t.Fatal("receipt duplicated")}
  c.Instructions="Updated trusted policy: collection disabled";c.EnableCollectionTool=false
  third,_,why,err:=agentBuildContextEpoch(x,model,p,c,next,true)
  if err!=nil||why=="append_only"||!strings.Contains(string(third),"Updated trusted policy"){t.Fatalf("policy reset: %s %v",why,err)}
 }
}


func TestAgentCacheEpochCurrentPlanAndRevocationRemainTrusted(t *testing.T){
 x:=agentchat.Session{ProjectID:"project-id",TaskPlan:&agentchat.TaskPlan{Goal:"audit source",State:"active",Steps:[]agentchat.TaskPlanStep{{ID:"one",Title:"inspect",Status:"pending",Acceptance:"read exact file"}}}}
 stable,current:=agentChatInstructionsWithAutomationParts(x,true,"project")
 if !strings.Contains(current,"audit source")||strings.Contains(stable,"audit source"){t.Fatal("owner plan not separated")}
 x.TaskPlan.Goal="updated objective";x.TaskPlan.Steps[0].Acceptance="verify receipt"
 stable2,current2:=agentChatInstructionsWithAutomationParts(x,true,"project")
 if stable2!=stable||current2==current||!strings.Contains(current2,"updated objective"){t.Fatal("mutable plan affects static policy or failed to refresh")}
 cfg:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:stable2,CurrentInstructions:current2,EnableCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"Continue"}}}
 body,err:=agentchat.BuildResponsesRequest(cfg);if err!=nil{t.Fatal(err)}
 var wire struct{Instructions string;Input []json.RawMessage}
 if json.Unmarshal(body,&wire)!=nil||!strings.HasSuffix(wire.Instructions,current2)||len(wire.Input)!=1||strings.Contains(string(wire.Input[0]),"updated objective"){t.Fatal("trusted plan demoted to history")}
 disabled:=false;x.AutoCollection=&disabled
 revoked,_:=agentChatInstructionsWithAutomationParts(x,true,"project")
 if revoked==stable||!strings.Contains(revoked,"Collection has been disabled"){t.Fatal("revocation was deferred to retain cache")}
}

func TestAgentCacheEpochOptionalAdviceCannotBlockMandatoryRequest(t *testing.T){
 // Find the exact native contract overhead with the real request builder.
 c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"x",EnableCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"mandatory owner instruction"}}}
 body,err:=agentchat.BuildResponsesRequest(c);if err!=nil{t.Fatal(err)}
 var wire struct{Instructions string}
 if json.Unmarshal(body,&wire)!=nil{t.Fatal("invalid request")}
 c.Instructions=strings.Repeat("x",(1<<20)-len(wire.Instructions)+1)
 got,_,reason,err:=agentBuildContextEpoch(agentchat.Session{},agentchat.ModelConfig{MaxInputTokens:4000000},agentchat.ProviderConfig{APIType:"responses"},c,nil,false)
 if err!=nil||!strings.Contains(reason,"optional_advice_omitted")||!strings.Contains(string(got),"mandatory owner instruction"){t.Fatalf("optional guidance prevented valid request: %s %v",reason,err)}
}


func TestAgentCacheEpochStatefulBoundaryResetsDerivedCheckpoint(t *testing.T){
 store,err:=agentchat.NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=agentchat.NewSession("local","/project","project-id","gateway","m",agentchat.Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"goal"}}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 s:=&Server{Workspace:x.Workspace}
 p:=agentchat.ProviderConfig{APIType:"responses",ID:"gateway"}
 model:=agentchat.ModelConfig{MaxInputTokens:65536}
 c:=agentchat.RequestConfig{Model:"m",Instructions:"trusted policy",Mode:agentchat.Stateless,Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
 if _,err=s.agentBuildCachedContextRequest(store,x,model,p,"credential",c);err!=nil{t.Fatal(err)}
 if old,e:=store.ReadCacheEpoch(x.ID,x.Owner,x.Revision);e!=nil||old==nil{t.Fatalf("expected stateless checkpoint: %v",e)}
 c.Mode=agentchat.PreviousResponse;c.PreviousResponseID="resp_1"
 if _,err=s.agentBuildCachedContextRequest(store,x,model,p,"credential",c);err!=nil{t.Fatal(err)}
 if old,e:=store.ReadCacheEpoch(x.ID,x.Owner,x.Revision);e!=nil||old!=nil{t.Fatalf("stateful boundary retained stateless checkpoint: %v",e)}
 fresh,err:=store.Get(x.ID,x.Owner);if err!=nil||fresh.Revision!=x.Revision||len(fresh.History)!=1||fresh.History[0].Content!="goal"{t.Fatal("derived checkpoint change mutated session")}
}


// Local acceptance: same project, same store, independent conversations and
// independently reopened stores. No simulated upstream cache hit claims.
func TestAgentCacheEpochConcurrentConversationsTwentyTurns(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 store,err:=agentchat.NewStore(dir);if err!=nil{t.Fatal(err)}
 model:=agentchat.ModelConfig{ID:"m",MaxInputTokens:65536}
 type fixture struct{x agentchat.Session;p agentchat.ProviderConfig}
 var fixtures []fixture
 for _,api:=range []string{"responses","chat_completions"}{
  for i:=0;i<2;i++{
   p:=agentchat.ProviderConfig{APIType:api,ID:"gateway",BaseURL:"https://gateway.example/v1",CacheAffinity:"both",Models:[]agentchat.ModelConfig{model}}
   x,e:=agentchat.NewSession("local","/project","project-id",p.ID,model.ID,agentchat.Stateless);if e!=nil{t.Fatal(e)}
   // Half the cases represent an existing conversation from before epochs.
   if i==0{x.History=[]agentchat.HistoryItem{{Type:"user",Content:"existing goal "+x.ID},{Type:"assistant",Content:"existing answer"}}}
   x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}
   fixtures=append(fixtures,fixture{x,p})
  }
 }
 keys:=map[string]bool{}
 for _,f:=range fixtures{
  key:=agentchat.ProviderAffinityKey(f.x,f.p,model.ID)
  if key==""||keys[key]{t.Fatal("affinity collision")};keys[key]=true
 }
 for _,f:=range fixtures{
  f:=f
  t.Run(f.p.APIType+"/"+f.x.ID,func(t *testing.T){
   t.Parallel()
   x,p:=f.x,f.p
   s:=&Server{Workspace:x.Workspace}
   st,e:=agentchat.NewStore(dir);if e!=nil{t.Fatal(e)}
   var prior struct{Instructions string;Input []json.RawMessage;Key string `json:"prompt_cache_key"`}
   epochID:=""
   for turn:=0;turn<20;turn++{
    if turn%5==0{st,e=agentchat.NewStore(dir);if e!=nil{t.Fatal(e)};s=&Server{Workspace:x.Workspace};x,e=st.Get(x.ID,x.Owner);if e!=nil{t.Fatal(e)}}
    message:=agentchat.HistoryItem{Type:"user",Content:fmt.Sprintf("turn %d for %s",turn,x.ID)}
    cfg:=agentchat.RequestConfig{Model:model.ID,Mode:agentchat.Stateless,Instructions:"trusted stable policy",Next:[]agentchat.HistoryItem{message}}
    body,e:=s.agentBuildCachedContextRequest(st,x,model,p,"credential",cfg);if e!=nil{t.Fatal(e)}
    var current struct{Instructions string;Input []json.RawMessage;Key string `json:"prompt_cache_key"`}
    if json.Unmarshal(body,&current)!=nil||current.Key!=agentchat.ProviderAffinityKey(x,p,model.ID){t.Fatal("incorrect key")}
    if turn>0{
     if current.Instructions!=prior.Instructions||len(current.Input)!=len(prior.Input)+2{t.Fatal("unexpected prefix growth")}
     for i,v:=range prior.Input{if string(current.Input[i])!=string(v){t.Fatalf("prefix changed at item %d turn %d",i,turn)}}
    }
    if p.APIType=="chat_completions"{if _,e=agentchat.BuildChatCompletionsRequest(body);e!=nil{t.Fatal(e)}}
    old,e:=st.ReadCacheEpoch(x.ID,x.Owner,x.Revision);if e!=nil||old==nil{t.Fatalf("checkpoint missing: %v",e)}
    if turn==0{epochID=old.ID}else if old.ID!=epochID{t.Fatal("epoch changed during bounded append-only sequence")}
    x.History=append(x.History,message,agentchat.HistoryItem{Type:"assistant",Content:"answer"})
    x,e=st.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
    prior=current
   }
   t.Logf("20 local turns, 4 store reopens, exact input prefix and stable affinity for %s",p.APIType)
  })
 }
}

func TestAgentFullHistoryUntilActualContextLimit(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   goal:=agentchat.HistoryItem{Type:"user",Content:"Original objective"}
   x:=agentchat.Session{History:[]agentchat.HistoryItem{goal}}
   for i:=0;i<12;i++{
    id:=fmt.Sprintf("read-%d",i)
    x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:fmt.Sprintf("finding-%d ",i)+strings.Repeat("important finding ",200)},agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:strings.Repeat("exact source ",4000)})
   }
   model:=agentchat.ModelConfig{MaxInputTokens:32768}
   p:=agentchat.ProviderConfig{APIType:api}
   cfg:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted",Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
   for _,dynamic:=range []string{"first guidance","changed guidance"}{
    cfg.CurrentInstructions=dynamic
    body,_,reason,err:=agentBuildContextEpoch(x,model,p,cfg,nil,true)
    if err!=nil||reason!="full_history"{t.Fatalf("premature compact: %s %v",reason,err)}
    var wire struct{Input []map[string]string}
    if json.Unmarshal(body,&wire)!=nil||len(wire.Input)!=len(x.History)+1{t.Fatal("history was discarded")}
    for i,it:=range x.History{
     if it.Type=="function_call_output"&&wire.Input[i]["output"]!=it.Content{t.Fatal("receipt changed")}
     if it.Type=="assistant"&&wire.Input[i]["content"]!=it.Content{t.Fatal("finding changed")}
    }
   }
   for len(x.History)<256{x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"old narration"})}
   body,_,reason,err:=agentBuildContextEpoch(x,model,p,cfg,nil,true)
   if err!=nil||reason!="full_history"{t.Fatalf("small projection overflow compacted: %s %v",reason,err)}
   cfg.Next=[]agentchat.HistoryItem{{Type:"user",Content:"continue"},{Type:"assistant",Content:"a"},{Type:"assistant",Content:"b"},{Type:"assistant",Content:"c"},{Type:"assistant",Content:"d"}}
   body,_,reason,err=agentBuildContextEpoch(x,model,p,cfg,nil,true)
   if err!=nil||reason!="compact_local_limit"||!strings.Contains(string(body),goal.Content)||!strings.Contains(string(body),"continue"){t.Fatalf("actual local item limit recovery: %s %v",reason,err)}
  })
 }
}


func TestAgentFullHistoryEpochMetadataOnlyAcrossPatchAndSoftBudget(t *testing.T){
 x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"owner goal"},{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"patch",Arguments:`{"patch_python":"private source"}`},{Type:"function_call_output",CallID:"patch",Content:strings.Repeat("private receipt ",1000)}}}
 p:=agentchat.ProviderConfig{APIType:"responses",ID:"gateway"}
 model:=agentchat.ModelConfig{MaxInputTokens:1024}
 c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted policy",Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
 first,old,_,err:=agentBuildContextEpoch(x,model,p,c,nil,true)
 if err!=nil||old==nil||len(old.Visible)!=0||old.VisibleCount!=4{t.Fatalf("metadata checkpoint: %+v %v",old,err)}
 if !strings.Contains(string(first),"private receipt"){t.Fatal("full history changed")}
 x.History=append(x.History,c.Next...)
 x.History[len(x.History)-1].RequestAt="2026-11-26T00:00:00Z"
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"answer"})
 c.Next=[]agentchat.HistoryItem{{Type:"user",Content:"continue again"}}
 second,next,why,err:=agentBuildContextEpoch(x,model,p,c,old,true)
 if err!=nil||next==nil||next.ID!=old.ID||why!="append_only"||len(next.Visible)!=0{t.Fatalf("full history epoch: %s %+v %v",why,next,err)}
 var a,b struct{Input []json.RawMessage}
 if json.Unmarshal(first,&a)!=nil||json.Unmarshal(second,&b)!=nil||len(b.Input)!=len(a.Input)+2{t.Fatal("full history growth")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("actual wire prefix changed")}}
 x.History[2].Content="different receipt"
 _,next,why,err=agentBuildContextEpoch(x,model,p,c,old,true)
 if err!=nil||next==nil||next.ID==old.ID||why!="full_history"{t.Fatal("changed receipt retained old diagnostic epoch")}
}


func TestAgentCacheEpochTracksActualToolsAndInstructions(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  p:=agentchat.ProviderConfig{APIType:api}
  model:=agentchat.ModelConfig{MaxInputTokens:65536}
  x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"goal"}}}
  c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted",Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
  _,a,_,e:=agentBuildContextEpoch(x,model,p,c,nil,true)
  if e!=nil||a==nil{t.Fatal(e)}
  c.EnableCollectionTool=true
  _,b,why,e:=agentBuildContextEpoch(x,model,p,c,a,true)
  if e!=nil||b==nil||b.ID==a.ID||why=="append_only"{t.Fatal("changed tool authority not reflected",e,why)}
  c.CurrentInstructions="current plan changed"
  _,d,why,e:=agentBuildContextEpoch(x,model,p,c,b,true)
  if e!=nil||d==nil||d.ID==b.ID||why=="append_only"{t.Fatal("changed trusted guidance not reflected",e,why)}
 }
}


func TestAgentCachedContextCanonicalLedgerBeforeCompactProjection(t *testing.T){
 x:=agentchat.Session{History:[]agentchat.HistoryItem{
  {Type:"user",Content:"owner goal"},
  {Type:"function_call",CallID:"failed",Name:"taskdeck_submit_patch",Arguments:`{"patch_python":"private historical source"}`},
  {Type:"function_call_output",CallID:"failed",Content:`{"status":"FAIL","run_id":"old-run","message":"failed native patch"}`},
 }}
 x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"failed",Name:"taskdeck_submit_patch",Status:"error",FeedbackSent:true,FeedbackStatus:"acknowledged",Result:x.History[2].Content}}
 original:=x.History[2].Content
 c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted",EnableCompactCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
 s:=&Server{}
 for _,api:=range []string{"responses","chat_completions"}{
  body,e:=s.agentBuildCachedContextRequest(nil,x,agentchat.ModelConfig{MaxInputTokens:65536},agentchat.ProviderConfig{APIType:api},"",c)
  if e!=nil||strings.Contains(string(body),"private historical source")||!strings.Contains(string(body),"old-run"){t.Fatal("canonical ledger summary lost",api,e)}
  if x.History[2].Content!=original||x.ToolCalls[0].Result!=original{t.Fatal("canonical receipt mutated")}
 }
}


func TestAgentCacheEpochTrustedSuffixScopeUsesActualWireLayout(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"goal"},{Type:"assistant",Content:"verified observation"}}}
   p:=agentchat.ProviderConfig{APIType:api}
   m:=agentchat.ModelConfig{MaxInputTokens:65536}
   c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted static policy",CurrentInstructions:"\nCurrent objective A",TrustedCurrentSuffix:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
   first,old,_,e:=agentBuildContextEpoch(x,m,p,c,nil,true)
   if e!=nil||old==nil||old.VisibleCount!=3{t.Fatal("initial suffix epoch",e)}
   c.CurrentInstructions="\nCurrent objective B"
   second,same,why,e:=agentBuildContextEpoch(x,m,p,c,old,true)
   if e!=nil||same==nil||same.ID!=old.ID||why!="stable_prefix_identical"{t.Fatal("dynamic guidance reset stable prefix",why,e)}
   if string(first)==string(second)||!strings.Contains(string(second),"Current objective B")||strings.Contains(string(second),"Current objective A"){t.Fatal("stale guidance or unchanged actual payload")}
   x.History=append(x.History,c.Next...)
   c.Next=[]agentchat.HistoryItem{{Type:"user",Content:"new turn"}}
   _,next,why,e:=agentBuildContextEpoch(x,m,p,c,same,true)
   if e!=nil||next==nil||next.ID!=same.ID||why!="stable_prefix_append_only"{t.Fatal("append prefix",why,e)}
   c.TrustedCurrentSuffix=false
   _,inline,why,e:=agentBuildContextEpoch(x,m,p,c,next,true)
   if e!=nil||inline==nil||inline.ID==next.ID||why!="full_history"{t.Fatal("layout change not reset",why,e)}
   c.CurrentInstructions="\nCurrent objective C"
   _,changed,why,e:=agentBuildContextEpoch(x,m,p,c,inline,true)
   if e!=nil||changed==nil||changed.ID==inline.ID||why!="full_history"{t.Fatal("actual inline instruction change hidden",why,e)}
  })
 }
}


// No live grant is supplied by this fixture. It exercises the serialized
// policy and exact tool-pair boundary, not execution or owner approval.
func TestAgentCacheOwnerFeedbackPolicyStaysStableAcrossReceiptKinds(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   x:=agentchat.Session{Owner:"local",ProjectID:"project-id",History:[]agentchat.HistoryItem{{Type:"user",Content:"Original objective"}}}
   p:=agentchat.ProviderConfig{APIType:api}
   m:=agentchat.ModelConfig{MaxInputTokens:65536}
   var epoch *agentchat.CacheEpoch
   var old []json.RawMessage
   var policy string
   // The toolset and live settings are deliberately held constant;
   // genuine permission/plan changes are covered by the revocation test.
   for i,name:=range []string{"taskdeck_ask_user","taskdeck_automation_permission","taskdeck_database_permission","taskdeck_collect_workspace"}{
    callID:=fmt.Sprintf("cache-owner-%d",i)
    x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:name,CallID:callID,Arguments:"{}"})
    receipt:=agentchat.HistoryItem{Type:"function_call_output",CallID:callID,Content:fmt.Sprintf("fixture exact receipt %d",i)}
    stable,current:=agentChatInstructionsWithAutomationParts(x,true,"project")
    if current!=""||!strings.Contains(stable,agentOwnerFeedbackInstructions){t.Fatal("owner feedback rules not in fixed trusted policy")}
    c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:stable,CurrentInstructions:current,EnableCollectionTool:true,EnableAskUserTool:true,EnableDatabaseTools:true,Next:[]agentchat.HistoryItem{receipt}}
    body,next,reason,e:=agentBuildContextEpoch(x,m,p,c,epoch,true)
    if e!=nil||next==nil{t.Fatal("build",e)}
    var wire struct{Instructions string;Input []json.RawMessage;Messages []json.RawMessage}
    if api=="chat_completions"{
     converted,err:=agentchat.BuildChatCompletionsRequest(body);if err!=nil{t.Fatal(err)}
     if json.Unmarshal(converted,&wire)!=nil||len(wire.Messages)<2{t.Fatal("invalid chat")}
     wire.Instructions=string(wire.Messages[0]);wire.Input=wire.Messages[1:]
    }else if json.Unmarshal(body,&wire)!=nil{t.Fatal("invalid responses")}
    if !strings.Contains(wire.Instructions,"not enduring authority"){t.Fatal("missing trusted interpretation rule")}
    if i>0{
     if reason!="append_only"||next.ID!=epoch.ID||wire.Instructions!=policy||len(wire.Input)<=len(old){t.Fatalf("feedback invalidated prefix: %s",reason)}
     for j:=range old{if string(old[j])!=string(wire.Input[j]){t.Fatalf("history item %d rewritten",j)}}
    }
    if strings.Count(string(body),receipt.Content)!=1{t.Fatal("receipt not exact and singular")}
    policy,old,epoch=wire.Instructions,wire.Input,next
    x.History=append(x.History,receipt)
   }
   // A tool capability loss must not remove the historical receipt rule.
   stable,_:=agentChatInstructionsWithAutomationParts(x,false,"project")
   if !strings.Contains(stable,agentOwnerFeedbackInstructions){t.Fatal("historical owner decision rule dropped")}
  })
 }
}


// The bounded wire allowance avoids a temporary compact even on paths
// that must stage before Save. Collection still checkpoints at its archive
// boundary and continues from the actual saved journal.
func TestAgentCacheArchiveBoundaryAvoidsTransientCompaction(t *testing.T) {
 store,err:=agentchat.NewStore(filepath.Join(t.TempDir(),"private"))
 if err!=nil{t.Fatal(err)}
 x,err:=agentchat.NewSession("local","/project","id","provider","model",agentchat.Stateless)
 if err!=nil{t.Fatal(err)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}
 x.Status="requesting_ai"
 for i:=0;i<127;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:`{"c":"ls ."}`},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:"verified observation "+id})
 }
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:"boundary",Name:"taskdeck_collect_workspace",Arguments:`{"c":"ls ."}`})
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 next:=agentchat.HistoryItem{Type:"function_call_output",CallID:"boundary",Content:"exact boundary receipt"}
 p:=agentchat.ProviderConfig{APIType:"responses"}
 m:=agentchat.ModelConfig{MaxInputTokens:65536}
 c:=agentchat.RequestConfig{Model:"model",Instructions:"policy",Mode:agentchat.Stateless,EnableCollectionTool:true,EnableCompactCollectionTool:true,Next:[]agentchat.HistoryItem{next}}
 if len(x.History)+1<=agentchat.CollectionHistoryArchiveBoundary(x){t.Fatal("boundary not detected")}
 _,_,why,err:=agentBuildContextEpoch(x,m,p,c,nil,true)
 if err!=nil||why!="full_history"{t.Fatal("bounded projection headroom lost",why,err)}
 x.History=append(x.History,next)
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.HistoryArchiveParts!=1||x.History[0].Content!="Original goal"||x.History[len(x.History)-1]!=next{t.Fatal("archive lost current receipt or original goal")}
 if agentchat.CollectionHistoryArchiveBoundary(x)!=256{t.Fatal("provider archive note reduced journal capacity")}
 projection:=x;projection.History=x.History[:len(x.History)-1]
 body,epoch,why,err:=agentBuildContextEpoch(projection,m,p,c,nil,true)
 if err!=nil||epoch==nil||why!="full_history"||strings.Count(string(body),"exact boundary receipt")!=1{t.Fatal("unexpected post-archive projection",why,err)}
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"after",Arguments:`{"c":"ls ."}`})
 c.Next=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"after",Content:"next exact receipt"}}
 _,nextEpoch,why,err:=agentBuildContextEpoch(x,m,p,c,epoch,true)
 if err!=nil||nextEpoch==nil||nextEpoch.ID!=epoch.ID||why!="append_only"{t.Fatal("second reset after archive",why,err)}
}


func TestAgentCacheProjectionHeadroomPreservesArchiveNotesAndCurrentFeedback(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   x:=agentchat.Session{}
   x.ArchivedHistoryItems=100;x.HistoryArchiveParts=1;x.ArchivedPatchCalls=1
   x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}
   for len(x.History)<254{x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"exact retained evidence"})}
   x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_edit",CallID:"a",Arguments:"{}"},agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_edit",CallID:"b",Arguments:"{}"})
   c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted policy",Next:[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"a",Content:"exact feedback A"},{Type:"function_call_output",CallID:"b",Content:"exact feedback B"}}}
   before,_:=json.Marshal(x.History)
   body,epoch,why,e:=agentBuildContextEpoch(x,agentchat.ModelConfig{MaxInputTokens:65536},agentchat.ProviderConfig{APIType:api},c,nil,true)
   if e!=nil||why!="full_history"||epoch==nil||epoch.VisibleCount!=agentchat.MaxProviderProjectionItems{t.Fatal("full feedback projection lost",why,e,epoch)}
   var req struct{Input []json.RawMessage}
   if json.Unmarshal(body,&req)!=nil||len(req.Input)!=260{t.Fatal("unexpected wire item count")}
   for _,v:=range []string{"Original goal","100 older history items","1 completed Native Patch receipts","exact feedback A","exact feedback B"}{if strings.Count(string(body),v)!=1{t.Fatal("missing/duplicate exact projection",v)}}
   after,_:=json.Marshal(x.History);if string(before)!=string(after){t.Fatal("canonical history rewritten")}
   // Ordinary builder still rejects the same unprojected 258 items.
   c.History=x.History
   if _,e=agentchat.BuildResponsesRequest(c);e==nil{t.Fatal("ordinary limit widened")}
  })
 }
}


func TestAgentCacheCorrectionPolicyUsesCurrentMutationMode(t *testing.T){
 for _,mode:=range []string{"uce","legacy","off"}{
  t.Run(mode,func(t *testing.T){
   t.Setenv("TASKDECK_EDIT_MODE",mode)
   x:=agentchat.Session{Owner:"local",ProjectID:"p"}
   stable,current:=agentChatInstructionsWithAutomationParts(x,true,"project")
   if !strings.Contains(stable,agentPatchCorrectionPolicy)||strings.Contains(current,"PATCH CORRECTION"){t.Fatal("correction policy is not fixed")}
   correction:=agentPatchCorrectionModePolicy(true)
   switch mode{
   case "uce":if !strings.Contains(correction,"taskdeck_edit")||strings.Contains(correction,"taskdeck_submit_patch"){t.Fatal("legacy schema in UCE correction")}
   case "legacy":if !strings.Contains(correction,"taskdeck_submit_patch")||strings.Contains(correction,"taskdeck_edit"){t.Fatal("legacy schema lost")}
   case "off":if !strings.Contains(correction,"Mutation is disabled"){t.Fatal("mutation denial lost")}
   }
   // The actual receipt remains the only failure fact; no synthetic
   // acknowledgement, approval or correction is added to history.
   for _,api:=range []string{"responses","chat_completions"}{
    p:=agentchat.ProviderConfig{APIType:api}
    m:=agentchat.ModelConfig{MaxInputTokens:65536}
    x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original goal"}}
    c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:stable,CurrentInstructions:current,EnableCollectionTool:true,EnableEditTool:mode=="uce",EnablePatchTool:mode=="legacy",Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
    first,a,_,e:=agentBuildContextEpoch(x,m,p,c,nil,true);if e!=nil||a==nil{t.Fatal(e)}
    x.History=append(x.History,c.Next...)
    tool:="taskdeck_edit";if mode=="legacy"{tool="taskdeck_submit_patch"}
    x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:tool,CallID:"failed",Arguments:"{}"})
    c.Next=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"failed",Content:"exact repairable failure receipt"}}
    second,next,why,e:=agentBuildContextEpoch(x,m,p,c,a,true)
    if e!=nil||next==nil||next.ID!=a.ID||why!="append_only"{t.Fatal("correction receipt reset prefix",why,e)}
    var before,after struct{Instructions string;Input []json.RawMessage}
    if json.Unmarshal(first,&before)!=nil||json.Unmarshal(second,&after)!=nil||before.Instructions!=after.Instructions||strings.Count(string(second),"exact repairable failure receipt")!=1{t.Fatal("fixed policy or exact receipt changed")}
    for i:=range before.Input{if string(before.Input[i])!=string(after.Input[i]){t.Fatal("prefix item changed",i)}}
   }
   if strings.Contains(agentPatchCorrectionInstruction,"taskdeck_submit_patch")||strings.Contains(agentPatchCorrectionInstruction,"taskdeck_edit"){t.Fatal("recovery message pinned obsolete mutation tool")}
  })
 }
}

func TestAgentOrderedArchiveProjectionPreservesWirePrefix(t *testing.T){
 store,e:=agentchat.NewStore(filepath.Join(t.TempDir(),"private"));if e!=nil{t.Fatal(e)}
 x,e:=agentchat.NewSession("local","/project","id","provider","model",agentchat.Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<127;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:`{"c":"read a"}`},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:"source "+id})
 }
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"boundary",Arguments:`{"c":"read a"}`})
 x.Status="requesting_ai"
 x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}
 next:=agentchat.HistoryItem{Type:"function_call_output",CallID:"boundary",Content:"exact boundary receipt"}
 server:=&Server{}
 m:=agentchat.ModelConfig{MaxInputTokens:65536}
 c:=agentchat.RequestConfig{Model:"model",Mode:agentchat.Stateless,Instructions:"trusted",EnableCollectionTool:true,EnableCompactCollectionTool:true,Next:[]agentchat.HistoryItem{next}}
 // First wire is built before the journal crosses its storage limit.
 p:=agentchat.ProviderConfig{APIType:"responses"}
 first,e:=server.agentBuildCachedContextRequest(store,x,m,p,"",c);if e!=nil{t.Fatal(e)}
 x.History=append(x.History,next)
 x,e=store.Save(x,x.Revision);if e!=nil||x.HistoryArchiveParts==0{t.Fatal("archive boundary",e)}
 // Append several turns beyond the previous 260-item wire limit.
 for i:=0;i<10;i++{x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:fmt.Sprintf("Owner direction %d",i)},agentchat.HistoryItem{Type:"assistant",Content:fmt.Sprintf("Decision %d",i)})}
 c.Next=[]agentchat.HistoryItem{{Type:"user",Content:"next step"}}
 second,e:=server.agentBuildCachedContextRequest(store,x,m,p,"",c);if e!=nil{t.Fatal(e)}
 var a,b struct{Instructions string;Input []json.RawMessage;Tools json.RawMessage}
 if json.Unmarshal(first,&a)!=nil||json.Unmarshal(second,&b)!=nil||len(b.Input)<=agentchat.MaxProviderProjectionItems||len(a.Input)!=257||a.Instructions!=b.Instructions||string(a.Tools)!=string(b.Tools){t.Fatal("full restored projection lost")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatalf("archive changed provider prefix at %d",i)}}
 if _,e=agentchat.BuildChatCompletionsRequest(second);e!=nil{t.Fatal("restored chat completions rejected",e)}
 if strings.Count(string(second),"exact boundary receipt")!=1||strings.Contains(string(second),"older history items stored"){t.Fatal("duplicate receipt or obsolete archive note")}
}

func TestAgentFullHistoryTriesWithoutOptionalAdviceBeforeCompacting(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}}
   for i:=0;i<8;i++{x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:strings.Repeat("x",500<<10)})}
   x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"important decision"})
   c:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"trusted",EnableCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
   c.History=x.History
   baseline,e:=agentchat.BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
   m,e:=agentchat.MeasureProviderPayload(api,baseline);if e!=nil{t.Fatal(e)}
   size:=m.WireBytes;if len(baseline)>size{size=len(baseline)}
   padding:=(4<<20)-size-128
   if padding<1||padding>500<<10{t.Fatal("invalid boundary fixture",padding)}
   x.History[len(x.History)-1].Content+=strings.Repeat("y",padding)
   baseline,e=agentchat.BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
   if _,e=agentchat.MeasureProviderPayload(api,baseline);e!=nil{t.Fatal(e)}
   body,_,why,e:=agentBuildContextEpoch(x,agentchat.ModelConfig{MaxInputTokens:1024},agentchat.ProviderConfig{APIType:api},c,nil,true)
   if e!=nil||!strings.Contains(why,"optional_advice_omitted")||strings.Contains(why,"compact_local_limit")||string(body)!=string(baseline){t.Fatal("optional advice triggered lossy recovery",why,e)}
  })
 }
}

func TestAgentOrderedPatchArchiveKeepsProviderPrefix(t *testing.T){
 store,e:=agentchat.NewStore(filepath.Join(t.TempDir(),"private"));if e!=nil{t.Fatal(e)}
 x,e:=agentchat.NewSession("local","/project","id","provider","model",agentchat.Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}
 add:=func(i int){
  id:=fmt.Sprintf("patch-%d",i)
  status:="PASS";state:="done";if i==0{status="FAIL";state="error"}
  body:=fmt.Sprintf(`{"status":%q,"run_id":%q}`,status,id)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:id,Arguments:`{"name":"change"}`},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:body})
  x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",CallID:id,Status:state,Result:body,FeedbackSent:true,FeedbackStatus:"acknowledged"})
 }
 for i:=0;i<23;i++{add(i)}
 x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}
 server:=&Server{}
 model:=agentchat.ModelConfig{MaxInputTokens:1024}
 p:=agentchat.ProviderConfig{APIType:"responses"}
 c:=agentchat.RequestConfig{Model:"model",Mode:agentchat.Stateless,Instructions:"trusted",EnablePatchTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"continue"}}}
 first,e:=server.agentBuildCachedContextRequest(store,x,model,p,"",c);if e!=nil{t.Fatal(e)}
 x.History=append(x.History,c.Next...)
 add(23)
 x,e=store.Save(x,x.Revision);if e!=nil||x.ArchivedPatchCalls==0{t.Fatal("patch archive boundary",e)}
 c.Next=[]agentchat.HistoryItem{{Type:"user",Content:"next step"}}
 second,e:=server.agentBuildCachedContextRequest(store,x,model,p,"",c);if e!=nil{t.Fatal(e)}
 var a,b struct{Instructions string;Input []json.RawMessage;Tools json.RawMessage}
 if json.Unmarshal(first,&a)!=nil||json.Unmarshal(second,&b)!=nil||len(b.Input)!=len(a.Input)+3||a.Instructions!=b.Instructions||string(a.Tools)!=string(b.Tools){t.Fatal("restored patch projection changed envelope")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("archival changed prefix at",i)}}
 if strings.Contains(string(second),"completed Native Patch receipts"){t.Fatal("obsolete patch archive note")}
}
