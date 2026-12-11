//go:build linux

package main

import (
 "context"
 "flag"
 "log"
 "os"
 "os/signal"
 "syscall"

 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

func main(){
 config:=flag.String("config","/etc/taskdeck/cer-executor.json","root-owned supervisor configuration")
 flag.Parse()
 c,err:=commandrequest.LoadSharedExecutorConfig(*config);if err!=nil{log.Fatal(err)}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 if err=commandrequest.ServeSharedExecutor(ctx,c);err!=nil{log.Fatal(err)}
}
