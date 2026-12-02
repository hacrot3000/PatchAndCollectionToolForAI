package agentchat

import ("encoding/json";"strings";"testing";"bletonfc/vscode_tasks_menu/internal/agentdb")

func TestDatabasePermissionRecordAndAdvertisement(t *testing.T){
 raw:=`{"profile_id":"db","database":"main","reason":"test","tables":[{"table":"items","operations":["insert","delete"]}]}`
 r,err:=agentdb.ParsePermission(raw);if err!=nil{t.Fatal(err)}
 hist:=[]HistoryItem{{Type:"function_call",CallID:"call",Name:agentdb.PermissionTool,Arguments:raw}}
 c:=ToolCallRecord{Name:agentdb.PermissionTool,CallID:"call",ArgumentsSHA256:BodyDigest([]byte(raw)),Status:"pending"}
 if !ValidDatabasePermissionRecord(c,hist){t.Fatal("pending record invalid")}
 c.Status="done";c.Result,err=EncodeDatabasePermissionResult(r,[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}})
 if err!=nil||!ValidUserDecisionRecord(c,hist){t.Fatal("partial decision invalid",err)}
 c.Result=strings.Replace(c.Result,"insert","update",1)
 if ValidUserDecisionRecord(c,hist){t.Fatal("unrequested operation accepted")}
 config:=RequestConfig{Model:"m",Instructions:"policy",Mode:Stateless,Next:[]HistoryItem{{Type:"user",Content:"hello"}}}
 for _,enabled:=range []bool{false,true}{
  config.EnableDatabaseTools=enabled
  b,err:=BuildResponsesRequest(config);if err!=nil{t.Fatal(err)}
  var p map[string]interface{};if json.Unmarshal(b,&p)!=nil{t.Fatal("invalid JSON")}
  tools,_:=p["tools"].([]interface{});found:=map[string]bool{}
  for _,tool:=range tools{if obj,ok:=tool.(map[string]interface{});ok{if name,ok:=obj["name"].(string);ok{found[name]=true}}}
  if found[agentdb.PermissionTool]!=enabled||found[agentdb.ExecuteTool]!=enabled{t.Fatal("database tools leaked or missing")}
 }
}

func TestDatabasePermissionIndirectAdvertisement(t *testing.T){
 for _,enabled:=range []bool{false,true}{
  config:=RequestConfig{Model:"m",Instructions:"policy",Mode:Stateless,Next:[]HistoryItem{{Type:"user",Content:"hello"}},EnableDatabaseTools:enabled}
  raw,err:=BuildResponsesRequest(config);if err!=nil{t.Fatal(err)}
  for _,field:=range []string{"review_delete_effects","use_reviewed_delete_effects"}{
   if strings.Contains(string(raw),field)!=enabled{t.Fatalf("unexpected field %s enabled=%v",field,enabled)}
  }
  if strings.Contains(string(raw),"agent_mutate_delete_effects")||strings.Contains(string(raw),"agent_discover_delete_effects"){t.Fatal("private adapter operation leaked")}
 }
}
