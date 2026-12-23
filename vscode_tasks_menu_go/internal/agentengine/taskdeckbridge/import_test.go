package taskdeckbridge

import(
 "context"
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

type importFixture struct{fixtureRunDispatch;history agentengine.SettledText;target agentengine.SessionRef;reads,stages int}
func(f *importFixture)ReadSettledHistory(context.Context,agentengine.Engine,agentengine.SessionRef)(agentengine.SettledText,error){f.reads++;return f.history,nil}
func(f *importFixture)StageAttachment(context.Context,agentengine.SessionRef,string)(agentengine.AttachmentRef,error){return agentengine.AttachmentRef{},agentengine.ErrUnsupported}
func(f *importFixture)CanStageImportedText(context.Context,agentengine.Scope,agentengine.EngineID,agentengine.SettledText)error{return nil}
func(f *importFixture)StageImportedText(_ context.Context,ref agentengine.SessionRef,h agentengine.SettledText)(agentengine.AttachmentRef,error){if h.Fingerprint!=f.history.Fingerprint{return agentengine.AttachmentRef{},agentengine.ErrConflict};f.target=ref;f.stages++;return agentengine.AttachmentRef{ID:"att_"+strings.Repeat("a",64),MediaType:"application/json"},nil}
func TestSettledContinuationIndependentAndNoSubmit(t *testing.T){
 a,engine:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456"
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 rows:=[]agentengine.SettledTextRow{{Role:"user",Text:"old prompt"},{Role:"assistant",Text:"old answer"}}
 digest,e:=operation.Digest(rows);if e!=nil{t.Fatal(e)}
 f:=&importFixture{history:agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}};a.Runs=f;a.Attachments=f
 if w:=request(a,"POST",p+"/continue",`{"engine":"third","fingerprint":"`+digest+`"}`,"owner");w.Code!=400||f.reads!=0{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",p+"/continue",`{"engine":"third","confirm_import":true,"fingerprint":"`+strings.Repeat("b",64)+`"}`,"owner");w.Code!=409||f.stages!=0{t.Fatal(w.Code,w.Body)}
 body:=`{"engine":"third","confirm_import":true,"fingerprint":"`+digest+`"}`
 var first ImportedConversation
 for i:=0;i<2;i++{
  w:=request(a,"POST",p+"/continue",body,"owner");var got ImportedConversation
  if w.Code!=201||json.Unmarshal(w.Body.Bytes(),&got)!=nil||got.ExecutionEnabled||!strings.HasPrefix(got.ID,importConversationPrefix)||got.Fingerprint!=digest||f.target.ConversationID!=got.ID||f.target.Scope.OwnerID!="o"||engine.submits!=0||strings.Contains(w.Body.String(),"old prompt"){t.Fatal(w.Code,w.Body)}
  if i==0{first=got}else if first!=got{t.Fatal(first,got)}
 }
 if w:=request(a,"POST",ExternalPrefix+first.ID,`{"engine":"third"}`,"owner");w.Code!=400{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",p+"/continue",body,"other");w.Code!=404||f.stages!=2{t.Fatal(w.Code,w.Body)}
}
