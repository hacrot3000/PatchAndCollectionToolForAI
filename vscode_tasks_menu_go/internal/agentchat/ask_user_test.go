package agentchat
import (
 "strings"
 "testing"
)
const questionFixture=`{"questions":[{"id":"platform","prompt":"Which platform?","type":"single_choice","required":true,"options":[{"id":"ios","label":"iOS"},{"id":"android","label":"Android"}],"allow_comment":true},{"id":"notes","prompt":"Details?","type":"text","required":false,"options":[],"allow_comment":false}]}`
func TestAskUserValidation(t *testing.T){
 q,e:=ParseAskUser(questionFixture);if e!=nil{t.Fatal(e)}
 result,e:=EncodeAskUserResult(q,[]AskUserAnswer{{QuestionID:"platform",Selected:[]string{"ios"},Text:"Tiếng Việt"},{QuestionID:"notes",Text:"More details"}},false)
 if e!=nil||!strings.Contains(result,"Tiếng Việt"){t.Fatalf("answer lost: %s %v",result,e)}
 for _,answers:=range [][]AskUserAnswer{
 nil,{{QuestionID:"platform",Selected:[]string{"ios","android"}}},{{QuestionID:"platform",Selected:[]string{"unknown"}}},
 {{QuestionID:"platform",Selected:[]string{"ios"}},{QuestionID:"notes",Text:strings.Repeat("x",MaxAskUserAnswerBytes+1)}},
 }{if _,e:=EncodeAskUserResult(q,answers,false);e==nil{t.Fatal("invalid answer accepted")}}
 if _,e:=EncodeAskUserResult(q,nil,true);e!=nil{t.Fatal(e)}
 h:=[]HistoryItem{{Type:"function_call",CallID:"q",Name:AskUserToolName,Arguments:questionFixture}}
 c:=ToolCallRecord{CallID:"q",Name:AskUserToolName,ArgumentsSHA256:BodyDigest([]byte(questionFixture)),Status:"pending"}
 if !ValidAskUserRecord(c,h){t.Fatal("valid pending questionnaire rejected")}
 c.Status="done";c.Result=result
 if !ValidAskUserRecord(c,h){t.Fatal("valid answer rejected")}
 c.QueuePath="patchs/unsafe.zip";if ValidAskUserRecord(c,h){t.Fatal("native execution fields accepted")}
}
func TestAskUserAdvertisedOnlyWhenEnabled(t *testing.T){
 for _,enabled:=range []bool{false,true}{
  b,e:=BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:"test",Next:[]HistoryItem{{Type:"user",Content:"help"}},EnableAskUserTool:enabled})
  if e!=nil||strings.Contains(string(b),AskUserToolName)!=enabled{t.Fatalf("tool advertisement %s %v",b,e)}
 }
}

func TestAskUserLongUTF8AnswerBounds(t *testing.T){
 q,e:=ParseAskUser(questionFixture);if e!=nil{t.Fatal(e)}
 long:=strings.Repeat("Tiếng Việt — ",1500)
 answers:=[]AskUserAnswer{{QuestionID:"platform",Selected:[]string{"ios"}},{QuestionID:"notes",Text:long}}
 if len(long)<=4096||len(long)>MaxAskUserAnswerBytes{t.Fatal("bad long fixture")}
 out,e:=EncodeAskUserResult(q,answers,false);if e!=nil||!strings.Contains(out,long){t.Fatal("long answer lost",e)}
 h:=[]HistoryItem{{Type:"function_call",CallID:"q",Name:AskUserToolName,Arguments:questionFixture}}
 c:=ToolCallRecord{CallID:"q",Name:AskUserToolName,ArgumentsSHA256:BodyDigest([]byte(questionFixture)),Status:"done",Result:out}
 if !ValidAskUserRecord(c,h){t.Fatal("long answer cannot be recovered")}
 answers[1].Text=strings.Repeat("ế",MaxAskUserAnswerBytes/3+1)
 if _,e=EncodeAskUserResult(q,answers,false);e==nil{t.Fatal("UTF-8 overflow accepted")}
 answers[1].Text=strings.Repeat("<",MaxAskUserAnswerBytes)
 if _,e=EncodeAskUserResult(q,answers,false);e==nil{t.Fatal("escaped aggregate overflow accepted")}
 answers[1].Text=strings.Repeat("x",MaxAskUserAnswerBytes)
 if _,e=EncodeAskUserResult(q,answers,false);e!=nil{t.Fatal("exact boundary rejected",e)}
}

func TestCollectStandingCommandRules(t *testing.T){
 rule:=CollectCommandRule{Argv:[]string{"python3","docker/logic/test_logic_explicit_ini.py"},Cwd:"."}
 rules:=[]CollectCommandRule{rule}
 good:=`{"type":"command","execution":"run","argv":["python3","docker/logic/test_logic_explicit_ini.py"]}`
 for _,tc:=range []struct{name,action string;want bool}{
  {"exact",good,true},
  {"same script mode",strings.Replace(good,`"run"`,`"script"`,1),true},
  {"cwd change",strings.Replace(good,`"argv"`,`"cwd":"docker","argv"`,1),false},
  {"different arguments",strings.Replace(good,`"docker/logic/test_logic_explicit_ini.py"]`,`"docker/logic/test_logic_explicit_ini.py","--deploy"]`,1),false},
  {"different script",strings.Replace(good,"test_logic_explicit_ini.py","other.py",1),false},
  {"remote",strings.Replace(good,`"argv"`,`"transport":"ssh","profile_name":"prod","argv"`,1),false},
  {"mixed denied",good+`,{"type":"command","execution":"run","argv":["go","test"]}`,false},
  {"mixed read",good+`,{"type":"file","path":"README.md"}`,true},
 }{
  t.Run(tc.name,func(t *testing.T){
   raw:=[]byte(`{"actions":[`+tc.action+`]}`)
   if got:=CollectCommandRequestAllowed(raw,false,rules);got!=tc.want{t.Fatalf("scope matched=%t want=%t",got,tc.want)}
   if !CollectCommandRequestAllowed(raw,true,nil){t.Fatal("all-command mode must defer to native validation")}
  })
 }
 if ValidCollectCommandRules([]CollectCommandRule{rule,rule})||ValidCollectCommandRule(CollectCommandRule{Argv:rule.Argv,Cwd:"../other"}){t.Fatal("invalid rules admitted")}
 x:=Session{Owner:"local",CollectCommandApprovals:rules}
 raw:=[]byte(`{"actions":[`+good+`]}`)
 if !x.CollectCommandRequestAllowed(raw){t.Fatal("valid local scope refused")}
 y:=x;y.Owner="other"
 if y.CollectCommandRequestAllowed(raw){t.Fatal("foreign owner admitted")}
 y=x;off:=false;y.AutoCollection=&off
 if y.CollectCommandRequestAllowed(raw){t.Fatal("collection opt-out bypassed")}
 y=x;y.Archived=true
 if y.CollectCommandRequestAllowed(raw){t.Fatal("archived conversation admitted")}
 if (Session{Owner:"local"}).CollectCommandRequestAllowed(raw){t.Fatal("other conversation inherited rules")}
}

func TestAskUserCommandApprovalReceiptValidation(t *testing.T){
 raw:=`{"questions":[{"id":"test","prompt":"Run test?","type":"single_choice","required":true,"options":[{"id":"yes","label":"Allow once"},{"id":"no","label":"Deny"}],"allow_comment":false}]}`
 q,e:=ParseAskUser(raw);if e!=nil{t.Fatal(e)}
 answers:=[]AskUserAnswer{{QuestionID:"test",Selected:[]string{"yes"}}}
 for _,a:=range []CollectCommandApproval{{Mode:"all"},{Mode:"exact",Rule:&CollectCommandRule{Argv:[]string{"python3","tests/test.py"},Cwd:"."}}}{
  result,e:=EncodeAskUserResultWithCommandApproval(q,answers,false,&a);if e!=nil{t.Fatal(e)}
  c:=ToolCallRecord{CallID:"q",Name:AskUserToolName,ArgumentsSHA256:BodyDigest([]byte(raw)),Status:"done",Result:result}
  if !ValidAskUserRecord(c,[]HistoryItem{{Type:"function_call",CallID:"q",Name:AskUserToolName,Arguments:raw}}){t.Fatal("canonical approval result not recoverable")}
  if _,e=EncodeAskUserResultWithCommandApproval(q,nil,true,&a);e==nil{t.Fatal("skip granted authority")}
 }
 ordinary,e:=EncodeAskUserResult(q,answers,false)
 if e!=nil||strings.Contains(ordinary,"command_approval"){t.Fatal("ordinary answer became an approval")}
}
