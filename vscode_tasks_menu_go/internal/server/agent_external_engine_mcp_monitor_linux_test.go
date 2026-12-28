//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "errors"
 "sync/atomic"
 "testing"
 "time"
)

func TestExternalMCPRecoveryMonitorLifecycle(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 done:=make(chan struct{});exited:=make(chan struct{});called:=make(chan struct{},1)
 var calls,closes atomic.Int32
 go func(){defer close(exited);monitorDurableMCPRecovery(ctx,done,time.Millisecond,func(context.Context)(int,error){
  n:=calls.Add(1);if n==1{called<-struct{}{};return 1,nil};return 0,errors.New("storage failure")
 },func(){closes.Add(1)})}()
 select{case <-called:case <-time.After(time.Second):t.Fatal("recovery not attempted")}
 select{case <-exited:case <-time.After(time.Second):t.Fatal("monitor did not stop after storage failure")}
 if calls.Load()!=2||closes.Load()!=1{t.Fatal(calls.Load(),closes.Load())}

 stopped:=make(chan struct{});close(stopped);var unexpected atomic.Int32
 monitorDurableMCPRecovery(ctx,stopped,time.Hour,func(context.Context)(int,error){unexpected.Add(1);return 0,nil},func(){unexpected.Add(1)})
 if unexpected.Load()!=0{t.Fatal("recovery ran after listener closed")}
}
