//go:build linux && (amd64 || arm64)

package runtimehost

import(
 "strings"
 "testing"
)
func TestContainedTaskPlanRejectsUnsafeBinds(t *testing.T){
 pin:=strings.Repeat("a",64)
 p:=ContainedTaskPlan{Key:pin,RuntimeID:"r",ExecutionPin:pin,Generation:1,Workspace:"/work/project",Cwd:"/work/project",Binary:"/tool/bin/task",BinarySHA256:pin,Launcher:"/tool/bin/launcher",LauncherSHA256:pin,ToolchainPath:"/tool/bin",Toolchain:[]RootBind{{Source:"/tool",Target:"/tool",ReadOnly:true}},UID:12000}
 got,e:=taskRootPlan(p,"/private/tasks");if e!=nil{t.Fatal(e)}
 if len(got.Binds)!=2||!got.Binds[1].ReadOnly{t.Fatal(got)}
 p.Toolchain[0].ReadOnly=false;if _,e=taskRootPlan(p,"/private/tasks");e==nil{t.Fatal("writable toolchain")}
 p.Toolchain[0].ReadOnly=true;p.Cwd="/outside";if _,e=taskRootPlan(p,"/private/tasks");e==nil{t.Fatal("foreign cwd")}
 p.Cwd=p.Workspace;p.Toolchain=append(p.Toolchain,RootBind{Source:"/private",Target:"/private",ReadOnly:true});if _,e=taskRootPlan(p,"/private/tasks");e==nil{t.Fatal("private state bind")}
}
