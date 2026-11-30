package server

import (
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPUCEReceiptProjection(t *testing.T){
 sha:=strings.Repeat("a",64)
 p:=&uce.StoredProposal{InvocationID:"c",PackageDigest:sha,NormalizedArgumentsSHA:sha,NativeRunID:"n"}
 call:=agentchat.ToolCallRecord{CallID:"c",Name:"taskdeck_submit_patch",Status:"done",RunID:"n",PackageSize:1,QueuePath:"patchs/x.zip",PackageSHA256:sha,ArgumentsSHA256:sha}
 if !agentUCEReceiptCallMatches(call,p){t.Fatal("exact call rejected")}
 call.RunID="other"
 if agentUCEReceiptCallMatches(call,p){t.Fatal("foreign run accepted")}
 proof:=&ucePostState{Scope:"declared_uce_targets",Files:[]ucePostFile{{Path:"a.go"},{Path:"b.go"}}}
 raw:=`{"status":"PASS","test_verification":"not verified","uce_post_state":{"large":true}}`
 view,ok:=agentUCEReceiptView(raw,proof,"b.go");if !ok||view["post_state"]!=nil{t.Fatal(view)}
 data,e:=json.Marshal(view);if e!=nil||!strings.Contains(string(data),"not verified")||strings.Contains(string(data),"a.go")||strings.Contains(string(data),"large"){t.Fatal(string(data))}
 if _,ok=agentUCEReceiptView(raw,proof,"foreign.go");ok{t.Fatal("unbound target accepted")}
 if v,ok:=agentUCEReceiptView(raw,proof,"");!ok||v["post_state"]!=proof{t.Fatal("full proof unavailable")}
}
