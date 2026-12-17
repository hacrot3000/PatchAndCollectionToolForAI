package server
import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type attachmentMCPFixture struct{item ExternalMCPAttachment;calls int}
func(f *attachmentMCPFixture)ReadMCPAttachment(context.Context,agentengine.SessionRef,string)(ExternalMCPAttachment,error){f.calls++;return f.item,nil}
type attachmentGrantFixture struct{externalCatalogFixturePolicy;ids []string}
func(p *attachmentGrantFixture)AttachmentIDs(context.Context,agentengine.SessionRef)([]string,error){return p.ids,nil}
func TestExternalMCPAttachmentGrantAndDigest(t *testing.T){
 ctx:=context.Background();id:="att_"+strings.Repeat("a",64)
 sum:=sha256.Sum256([]byte("fixture"))
 fixture:=&attachmentMCPFixture{item:ExternalMCPAttachment{ID:id,Name:"a.txt",MediaType:"text/plain",Size:7,SHA256:hex.EncodeToString(sum[:]),Text:"fixture"}}
 policy:=&attachmentGrantFixture{ids:[]string{id}}
 b:=&ExternalMCPReadBackend{Policy:policy,AttachmentReads:fixture}
 ref:=gateRef(t.TempDir(),"one")
 if _,e:=b.attachmentObservation(ctx,ref,"read_attachment",id);e!=nil{t.Fatal(e)}
 result,e:=b.attachmentObservation(ctx,ref,"list_attachments","");if e!=nil{t.Fatal(e)}
 items:=result.(map[string]any)["items"].([]ExternalMCPAttachment);if len(items)!=1||items[0].Text!=""{t.Fatal(items)}
 policy.deniedResource=id;if _,e=b.attachmentObservation(ctx,ref,"read_attachment",id);e==nil||fixture.calls!=2{t.Fatal("denied read")}
 policy.deniedResource="";fixture.item.Text="changed";if _,e=b.attachmentObservation(ctx,ref,"read_attachment",id);e==nil{t.Fatal("digest mismatch")}
 for _,raw:=range []string{`{"attachment_id":"../file"}`,`{"attachment_id":"`+id+`","attachment_id":"`+id+`"}`}{if _,e=externalMCPAttachmentID([]byte(raw));e==nil{t.Fatal(raw)}}
 grant:=ExternalMCPCapabilityGrant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration,Tools:map[string][]string{"list_attachments":{id}}}
 if _,e=externalMCPGrantPin(grant,false);e!=nil{t.Fatal(e)}
 grant.Tools["list_attachments"]=[]string{"not-an-attachment"};if _,e=externalMCPGrantPin(grant,false);e==nil{t.Fatal("invalid grant ID")}
}
