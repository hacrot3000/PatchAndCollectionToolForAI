package server

import (
 "context"
 "errors"
 "sync/atomic"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)
type externalStartupFixture struct{starts,closes atomic.Int32; fail bool; fatal chan struct{}}
func(f *externalStartupFixture)Start(ctx context.Context,s *Server)(*taskdeckbridge.API,func(context.Context)error,func(),error){
 f.starts.Add(1);if f.fail{return nil,nil,nil,agentengine.ErrDisabled}
 api:=&taskdeckbridge.API{Enabled:true,Registry:agentengine.NewRegistry()}
 return api,func(ctx context.Context)error{select{case <-ctx.Done():return ctx.Err();case <-f.fatal:return errors.New("fixture observer failure")}},func(){f.closes.Add(1)},nil
}
func TestExternalStartupDisabledAndFailureBeforeAdmission(t *testing.T){
 s:=&Server{};ctx:=context.Background();closeHost,e:=s.startExternalAgent(ctx);if e!=nil||s.ExternalAgentAPI!=nil{t.Fatal(e)};closeHost()
 f:=&externalStartupFixture{fail:true};s.ExternalAgentStartup=f
 if _,e=s.startExternalAgent(ctx);!errors.Is(e,agentengine.ErrDisabled)||s.ExternalAgentAPI!=nil||f.starts.Load()!=1{t.Fatal(e)}
}
func TestExternalStartupOwnsMonitorLifecycle(t *testing.T){
 f:=&externalStartupFixture{fatal:make(chan struct{})};s:=&Server{ExternalAgentStartup:f}
 closeHost,e:=s.startExternalAgent(context.Background());if e!=nil||s.ExternalAgentAPI==nil{t.Fatal(e)}
 closeHost();if f.starts.Load()!=1||f.closes.Load()!=1{t.Fatal(f.starts.Load(),f.closes.Load())}
}