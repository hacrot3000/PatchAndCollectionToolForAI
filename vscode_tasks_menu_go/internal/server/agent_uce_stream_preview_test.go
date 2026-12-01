package server

import (
 "context"
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPUCEPreviewAttemptIsolation(t *testing.T){
 ctx:=context.Background()
 cb,finish:=beginUCERunPreview("w","o","r",ctx);defer finish()
 cb(agentchat.StreamEvent{Type:"tool.call.delta",CallID:"c",CallName:uce.ToolName,Arguments:`{"e":"d F1:1"}`})
 v:=uceRunPreviewViews("w","o","r")
 if len(v)!=1||!v[0].Provisional||v[0].Ops!=1{t.Fatal(v)}
 if len(uceRunPreviewViews("w","other","r"))!=0||len(uceRunPreviewViews("other","o","r"))!=0{t.Fatal("scope leak")}
 next,end:=beginUCERunPreview("w","o","r",ctx);defer end()
 finish()
 cb(agentchat.StreamEvent{Type:"tool.call.delta",CallID:"late",CallName:uce.ToolName,Arguments:`{"e":"d F1:1"}`})
 if len(uceRunPreviewViews("w","o","r"))!=0{t.Fatal("old attempt leaked")}
 next(agentchat.StreamEvent{Type:"tool.call.delta",CallID:"c",CallName:uce.ToolName,Arguments:`{"e":"r F1:1\n+unfinished`})
 if v=uceRunPreviewViews("w","o","r");len(v)!=1||v[0].Ops!=0{t.Fatal(v)}
 end()
 if len(uceRunPreviewViews("w","o","r"))!=0{t.Fatal("preview survived cleanup")}
}
func TestOMPLegacyUCEPreviewDisplayOnly(t *testing.T){
 x:=agentchat.Session{ID:"uce-preview",Owner:"local",Workspace:"w",Status:"requesting_ai"}
 cb,end:=beginAgentLivePreview(x.Workspace,x.Owner,x.ID,"a",true,time.Now());defer end()
 _=cb(agentchat.StreamEvent{Type:"response.output_item.done",CallID:"c",CallName:uce.ToolName,Arguments:`{"e":"d F1:1"}`})
 v:=agentLivePreviewForSession(x.Workspace,x)
 if v==nil||len(v.UCE)!=1||v.UCE[0].Ops!=1||v.Text!=""{t.Fatal(v)}
}
