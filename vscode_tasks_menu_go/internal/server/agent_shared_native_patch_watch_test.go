package server

import (
 "context"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/session"
)

type revokedPatchWatchFixture struct {
 fakeAgentPatchProtocol
 meta session.Metadata
 stops int
}
func(f *revokedPatchWatchFixture) Metadata(id string)(session.Metadata,bool){return f.meta,id==f.meta.ID}
func(f *revokedPatchWatchFixture) Stop(id string)error{
 if id==f.meta.ID{f.stops++}
 return nil
}
func TestSharedNativePatchWatcherOnlyStopsExactRevokedSelection(t *testing.T){
 s:=sharedLoginTestServer(t)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 u,e:=s.Identity.UserByUsername(ctx,"alice");if e!=nil{t.Fatal(e)}
 p,e:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID);if e!=nil{t.Fatal(e)}
 _,a,e:=identity.CreateBrowserSession(ctx,s.Identity,p.ID,u.ID,time.Now());if e!=nil{t.Fatal(e)}
 binding:=agentBrowserSessionBinding{a.ID,a.ProjectID,a.UserID}
 ctx=context.WithValue(ctx,agentBrowserSessionContextKey{},binding)
 owner:="user:"+string(u.ID)
 meta:=session.Metadata{ID:"native-1",Kind:"patch",Status:"running",OwnerUserID:string(u.ID),ProjectID:string(p.ID),Cwd:s.Workspace,Label:"Patch Tool"+agentNativeRunLabelSuffix}
 item:=session.ProtocolItemState{Index:1,Name:"approved.zip",Kind:"PATCH",Status:"RUNNING"}
 f:=&revokedPatchWatchFixture{fakeAgentPatchProtocol:fakeAgentPatchProtocol{expectedID:meta.ID,state:session.ProtocolState{Items:[]session.ProtocolItemState{item}}},meta:meta}
 s.Sessions=f
 call:=agentchat.ToolCallRecord{CallID:"call-1",PatchSessionID:meta.ID,QueuePath:"patchs/approved.zip",SelectedIndex:1,PromptID:"prompt-1"}
 short,stop:=context.WithTimeout(ctx,25*time.Millisecond)
 s.monitorSharedAgentNativePatch(short,binding,owner,"conversation-1",call,5*time.Millisecond);stop()
 if f.stops!=0{t.Fatal("valid session stopped")}
 if e=s.Identity.RevokeAuthSession(ctx,a.ID,time.Now());e!=nil{t.Fatal(e)}
 f.meta.ProjectID="other-project"
 s.monitorSharedAgentNativePatch(ctx,binding,owner,"conversation-1",call,5*time.Millisecond)
 if f.stops!=0{t.Fatal("foreign project stopped")}
 f.meta=meta
 other:=item;other.Index=2;other.Name="other.zip"
 f.state.Items=append(f.state.Items,other)
 short,stop=context.WithTimeout(ctx,25*time.Millisecond)
 s.monitorSharedAgentNativePatch(short,binding,owner,"conversation-1",call,5*time.Millisecond);stop()
 if f.stops!=0{t.Fatal("multi-item session stopped")}
 f.state.Items=[]session.ProtocolItemState{item}
 s.monitorSharedAgentNativePatch(ctx,binding,owner,"conversation-1",call,5*time.Millisecond)
 if f.stops!=1{t.Fatal("exact revoked native item not stopped")}
}
