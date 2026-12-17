package server

import (
 "context"
 "os"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
)
func TestExternalProviderRunRefRequiresExactReservation(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{};gate,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer gate.Close()
 ref:=gateRef(t.TempDir(),"one");grant:=egress.Grant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration}
 if _,found,e:=gate.providerRunRef(ctx,grant);e!=nil||found{t.Fatal(found,e)}
 engine:=&externalGateEngine{};if _,e=gate.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 defer func(){proof.terminal=true;_ = gate.Settle(ctx,ref,"m")}()
 if got,found,e:=gate.providerRunRef(ctx,grant);e!=nil||!found||got!=ref{t.Fatal(got,found,e)}
 bad:=grant;bad.RuntimeGeneration++;if _,found,e:=gate.providerRunRef(ctx,bad);e!=nil||found{t.Fatal(found,e)}
 bad=grant;bad.Scope.OwnerID="foreign";if _,found,e:=gate.providerRunRef(ctx,bad);e!=nil||found{t.Fatal(found,e)}
 proof.terminal=true;if e=gate.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 if _,found,e:=gate.providerRunRef(ctx,grant);e!=nil||found{t.Fatal(found,e)}
}
func TestExternalProviderVersionCoversCurrentCatalog(t *testing.T){
 p:=agentchat.ProviderConfig{ID:"p",APIType:"chat_completions",BaseURL:"https://example.com/v1",Models:[]agentchat.ModelConfig{{ID:"m",Name:"M"}}}
 a,e:=externalProviderVersion(p);if e!=nil||len(a)!=64{t.Fatal(a,e)}
 p.Models[0].ToolCalling=true;b,e:=externalProviderVersion(p);if e!=nil||a==b{t.Fatal(b,e)}
 access:=&ExternalProviderAccess{};if _,e=access.Bearer(context.Background(),egress.Grant{});e==nil{t.Fatal("missing live authority allowed")}
}

func TestExternalProviderRequestLeaseFencesTerminalRelease(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};gate,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)};defer gate.Close()
 ref:=gateRef(t.TempDir(),"one");grant:=egress.Grant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration}
 if _,_,e=gate.beginProviderRequest(ctx,grant);e==nil{t.Fatal("unreserved provider request")}
 engine:=&externalGateEngine{};if _,e=gate.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 defer gate.Settle(ctx,ref,"m")
 pinned,release,e:=gate.beginProviderRequest(ctx,grant);if e!=nil{t.Fatal(e)};defer release()
 if got,e:=gate.pinnedProviderRef(pinned,grant);e!=nil||got!=ref{t.Fatal(got,e)}
 if e=gate.Settle(ctx,ref,"m");e==nil{t.Fatal("released active provider request")}
 bad:=grant;bad.ProviderID="other";if _,e=gate.pinnedProviderRef(pinned,bad);e==nil{t.Fatal("changed grant")}
 release();release()
 if _,e=gate.pinnedProviderRef(pinned,grant);e==nil{t.Fatal("released request still authorized")}
 if e=gate.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 if _,_,e=gate.beginProviderRequest(ctx,grant);e==nil{t.Fatal("settled run admitted")}
}
