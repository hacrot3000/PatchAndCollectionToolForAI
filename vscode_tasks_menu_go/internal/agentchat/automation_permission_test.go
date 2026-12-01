package agentchat

import (
 "strings"
 "testing"
)

func TestAutomationPermissionContract(t *testing.T){
 raw:=`{"permissions":["collection","collect_execute","patch"],"reason":"Need local inspection and edits"}`
 req,err:=ParseAutomationPermission(raw);if err!=nil{t.Fatal(err)}
 for _,invalid:=range []string{`{"permissions":["feedback"],"reason":"x"}`,`{"permissions":["patch","patch"],"reason":"x"}`,`{"permissions":["patch"],"reason":"x","auto_patch":true}`,`{"permissions":[],"reason":"x"}`}{if _,err=ParseAutomationPermission(invalid);err==nil{t.Fatalf("invalid request accepted: %s",invalid)}}
 h:=[]HistoryItem{{Type:"function_call",Name:AutomationPermissionToolName,CallID:"a",Arguments:raw}}
 c:=ToolCallRecord{Name:AutomationPermissionToolName,CallID:"a",ArgumentsSHA256:BodyDigest([]byte(raw)),Status:"pending"}
 if !ValidAutomationPermissionRecord(c,h){t.Fatal("pending record invalid")}
 c.Status="done";c.Result,err=EncodeAutomationPermissionResult(req,[]string{"collect_execute"},"Owner reason")
 if err!=nil||!ValidUserDecisionRecord(c,h){t.Fatal("valid decision rejected",err)}
 c.Result=strings.Replace(c.Result,"conversation_until_revoked","global",1)
 if ValidUserDecisionRecord(c,h){t.Fatal("forged scope accepted")}
 if _,err=EncodeAutomationPermissionResult(req,[]string{"feedback"},"");err==nil{t.Fatal("unknown grant accepted")}
 for _,on:=range []bool{true,false}{
  b,err:=BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:"policy",Next:[]HistoryItem{{Type:"user",Content:"test"}},EnableAskUserTool:on})
  if err!=nil||strings.Contains(string(b),AutomationPermissionToolName)!=on{t.Fatalf("advertisement mismatch: %v",err)}
 }
}
