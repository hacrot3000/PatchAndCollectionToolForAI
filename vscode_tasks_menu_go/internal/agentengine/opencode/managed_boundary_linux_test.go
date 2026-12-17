//go:build linux && (amd64 || arm64)

package opencode

import(
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/sandbox"
)
func TestManagedPlanUsesPinnedConfigAndPrivateGatewayOnly(t *testing.T){
 r:=managedReceipt{Layout:runtimehost.Layout{Workspace:"/work",Home:"/private/home",Config:"/private/config",Data:"/private/data",Cache:"/private/cache",State:"/private/state",Temp:"/private/tmp",Logs:"/private/logs"},Config:egress.PreparedConfig{Path:"/host/config.json",SHA256:"pin"},Spec:ManagedLaunchSpec{Launcher:"/tools/launcher",APIPort:18080,GatewayPort:18081,Toolchain:[]runtimehost.RootBind{{Source:"/tools",Target:"/tools",ReadOnly:true}}}}
 p,e:=managedPlan(r);if e!=nil{t.Fatal(e)}
 if p.RootFS==nil||p.RootFS.ManagedConfigSHA256!="pin"||len(p.RootFS.Binds)!=10||p.RootFS.Binds[9].Target!="/etc/opencode/opencode.json"||!p.RootFS.Binds[9].ReadOnly||len(p.Prefix)!=2{t.Fatal(p)}
 policy,e:=sandbox.Decode(p.Prefix[1]);if e!=nil||policy.BindPort!=18080||len(policy.ConnectPorts)!=1||policy.ConnectPorts[0]!=18081||len(policy.Writable)!=8{t.Fatal(policy,e)}
 r.Spec.Toolchain[0].ReadOnly=false;if _,e=managedPlan(r);e==nil{t.Fatal("writable toolchain")}
}
