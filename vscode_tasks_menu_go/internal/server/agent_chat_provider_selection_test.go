package server

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentHotSelectionFixture(t *testing.T)(*Server,string,agentchat.ProviderConfig){
 t.Helper()
 s,id:=newAgentConversationFixture(t,"stateless")
 p:=agentProviderFixture();p.ID="hot-selection-second";p.Name="Second provider";p.Models[0].ID="second-model"
 registry,e:=s.agentChatProviders();if e!=nil{t.Fatal(e)}
 if e=registry.Put("local",p);e!=nil{t.Fatal(e)}
 if e=s.ConnectionSecrets.Put(agentProviderSecretID(s.Workspace,"local",p.ID),[]byte("SECOND-KEY"));e!=nil{t.Fatal(e)}
 caps,e:=s.agentChatCapabilities();if e!=nil{t.Fatal(e)}
 if e=caps.Put("local",agentchat.CapabilityRecord{ProviderID:p.ID,ModelID:p.Models[0].ID,Fingerprint:agentchat.CapabilityFingerprint(p,p.Models[0]),Version:agentchat.CapabilityProbeVersion,Capabilities:map[string]string{agentchat.ProbeToolCalling:agentchat.CapabilityVerified},ProbedAt:time.Now().UTC()});e!=nil{t.Fatal(e)}
 return s,id,p
}
func selectHotProvider(t *testing.T,s *Server,id string,p agentchat.ProviderConfig,effort string){
 t.Helper()
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 before,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/selection",map[string]any{"provider_id":p.ID,"model_id":p.Models[0].ID,"reasoning_effort":effort,"expected_revision":before.Revision,"confirm_external":true})
 if w.Code!=200{t.Fatalf("selection: %d %s",w.Code,w.Body)}
 after,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if after.Revision!=before.Revision||after.ProviderID!=before.ProviderID||after.ModelID!=before.ModelID||
    after.NextSelection==nil||after.NextSelection.ProviderID!=p.ID||after.NextSelection.ReasoningEffort!=effort{
  t.Fatalf("selection mutated active turn or was not saved: %+v",after.NextSelection)
 }
 if before.ProviderRun!=nil&&(after.ProviderRun==nil||after.ProviderRun.ID!=before.ProviderRun.ID||after.ProviderRun.PayloadSHA256!=before.ProviderRun.PayloadSHA256){t.Fatal("active request mutated by selection")}
}
func TestAgentLiveProviderSelectionChangesNextRetry(t *testing.T){
 s,id,second:=agentHotSelectionFixture(t)
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 p:=agentProviderFixture();m:=p.Models[0];key:="TEST-KEY";tools:=true
 x.History=[]agentchat.HistoryItem{
  {Type:"user",Content:"original goal"},
  {Type:"function_call",CallID:"read",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"a"}]}`},
  {Type:"function_call_output",CallID:"read",Content:`{"status":"PASS","text":"exact native receipt"}`},
 }
 x.Status="requesting_ai";x.RetryMode=agentchat.RetryUnlimited
 payload,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:m.ID,Instructions:"trusted instructions",Mode:agentchat.Stateless,History:x.History[:2],Next:x.History[2:],ReasoningEffort:"medium"});if e!=nil{t.Fatal(e)}
 if e=prepareAgentProviderRun(store,&x,"collection","read",p,m,payload);e!=nil{t.Fatal(e)}
 if e=agentPinActiveTurnBinding(&x,agentchat.Stateless,p,m,"medium",[]byte(key),payload,"");e!=nil{t.Fatal(e)}
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 if e=markAgentProviderSending(store,&x);e!=nil{t.Fatal(e)}
 oldRun:=x.ProviderRun.ID
 calls,waits:=0,0
 s.AgentChatCall=func(_ context.Context,actual agentchat.ProviderConfig,k string,body []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:
   if actual.ID!=p.ID||k!="TEST-KEY"||string(body)!=string(payload){t.Fatal("original attempt not preserved")}
   return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"PROVIDER_HTTP_403",Stage:"provider_http",HTTPStatus:403}
  case 2:
   if actual.ID!=second.ID||k!="SECOND-KEY"||modelFromAgentPayload(body)!=second.Models[0].ID||agentRequestDiagnosticMetadata(body).Reasoning!="high"{t.Fatal("next retry ignored selection")}
   var a,b map[string]json.RawMessage
   if json.Unmarshal(payload,&a)!=nil||json.Unmarshal(body,&b)!=nil||string(a["input"])!=string(b["input"]){t.Fatal("exact input/receipt changed")}
   return agentchat.ResponsesResult{ResponseID:"new-ack",Text:"continued"},nil
  default:t.Fatal("unexpected extra request");return agentchat.ResponsesResult{},nil
  }
 }
 bound:=&agentBoundProviderRequest{session:&x,provider:&p,model:&m,key:&key,toolAvailable:&tools}
 result,e,_:=s.agentChatProviderWithRetryUsingWait(context.Background(),"local",id,p,key,payload,func(context.Context,time.Duration)error{
  waits++;selectHotProvider(t,s,id,second,"high");return nil
 },bound)
 if e!=nil||calls!=2||waits!=1||result.Text!="continued"||!bound.switched{t.Fatalf("retry: calls=%d waits=%d error=%v",calls,waits,e)}
 if x.ProviderRun.ID==oldRun||x.ProviderID!=second.ID||x.TurnBinding.ProviderID!=second.ID||x.TurnBinding.ReasoningEffort!="high"{t.Fatal("new attempt not independently bound")}
 after,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if after.ProviderRun.ID!=x.ProviderRun.ID||len(after.History)!=3||after.History[2].Content!=x.History[2].Content{t.Fatal("canonical history changed during switch")}
}
func TestAgentLiveProviderSelectionChangesNextCollectionRequest(t *testing.T){
 s,id,second:=agentHotSelectionFixture(t)
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 calls,reads:=0,0
 s.AgentCollectionCall=func(_ string,identity patchtool.ProjectIdentity,_ []byte)string{
  reads++
  raw,_:=json.Marshal(map[string]any{"source":"native_patch_tool_collect","project":identity,"native_session_id":"fixture","run_id":"selection-native","status":"PASS","native_status":"PASS","rc":0,"evidence_verified":true,"text_excerpt":"exact selection receipt"})
  return string(raw)
 }
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,key string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1{
   if p.ID!=agentProviderFixture().ID||key!="TEST-KEY"{t.Fatal("wrong first provider")}
   selectHotProvider(t,s,id,second,"low")
   return agentchat.ResponsesResult{ResponseID:"old-response",Calls:[]agentchat.FunctionCall{{CallID:"selection-read",Name:"taskdeck_collect_workspace",Arguments:`{"c":"file a"}`}}},nil
  }
  if calls!=2||p.ID!=second.ID||key!="SECOND-KEY"||agentRequestDiagnosticMetadata(payload).Reasoning!="low"||
     !strings.Contains(string(payload),"exact selection receipt")||!strings.Contains(string(payload),"selection-read"){
   t.Fatal("wrong next Collection feedback provider or receipt")
  }
  return agentchat.ResponsesResult{ResponseID:"new-response",Text:"Done"},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Inspect file a","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200||calls!=2||reads!=1{t.Fatalf("switch during collection: HTTP=%d calls=%d reads=%d %s",w.Code,calls,reads,w.Body)}
 after,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if after.ProviderID!=second.ID||after.Status!="completed"||after.NextSelection==nil||after.NextSelection.ProviderID!=second.ID{t.Fatal("selected provider not persisted")}
}


func TestAgentLiveSelectionKeepsTrustedSuffixThroughUCENormalization(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 s,id,p:=agentHotSelectionFixture(t)
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original goal"}}
 off:=false;x.AutoCollection=&off;x.AutoPatch=false
 old,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"old",Mode:agentchat.Stateless,Instructions:"legacy base",CurrentInstructions:"\nPreserve exact recovery objective XYZ.",TrustedCurrentSuffix:true,Next:x.History})
 if e!=nil{t.Fatal(e)}
 for _,api:=range []string{"responses","chat_completions"}{
  p.APIType=api
  got,e:=s.agentBuildSelectionPayload(x,p,p.Models[0],"key",old,true)
  if e!=nil{t.Fatal(api,e)}
  var req struct{Instructions string;Input []json.RawMessage}
  if json.Unmarshal(got,&req)!=nil||len(req.Input)!=1||!strings.Contains(string(req.Input[0]),"original goal")||
   !strings.Contains(req.Instructions,"Preserve exact recovery objective XYZ.")||
   !strings.Contains(req.Instructions,"Owner explicitly selected")||
   !strings.Contains(req.Instructions,"COLLECT is disabled for this conversation")||
   !strings.Contains(req.Instructions,"Auto apply Patch is OFF"){t.Fatal("lost trusted guidance or exact input",api)}
 }
}


func TestAgentProviderSelectionCacheConfigDriftBeforeNewMessage(t *testing.T){
 s,id,p:=agentHotSelectionFixture(t)
 selectHotProvider(t,s,id,p,"high")
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 // Reproduce a failed prior message with a durable saved selection.
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original goal"}}
 x.Status="requesting_ai"
 payload:=[]byte(`{"model":"fixture","input":"original goal"}`)
 now:=time.Now().UTC()
 x.ProviderRun=&agentchat.ProviderRun{ID:"previous-unknown",Kind:"message",Phase:"sending",PayloadSHA256:agentchat.ProviderPayloadDigest(payload),ProviderFingerprint:"fixture",CreatedAt:now,UpdatedAt:now}
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 x.Status="failed";x.ProviderRun.Phase="unknown"
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 registry,e:=s.agentChatProviders();if e!=nil{t.Fatal(e)}
 original:=p
 on:=true;p.CacheAffinity="headers";p.CacheConnectionReuse=&on
 if e=registry.Put("local",p);e!=nil{t.Fatal(e)}
 s.AgentChatCall=func(context.Context,agentchat.ProviderConfig,string,[]byte)(agentchat.ResponsesResult,error){
  t.Fatal("stale selection reached provider");return agentchat.ResponsesResult{},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"continue","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=409||!strings.Contains(w.Body.String(),"select provider/model again"){t.Fatalf("expected pre-admission selection conflict: %d %s",w.Code,w.Body)}
 after,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if after.Revision!=x.Revision||len(after.History)!=len(x.History)||after.ProviderRun.ID!=x.ProviderRun.ID||after.ProviderRun.Phase!="unknown"{t.Fatal("stale selection changed prior unknown journal")}
 // Restoring the exact config resolves the preference without changing
 // its authority. Explicit reselection also binds the new configuration.
 if e=registry.Put("local",original);e!=nil{t.Fatal(e)}
 if _,_,_,e=s.agentResolveSavedSelection(after);e!=nil{t.Fatal("restored configuration still stale",e)}
 if e=registry.Put("local",p);e!=nil{t.Fatal(e)}
 selectHotProvider(t,s,id,p,"high")
 after,e=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if _,_,_,e=s.agentResolveSavedSelection(after);e!=nil{t.Fatal("explicit reselection did not bind cache settings",e)}
 if after.ProviderRun.ID!=x.ProviderRun.ID||after.ProviderRun.Phase!="unknown"{t.Fatal("selection reconciled UNKNOWN without evidence")}
}

// The selected provider inherits trusted policy from the prior exact wire.
// Do not append a second identical automation policy on every switch.
func TestAgentProviderSelectionDoesNotRepeatAutomationPolicy(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","legacy")
 s,id,p:=agentHotSelectionFixture(t)
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"exact owner goal"}}
 old,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"old",Mode:agentchat.Stateless,Instructions:"trusted "+agentchat.AskUserInstructions+" "+agentchat.AutomationPermissionInstructions,EnableAskUserTool:true,Next:x.History})
 if e!=nil{t.Fatal(e)}
 for i:=0;i<2;i++{
  got,e:=s.agentBuildSelectionPayload(x,p,p.Models[0],"key",old,true);if e!=nil{t.Fatal(e)}
  var req struct{Instructions string;Input []json.RawMessage}
  if json.Unmarshal(got,&req)!=nil||strings.Count(req.Instructions,agentchat.AutomationPermissionInstructions)!=1||strings.Count(req.Instructions,agentchat.AskUserInstructions)!=1||!strings.Contains(req.Instructions,"CURRENT OWNER CONSENT")||len(req.Input)!=1||!strings.Contains(string(req.Input[0]),"exact owner goal"){t.Fatal("policy repeated or owner context changed")}
  old=got
 }
}
