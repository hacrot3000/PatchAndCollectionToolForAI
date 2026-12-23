//go:build linux && (amd64 || arm64)

package server

import (
 "encoding/json"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
)
func TestLocalExternalControlsExactGrants(t *testing.T){
 c:=LocalExternalControls{Permissions:true,Selection:true,AllowOnce:[]LocalExternalPermissionRule{{Action:"fixture.read",Resources:[]string{"/work/a"}}},Agents:[]string{"build","plan"},Variants:map[string][]string{"m":{"high"}}}
 if e:=validateLocalControls(c);e!=nil{t.Fatal(e)}
 r:=v2.PermissionRequest{Action:"fixture.read",Resources:[]string{"/work/a"}}
 if !localPermissionAllowed(c,r){t.Fatal("exact once denied")}
 r.Metadata=json.RawMessage(`{"extra":"hidden"}`);if localPermissionAllowed(c,r){t.Fatal("hidden metadata approved")}
 r.Metadata=nil;r.Resources=[]string{"/work/b"};if localPermissionAllowed(c,r){t.Fatal("foreign resource approved")}
 r.Resources=[]string{"/work/a","/work/b"};if localPermissionAllowed(c,r){t.Fatal("broader resource approved")}
 cat:=egress.ManagedProvider{ProviderID:"p",Models:[]egress.ModelConfig{{ID:"m"}}}
 if !localSelectionAllowed(c,cat,agentengine.ModelRef{Provider:"p",Model:"m",Variant:"high"},"build"){t.Fatal("approved selection denied")}
 for _,m:=range []agentengine.ModelRef{{Provider:"other",Model:"m"},{Provider:"p",Model:"other"},{Provider:"p",Model:"m",Variant:"unlisted"}}{if localSelectionAllowed(c,cat,m,""){t.Fatal("foreign model",m)}}
 if localSelectionAllowed(c,cat,agentengine.ModelRef{},"plugin-agent"){t.Fatal("untrusted agent")}
 c.AllowOnce[0].Resources=[]string{"*"};if e:=validateLocalControls(c);e==nil{t.Fatal("wildcard grant")}
}

func TestLocalExternalSelectionOptionsUseExactGrants(t *testing.T){
 c:=LocalExternalControls{Selection:true,Agents:[]string{"plan"},Variants:map[string][]string{"m":{"high","high"},"unknown":{"low"}}}
 cat:=egress.ManagedProvider{ProviderID:"p",Models:[]egress.ModelConfig{{ID:"m"}}}
 options:=localSelectionOptions(c,cat)
 if len(options.Models)!=2||options.Models[0]!=(agentengine.ModelRef{Provider:"p",Model:"m"})||options.Models[1]!=(agentengine.ModelRef{Provider:"p",Model:"m",Variant:"high"})||len(options.Agents)!=1||options.Agents[0]!="plan"{t.Fatal(options)}
 c.Selection=false;if options=localSelectionOptions(c,cat);len(options.Models)!=0||len(options.Agents)!=0{t.Fatal(options)}
}
