// Trusted foreground launcher. No fallback if kernel confinement fails.
package main

import (
 "fmt"
 "os"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/sandbox"
)

func main(){
 if len(os.Args)==2&&os.Args[1]=="--abi"{v,e:=sandbox.ABI();if e==nil{fmt.Println(v);return};os.Exit(1)}
 if len(os.Args)<4||os.Args[1]!="--policy"{os.Exit(2)}
 p,e:=sandbox.Decode(os.Args[2]);if e==nil{e=sandbox.Exec(p,os.Args[3],os.Args[3:],os.Environ())}
 if e!=nil{fmt.Fprintln(os.Stderr,"OpenCode sandbox launch denied");os.Exit(1)}
}
