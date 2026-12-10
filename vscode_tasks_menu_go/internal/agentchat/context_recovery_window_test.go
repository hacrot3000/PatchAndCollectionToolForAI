package agentchat

import (
 "encoding/json"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestContextRecoveryWindowRequiresConfirmedLengthAndExactPrefix(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 s,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/workspace","project-id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 x.RetryMode=RetryUnlimited
 x,e=s.Save(x,0);if e!=nil{t.Fatal(e)}
 p:=ProviderConfig{ID:"p",APIType:"responses",Models:[]ModelConfig{{ID:"m"}}}
 goal:=HistoryItem{Type:"user",Content:"original task"}
 restriction:=HistoryItem{Type:"user",Content:"Never change other files"}
 source:=HistoryItem{Type:"assistant",Content:strings.Repeat("historical source ",10000)}
 call:=HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"current",Arguments:"{}"}
 receipt:=HistoryItem{Type:"function_call_output",CallID:"current",Content:"exact receipt"}
 c:=RequestConfig{Model:"m",Mode:Stateless,Instructions:"policy",History:[]HistoryItem{goal,restriction,source,call},Next:[]HistoryItem{receipt},MaxOutputTokens:8192}
 original,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 c.History=[]HistoryItem{goal,restriction,call}
 accepted,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 x.Status="requesting_ai"
 now:=time.Now().UTC()
 x.ProviderRun=&ProviderRun{ID:"run-context",Kind:"message",Phase:"sending",PayloadSHA256:ProviderPayloadDigest(original),ProviderFingerprint:"provider-fingerprint",CreatedAt:now,UpdatedAt:now}
 x,e=s.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,original,false,ProviderAttemptPolicy{Mode:RetryUnlimited});e!=nil{t.Fatal(e)}
 if e=s.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,x.ProviderRun.ID,1,ProviderPayloadDigest(original),AttemptContextRejected,400,true);e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,2,accepted,false,ProviderAttemptPolicy{Mode:RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
 if e=s.RememberContextRecoveryWindow(x.ID,x.Owner,x.ProviderRun.ID,2,p,"key",original,original,accepted);e==nil{t.Fatal("unobserved success persisted")}
 if e=s.RecordProviderAttemptOutcome(x.ID,x.Owner,x.ProviderRun.ID,2,ProviderPayloadDigest(accepted),AttemptResponse);e!=nil{t.Fatal(e)}
 if e=s.RememberContextRecoveryWindow(x.ID,x.Owner,x.ProviderRun.ID,2,p,"key",original,original,accepted);e!=nil{t.Fatal(e)}
 s,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 c.History=[]HistoryItem{goal,restriction,source,call,receipt, {Type:"assistant",Content:"new verified finding"}}
 c.Next=[]HistoryItem{{Type:"user",Content:"next user goal"}}
 full,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 got,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",full)
 if !ok||strings.Contains(string(got),"historical source")||!strings.Contains(string(got),"Never change other files")||!strings.Contains(string(got),"new verified finding")||!strings.Contains(string(got),"next user goal")||strings.Count(string(got),"exact receipt")!=1{t.Fatal("accepted projection or appended evidence not preserved")}
 var a,b struct{Input []json.RawMessage}
 if json.Unmarshal(accepted,&a)!=nil||json.Unmarshal(got,&b)!=nil||len(b.Input)!=len(a.Input)+2{t.Fatal("wrong retained input")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("accepted wire prefix changed",i)}}
 for _,tc:=range []struct{owner,key string;rev uint64;body []byte}{{"other","key",x.Revision,full},{x.Owner,"other-key",x.Revision,full},{x.Owner,"key",x.Revision+1,full}}{
  if body,ok:=s.ApplyContextRecoveryWindow(x.ID,tc.owner,tc.rev,p,tc.key,tc.body);ok||string(body)!=string(tc.body){t.Fatal("scope fence failed")}
 }
 c.Instructions="revoked policy"
 changed,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 if body,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",changed);ok||string(body)!=string(changed){t.Fatal("stale policy used")}
 c.Instructions="policy";c.History[1].Content="new restriction"
 changed,e=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 if _,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",changed);ok{t.Fatal("edited prefix reused")}
 // Exact source/receipt validation prevents a recipe losing owner constraints.
 _,src,scope,_:=recoveryWindowInput(p,"key",original)
 _,vis,_,_:=recoveryWindowInput(p,"key",accepted)
 if _,ok:=makeRecoveryWindow(src,append(append([]json.RawMessage(nil),vis[:1]...),vis[2:]...),scope,cacheEpochBinding(x));ok{t.Fatal("removed human constraint accepted")}
}

func TestContextRecoveryWindowComposesTwoConfirmedGenerations(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 s,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/workspace","project-id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 x.RetryMode=RetryUnlimited
 x,e=s.Save(x,0);if e!=nil{t.Fatal(e)}
 p:=ProviderConfig{ID:"p",APIType:"responses",Models:[]ModelConfig{{ID:"m"}}}
 goal:=HistoryItem{Type:"user",Content:"original goal"}
 old:=HistoryItem{Type:"assistant",Content:strings.Repeat("old source ",5000)}
 instruction:=HistoryItem{Type:"user",Content:"keep scope unchanged"}
 finding:=HistoryItem{Type:"assistant",Content:strings.Repeat("new source ",5000)}
 next:=HistoryItem{Type:"user",Content:"continue exact scope"}
 newest:=HistoryItem{Type:"assistant",Content:"new verified conclusion"}
 finish:=HistoryItem{Type:"user",Content:"final verification"}
 build:=func(items ...HistoryItem)[]byte{
  b,e:=BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:"policy",History:items[:len(items)-1],Next:items[len(items)-1:],MaxOutputTokens:8192})
  if e!=nil{t.Fatal(e)};return b
 }
 recover:=func(run string,original,accepted []byte){
  now:=time.Now().UTC()
  x.Status="requesting_ai"
  x.ProviderRun=&ProviderRun{ID:run,Kind:"message",Phase:"sending",PayloadSHA256:ProviderPayloadDigest(original),ProviderFingerprint:"provider-fingerprint",CreatedAt:now,UpdatedAt:now}
  var e error
  x,e=s.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
  if _,e=s.RecordProviderAttempt(x.ID,x.Owner,run,1,original,false,ProviderAttemptPolicy{Mode:RetryUnlimited});e!=nil{t.Fatal(e)}
  if e=s.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,run,1,ProviderPayloadDigest(original),AttemptContextRejected,400,true);e!=nil{t.Fatal(e)}
  if _,e=s.RecordProviderAttempt(x.ID,x.Owner,run,2,accepted,false,ProviderAttemptPolicy{Mode:RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
  if e=s.RecordProviderAttemptOutcome(x.ID,x.Owner,run,2,ProviderPayloadDigest(accepted),AttemptResponse);e!=nil{t.Fatal(e)}
  if e=s.RememberContextRecoveryWindow(x.ID,x.Owner,run,2,p,"key",original,original,accepted);e!=nil{t.Fatal(e)}
 }
 first:=build(goal,old,instruction)
 accepted:=build(goal,instruction)
 recover("generation-1",first,accepted)
 full:=build(goal,old,instruction,finding,next)
 staged,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",full)
 var stagedWire,wantWire struct{Input json.RawMessage}
 if !ok||json.Unmarshal(staged,&stagedWire)!=nil||json.Unmarshal(build(goal,instruction,finding,next),&wantWire)!=nil||string(stagedWire.Input)!=string(wantWire.Input){t.Fatal("first applied window incorrect")}
 // Reopen between construction and audited egress to prove durable mapping.
 s,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 second:=build(goal,instruction,next)
 recover("generation-2",staged,second)
 full=build(goal,old,instruction,finding,next,newest,finish)
 got,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",full)
 if !ok||strings.Contains(string(got),"old source")||strings.Contains(string(got),"new source")||!strings.Contains(string(got),"new verified conclusion"){t.Fatal("second-generation source coordinates lost")}
 var a,b struct{Input []json.RawMessage}
 if json.Unmarshal(second,&a)!=nil||json.Unmarshal(got,&b)!=nil||len(b.Input)!=len(a.Input)+2{t.Fatal("wrong composed window")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("second accepted prefix changed")}}
 // No new context rejection: the applied but unaccepted extension must
 // not replace the accepted recipe. It remains reusable for exact prefix.
 edited:=build(goal,old,instruction,HistoryItem{Type:"assistant",Content:"changed source"},next,newest,finish)
 if body,ok:=s.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",edited);ok||string(body)!=string(edited){t.Fatal("changed full source admitted")}
}


func TestContextRecoveryWindowReusedNativeWireProof(t *testing.T){
 store,e:=NewStore(filepath.Join(t.TempDir(),"private"));if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/workspace","project-id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 x.RetryMode=RetryUnlimited
 x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}
 p:=ProviderConfig{ID:"p",APIType:"responses",Models:[]ModelConfig{{ID:"m"}}}
 goal:=HistoryItem{Type:"user",Content:"Original task"}
 pair:=func(id,ref string)[]HistoryItem{
  raw,_:=json.Marshal(map[string]any{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,
   "text_excerpt_truncated":false,"text_excerpt":"actual source "+id,"result_zip":"native.zip",
   "uce_catalog":"UCE refs (immutable; delivered coverage only):\n"+ref+" a.go seen=1:2","project":map[string]string{"id":"project-id"}})
  return []HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},
   {Type:"function_call_output",CallID:id,Content:string(raw)}}
 }
 old,keep,newest:=pair("old","Fn1"),pair("keep","Fn2"),pair("new","Fn3")
 originalHistory:=append([]HistoryItem{goal},old...)
 originalHistory=append(originalHistory,HistoryItem{Type:"assistant",Content:strings.Repeat("old source ",5000)})
 originalHistory=append(originalHistory,keep...)
 acceptedHistory:=append([]HistoryItem{goal},keep...)
 build:=func(h []HistoryItem)[]byte{
  b,e:=BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:"policy",History:h[:len(h)-1],Next:h[len(h)-1:],MaxOutputTokens:8192})
  if e!=nil{t.Fatal(e)};return b
 }
 stage:=func(id string,h []HistoryItem,wire []byte){
  now:=time.Now().UTC()
  x.History=h;x.Status="requesting_ai"
  x.ProviderRun=&ProviderRun{ID:id,Kind:"message",Phase:"sending",PayloadSHA256:ProviderPayloadDigest(wire),ProviderFingerprint:"provider-fingerprint",CreatedAt:now,UpdatedAt:now}
  x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 }
 original,accepted:=build(originalHistory),build(acceptedHistory)
 stage("run-first",originalHistory,original)
 if _,e=store.RecordProviderAttempt(x.ID,x.Owner,"run-first",1,original,false,ProviderAttemptPolicy{Mode:RetryUnlimited});e!=nil{t.Fatal(e)}
 if e=store.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,"run-first",1,ProviderPayloadDigest(original),AttemptContextRejected,400,true);e!=nil{t.Fatal(e)}
 if _,e=store.RecordProviderAttempt(x.ID,x.Owner,"run-first",2,accepted,false,ProviderAttemptPolicy{Mode:RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
 if e=store.RecordProviderAttemptOutcome(x.ID,x.Owner,"run-first",2,ProviderPayloadDigest(accepted),AttemptResponse);e!=nil{t.Fatal(e)}
 if e=store.RememberContextRecoveryWindow(x.ID,x.Owner,"run-first",2,p,"key",original,original,accepted);e!=nil{t.Fatal(e)}
 appended:=append(append([]HistoryItem(nil),originalHistory...),newest...)
 full:=build(appended)
 wire,ok:=store.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,"key",full)
 if !ok{t.Fatal("accepted window not applied")}
 stage("run-next",appended,wire)
 if _,e=store.RecordProviderAttempt(x.ID,x.Owner,"run-next",1,wire,false);e!=nil{t.Fatal(e)}
 if e=store.RecordProviderAttemptOutcome(x.ID,x.Owner,"run-next",1,ProviderPayloadDigest(wire),AttemptResponse);e!=nil{t.Fatal(e)}
 proof,e:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,"run-next",1,ProviderPayloadDigest(wire))
 if e!=nil||proof==nil||len(proof.Receipts)!=2||proof.Receipts[0].CallID!="keep"||proof.Receipts[1].CallID!="new"{t.Fatalf("omitted or new receipt incorrectly projected: %+v %v",proof,e)}
}
