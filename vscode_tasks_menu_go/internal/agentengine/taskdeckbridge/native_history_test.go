package taskdeckbridge

import(
 "context"
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
type nativeHistoryFixture struct{history agentengine.SettledText;reads int;denyAt int}
func(f *nativeHistoryFixture)ReadNativeSettledHistory(_ context.Context,s agentengine.Scope,id string)(agentengine.SettledText,error){
 f.reads++;if s.OwnerID!="o"||id!=strings.Repeat("a",32)||f.denyAt!=0&&f.reads>=f.denyAt{return agentengine.SettledText{},agentengine.ErrScope};return f.history,nil
}
func TestNativeHistoryImportScopedAndIndependentNoSubmit(t *testing.T){
 a,engine:=fixture(t);source:=strings.Repeat("a",32);p:=ExternalPrefix+"native-history/"+source
 rows:=[]agentengine.SettledTextRow{{Role:"user",Text:"old request"},{Role:"assistant",Text:"old result"}};digest,e:=operation.Digest(rows);if e!=nil{t.Fatal(e)}
 history:=agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}
 f:=&nativeHistoryFixture{history:history};stage:=&importFixture{history:history};a.Attachments=stage;a.NativeHistory=f
 if w:=request(a,"GET",p,"","other");w.Code!=404||f.reads!=0{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p,"","owner");w.Code!=200||!strings.Contains(w.Body.String(),"old request"){t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",p+"/import",`{"engine":"taskdeck-native","fingerprint":"`+digest+`","confirm_import":true}`,"owner");w.Code!=400||stage.stages!=0{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",p+"/import",`{"engine":"third","fingerprint":"`+strings.Repeat("b",64)+`","confirm_import":true}`,"owner");w.Code!=409||stage.stages!=0{t.Fatal(w.Code,w.Body)}
 body:=`{"engine":"third","fingerprint":"`+digest+`","confirm_import":true}`
 f.denyAt=f.reads+2
 if w:=request(a,"POST",p+"/import",body,"owner");w.Code!=404||engine.creates!=0||stage.stages!=0{t.Fatal(w.Code,w.Body)}
 f.denyAt=0
 var first ImportedConversation
 for i:=0;i<2;i++{
  w:=request(a,"POST",p+"/import",body,"owner");var got ImportedConversation
  if w.Code!=201||json.Unmarshal(w.Body.Bytes(),&got)!=nil||got.ExecutionEnabled||got.Fingerprint!=digest||!strings.HasPrefix(got.ID,importConversationPrefix)||stage.target.ConversationID!=got.ID||stage.target.Scope.OwnerID!="o"||engine.submits!=0||strings.Contains(w.Body.String(),"old request"){t.Fatal(w.Code,w.Body)}
  if i==0{first=got}else if first!=got{t.Fatal(first,got)}
 }
 if w:=request(a,"POST",p+"/import",body,"other");w.Code!=404||stage.stages!=2{t.Fatal(w.Code,w.Body)}
}
