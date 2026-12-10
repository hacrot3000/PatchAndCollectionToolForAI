package server

import (
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentToolReliabilityCountsOnlyExactVisiblePairs(t *testing.T){
 var h []agentchat.HistoryItem
 add:=func(id,name,args,result string){h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:name,Arguments:args},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result})}
 add("a","taskdeck_edit","private_source",`{"status":"REJECTED","message":"private_source"}`)
 add("b","taskdeck_edit","private_source",`{"s":"PASS"}`)
 add("c","taskdeck_collect_workspace",`{"c":"recall F1 1:2"}`,`{"status":"PASS","text":"private_source"}`)
 add("d","taskdeck_collect_workspace",`{"c":"cmd execution=run echo x"}`,`{"status":"UNKNOWN"}`)
 add("e","taskdeck_collect_workspace",`{"c":"read a.go"}`,`{"error":{"code":"NATIVE_COLLECTION_FAILED"}}`)
 add("f","taskdeck_ai_manifest",`{"name":"UCE"}`,`{"status":"help"}`)
 h=append(h,agentchat.HistoryItem{Type:"function_call_output",CallID:"orphan",Content:`{"status":"PASS"}`})
 h=append(h,agentchat.HistoryItem{Type:"function_call_output",CallID:"f",Content:`{"status":"PASS"}`})
 report:=agentToolReliability(h)
 tools:=report["tools"].(map[string]*agentToolReliabilityCount)
 if tools["uce"].Observed!=2||tools["uce"].Rejected!=1||tools["uce"].Pass!=1||tools["recall"].Pass!=1||tools["command"].Unknown!=1||tools["collect"].Unclassified!=1||tools["manifest"]!=nil||report["unmatched_or_ambiguous"]!=2{t.Fatalf("wrong counts: %+v",report)}
 raw,_:=json.Marshal(report);if strings.Contains(string(raw),"private_source"){t.Fatal("raw content leaked")}
}

func TestAgentToolReliabilityReasonsAndPartial(t *testing.T){
 for _,tc:=range []struct{raw,outcome,reason string}{
  {`{"status":"PASS","partial":true}`,"INCOMPLETE",""},
  {`{"s":"PASS","p":true}`,"INCOMPLETE",""},
  {`{"status":"REJECTED","reason_code":"UCE_INVALID","message":"code=UCE_UNSEEN ref=private why=private"}`,"REJECTED","UCE_UNSEEN"},
  {`{"status":"REJECTED","code":"private_secret"}`,"REJECTED",""},
  {`{"status":"UNKNOWN","code":"AGENT_DATABASE_COMMIT_UNKNOWN"}`,"UNKNOWN","AGENT_DATABASE_COMMIT_UNKNOWN"},
 }{
  if got:=agentReliabilityOutcome(tc.raw);got!=tc.outcome{t.Fatal(tc.raw,got)}
  if got:=agentReliabilityReason(tc.raw);got!=tc.reason{t.Fatal(tc.raw,got)}
 }
}

func TestAgentToolReliabilityObservedRepairWindows(t *testing.T){
 var h []agentchat.HistoryItem
 add:=func(id,name,args,result string){h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:name,Arguments:args,OriginRunID:"r",ParentTurnID:"p"},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result,OriginRunID:"r",ParentTurnID:"p"})}
 bad:=`{"status":"REJECTED","reason_code":"UCE_INVALID","message":"code=UCE_SYNTAX private","retryable_by_ai":true,"patch_queued":false,"patch_executed":false}`
 pass:=`{"status":"PASS"}`
 add("before","taskdeck_edit","old",pass)
 h=append(h,agentchat.HistoryItem{Type:"user",Content:"owner goal",ParentTurnID:"p"})
 add("1","taskdeck_edit","same",bad)
 add("2","taskdeck_edit","same",bad)
 add("3","taskdeck_edit","different",pass)
 add("4","taskdeck_edit","different",pass)
 add("5","taskdeck_collect_workspace",`{"c":"read a.go"}`,pass)
 add("6","taskdeck_edit","bad",bad)
 add("7","taskdeck_collect_workspace",`{"c":"read b.go"}`,pass)
 add("8","taskdeck_edit","changed",pass)
 report:=agentToolReliabilityScoped(h,"r","p")
 c:=report["tools"].(map[string]*agentToolReliabilityCount)["uce"]
 if c.FirstObserved!=1||c.FirstPass!=0||c.RepairFollowups!=2||c.RepairPass!=1||c.RepeatedDenials!=1{t.Fatalf("unexpected repair stats: %+v",c)}
 if c:=report["tools"].(map[string]*agentToolReliabilityCount)["collect"];c.FirstObserved!=1||c.FirstPass!=1{t.Fatal(c)}
 if len(agentToolReliabilityScoped(h,"other","p")["tools"].(map[string]*agentToolReliabilityCount))!=0{t.Fatal("inherited run counted")}
 if got:=agentReliabilityOutcome(`{"s":"delivered_part","p":2,"t":"document"}`);got!="PASS"{t.Fatal("manifest part confused with partial",got)}
}

func TestAgentReliabilityDistinguishesClippedAndManifestReceipts(t *testing.T){
 for _,tc:=range []struct{raw,want string}{
  {`{"status":"PASS","source":"native_patch_tool_collect","text_excerpt_truncated":true,"error":"fixture"}`,"INCOMPLETE"},
  {`{"s":"PASS","x":true,"t":"source excerpt"}`,"INCOMPLETE"},
  {`{"s":"PASS","x":true,"m":"CHANGED"}`,"PASS"},
  {`{"status":"help","content":"grammar"}`,"PASS"},
  {`{"status":"help"}`,""},
  {`{"status":"catalog","catalog":[]}`,""},
  {`{"status":"catalog","catalog":[{"name":"UCC"}]}`,"PASS"},
  {`{"s":"catalog","c":[{"n":"UCC","p":1}]}`,"PASS"},
  {`{"status":"PASS","error":"diagnostic metadata"}`,"PASS"},
 }{if got:=agentReliabilityOutcome(tc.raw);got!=tc.want{t.Fatal(tc.raw,got,tc.want)}}
 if got:=agentReliabilityReason(`{"reason_code":"UCE_INVALID","message":"generic safe diagnosis"}`);got!="UCE_INVALID"{t.Fatal("generic UCE reason lost",got)}
}

func TestAgentReliabilityParserReasonsAndEquivalentDenials(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 var h []agentchat.HistoryItem
 add:=func(id,args,model,receipt string){
  h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:args,ProviderID:"p",ModelID:model},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:receipt})
 }
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX line=1 private_path",1)
 add("a",`{"c":"read"}`,"composer",raw)
 add("b",`{ "c" : "read" }`,"composer",raw)
 add("c",`{"c":"read"}`,"other",raw)
 add("d",`{"c":"read a.go"}`,"other",`{"status":"PASS"}`)
 report:=agentToolReliability(h)
 c:=report["tools"].(map[string]*agentToolReliabilityCount)["collect"]
 if c.ParserReasons["UCC_SYNTAX"]!=3||c.EquivalentDenials!=1||c.RepeatedDenials!=0||c.RepairFollowups!=2||c.RepairPass!=1{t.Fatalf("wrong diagnostic stats: %+v",c)}
 encoded,_:=json.Marshal(report);if strings.Contains(string(encoded),"private_path"){t.Fatal("raw diagnostic leaked")}
 for _,program:=range []string{`ext {"type":"database_select","profile":"p"}`,`EXT {"type":"command","argv":["pwd"]}`}{
  args,_:=json.Marshal(map[string]string{"c":program})
  got:=agentReliabilityTool(agentchat.HistoryItem{Name:"taskdeck_collect_workspace",Arguments:string(args)})
  if got!="database_read"&&got!="command"{t.Fatal(got)}
 }
 if agentReliabilityParserReason(`{"error":{"code":"INVALID_COLLECTION_REQUEST","message":"ucc: SECRET"}}`)!=""{t.Fatal("unknown parser reason exported")}
}
