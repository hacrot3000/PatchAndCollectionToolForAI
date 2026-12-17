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

func TestContainedTaskConsoleBoundedTail(t *testing.T){
 c:=&taskConsoleCapture{}
 a:=strings.Repeat("a",TaskConsoleLimit-1);b:=strings.Repeat("b",12)
 if n,e:=c.Write([]byte(a));e!=nil||n!=len(a){t.Fatal(n,e)}
 _,_=c.Write([]byte(b));out:=c.snapshot()
 if !validTaskConsole(out)||out.Total!=uint64(len(a)+len(b))||len(out.Tail)!=TaskConsoleLimit||!strings.HasSuffix(string(out.Tail),b){t.Fatal("tail")}
 _,_=c.Write([]byte(strings.Repeat("c",TaskConsoleLimit*2)))
 if string(out.Tail)==string(c.snapshot().Tail){t.Fatal("snapshot aliased")}
 out.Total=1;if validTaskConsole(out){t.Fatal("invalid length")}
}
