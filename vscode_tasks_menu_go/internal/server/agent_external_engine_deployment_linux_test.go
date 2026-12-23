//go:build linux && (amd64 || arm64)

package server

import (
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/config"
)
func TestLocalExternalDeploymentRestrictedOptIn(t *testing.T){
 d:=localExternalDeployment{Version:1,WorkspaceRoot:"/work/project",ProfilePath:"/etc/taskdeck/profile.json",ProfileSHA256:strings.Repeat("a",64),PrivateRoot:"/var/lib/taskdeck/runtime",IdentityRoot:"/var/lib/taskdeck/identity",CgroupRoot:"/sys/fs/cgroup/taskdeck",UIDFirst:12000,UIDLast:12001,Limits:runtimehost.CgroupLimits{MemoryBytes:128<<20,PIDs:64,CPUQuota:100000}}
 raw,e:=json.Marshal(d);if e!=nil{t.Fatal(e)}
 if _,e=decodeLocalExternalDeployment(raw,d.WorkspaceRoot);e!=nil{t.Fatal(e)}
 d.InactivitySeconds=90;configured,_:=json.Marshal(d);if got,e:=decodeLocalExternalDeployment(configured,d.WorkspaceRoot);e!=nil||got.InactivitySeconds!=90{t.Fatal(got,e)}
 d.InactivitySeconds=10;invalid,_:=json.Marshal(d);if _,e:=decodeLocalExternalDeployment(invalid,d.WorkspaceRoot);e==nil{t.Fatal("invalid watchdog interval")};d.InactivitySeconds=0
 if _,e=decodeLocalExternalDeployment(raw,"/work/other");e==nil{t.Fatal("cross-workspace deployment")}
 d.PrivateRoot="/work/project/private";raw,_=json.Marshal(d);if _,e=decodeLocalExternalDeployment(raw,d.WorkspaceRoot);e==nil{t.Fatal("workspace-controlled state")}
 cfg:=config.Default();if localExternalListenerPolicy(cfg){t.Fatal("unauthenticated deployment")}
 cfg.AuthEnabled=true;cfg.Password="fixture-secret";if !localExternalListenerPolicy(cfg){t.Fatal("private listener denied")}
 cfg.Bind="0.0.0.0";if localExternalListenerPolicy(cfg){t.Fatal("public listener accepted")}
 cfg.Bind="127.0.0.1";cfg.RemoteAccessEnabled=true;if localExternalListenerPolicy(cfg){t.Fatal("remote deployment accepted")}
 cfg.RemoteAccessEnabled=false;cfg.SharedServerEnabled=true;if localExternalListenerPolicy(cfg){t.Fatal("shared deployment accepted")}
 if localExternalDeploymentPath("/etc/taskdeck/opencode","/work/a")==localExternalDeploymentPath("/etc/taskdeck/opencode","/work/b"){t.Fatal("deployment collision")}
}
