//go:build linux

package taskdeckbridge

import(
 "context"
 "encoding/json"
 "net/http"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
)
type shareAPIFixture struct{fixtureRunDispatch;history agentengine.SettledText;reads int}
func(f *shareAPIFixture)ReadSettledHistory(context.Context,agentengine.Engine,agentengine.SessionRef)(agentengine.SettledText,error){f.reads++;return f.history,nil}
func(f *shareAPIFixture)Principal(r *http.Request)(sharing.Principal,error){
 owner:=r.Header.Get("X-Fixture-Auth");if owner!="owner"&&owner!="recipient"&&owner!="other"{return sharing.Principal{},agentengine.ErrScope}
 return sharing.Principal{ProjectID:"p",NativeUUID:"n",OwnerID:"user:"+owner},nil
}
func(f *shareAPIFixture)ResolveRecipient(_ *http.Request,name string)(string,error){if name!="recipient"{return "",agentengine.ErrScope};return "user:recipient",nil}
func(f *shareAPIFixture)Authorize(context.Context,sharing.Principal,bool)error{return nil}
func(f *shareAPIFixture)Member(context.Context,sharing.Principal)error{return nil}
func TestShareAPIExplicitReviewedSnapshotAndNoRuntimeAccess(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456"
 original:=a.Scope;a.Scope=func(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){scope,e:=original(r,id,action);scope.OwnerID="user:owner";return scope,e}
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/share","","owner");w.Code!=422{t.Fatal(w.Code,w.Body)}
 rows:=[]agentengine.SettledTextRow{{Role:"user",Text:"reviewed text"}}
 digest,e:=operation.Digest(rows);if e!=nil{t.Fatal(e)}
 access:=&shareAPIFixture{history:agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}};a.Runs=access;a.ShareAccess=access
 root:=t.TempDir();if e=os.Chmod(root,0700);e!=nil{t.Fatal(e)};a.Shares,e=sharing.Open(root,access);if e!=nil{t.Fatal(e)}
 if w:=request(a,"POST",p+"/share",`{"action":"publish","public":true}`,"owner");w.Code!=400||access.reads!=0{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",p+"/share",`{"action":"publish","public":true,"confirm_share":true,"fingerprint":"`+strings.Repeat("a",64)+`"}`,"owner");w.Code!=409{t.Fatal(w.Code,w.Body)}
 w:=request(a,"POST",p+"/share",`{"action":"publish","usernames":["recipient"],"confirm_share":true,"fingerprint":"`+digest+`"}`,"owner")
 var payload struct{Sharing sharing.OwnerView `json:"sharing"`}
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&payload)!=nil||payload.Sharing.Revision!=1{t.Fatal(w.Code,w.Body)}
 route:=ExternalPrefix+"shares/"+payload.Sharing.ID
 if w=request(a,"GET",route,"","recipient");w.Code!=200||!strings.Contains(w.Body.String(),"reviewed text")||strings.Contains(w.Body.String(),"private-runtime"){t.Fatal(w.Code,w.Body)}
 if w=request(a,"GET",route,"","other");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w=request(a,"POST",p+"/messages",`{"message_id":"x","text":"fresh"}`,"recipient");w.Code!=404||f.submits!=0{t.Fatal(w.Code,w.Body)}
 if w=request(a,"GET",ExternalPrefix+"shares","","recipient");w.Code!=200||strings.Contains(w.Body.String(),"reviewed text"){t.Fatal(w.Code,w.Body)}
 if w=request(a,"POST",p+"/share",`{"action":"revoke","expected_revision":1}`,"owner");w.Code!=200{t.Fatal(w.Code,w.Body)}
 if w=request(a,"GET",route,"","recipient");w.Code!=404{t.Fatal(w.Code,w.Body)}
}

func TestSharedRecipientImportIndependentBindingAndRevocation(t *testing.T){
 a,engine:=fixture(t);source:=ExternalPrefix+"ext_1234567890123456"
 original:=a.Scope;a.Scope=func(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){
  if r.Header.Get("X-Fixture-Auth")=="recipient"&&strings.HasPrefix(id,importConversationPrefix){
   return agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"user:recipient",WorkspaceID:"recipient-w",WorkspaceRoot:"/recipient",PolicyGeneration:"1",CredentialGeneration:"recipient-1"},nil
  }
  scope,e:=original(r,id,action);scope.OwnerID="user:owner";return scope,e
 }
 if w:=request(a,"POST",source,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 rows:=[]agentengine.SettledTextRow{{Role:"user",Text:"historical reference"}};digest,e:=operation.Digest(rows);if e!=nil{t.Fatal(e)}
 history:=agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}
 access:=&shareAPIFixture{history:history};a.Runs=access;a.ShareAccess=access
 root:=t.TempDir();if e=os.Chmod(root,0700);e!=nil{t.Fatal(e)};a.Shares,e=sharing.Open(root,access);if e!=nil{t.Fatal(e)}
 stage:=&importFixture{history:history};a.Attachments=stage
 w:=request(a,"POST",source+"/share",`{"action":"publish","usernames":["recipient"],"confirm_share":true,"fingerprint":"`+digest+`"}`,"owner")
 var published struct{Sharing sharing.OwnerView `json:"sharing"`}
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&published)!=nil{t.Fatal(w.Code,w.Body)}
 route:=ExternalPrefix+"shares/"+published.Sharing.ID+"/import"
 body:=`{"engine":"third","expected_revision":1,"fingerprint":"`+digest+`","confirm_import":true}`
 for _,actor:=range []string{"owner","other"}{if w=request(a,"POST",route,body,actor);w.Code!=404||stage.stages!=0{t.Fatal(actor,w.Code,w.Body)}}
 if w=request(a,"POST",route,strings.Replace(body,`"expected_revision":1`,`"expected_revision":2`,1),"recipient");w.Code!=409||stage.stages!=0{t.Fatal(w.Code,w.Body)}
 var first ImportedConversation
 for n:=0;n<2;n++{
  w=request(a,"POST",route,body,"recipient");var got ImportedConversation
  if w.Code!=201||json.Unmarshal(w.Body.Bytes(),&got)!=nil||got.ExecutionEnabled||stage.target.Scope.OwnerID!="user:recipient"||stage.target.Scope.CredentialGeneration!="recipient-1"||stage.target.ConversationID!=got.ID||engine.submits!=0{t.Fatal(w.Code,w.Body)}
  if n==0{first=got}else if first!=got{t.Fatal(first,got)}
 }
 if w=request(a,"GET",source,"","recipient");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w=request(a,"POST",source+"/share",`{"action":"revoke","expected_revision":1}`,"owner");w.Code!=200{t.Fatal(w.Code,w.Body)}
 if w=request(a,"POST",route,body,"recipient");w.Code!=404||stage.stages!=2{t.Fatal(w.Code,w.Body)}
 if w=request(a,"GET",ExternalPrefix+first.ID,"","recipient");w.Code!=200{t.Fatal("independent recipient copy lost",w.Code,w.Body)}
}
