package server

import (
 "context"
 "errors"

 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

func(s *Server) agentRunRequestAdmission(ctx context.Context,owner string)(any,error){
 if !s.Config.SharedServerEnabled{return nil,nil}
 binding,ok:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok{binding,ok=agentrun.ExecutionAdmission(ctx).(agentBrowserSessionBinding)}
 if !ok{return nil,errors.New("verified browser session required for shared run")}
 ctx=context.WithValue(ctx,agentBrowserSessionContextKey{},binding)
 if err:=s.agentLiveProviderAdmission(ctx,owner);err!=nil{return nil,err}
 return binding,nil
}
func(s *Server) agentRunExecutionContext(ctx context.Context,owner string)(context.Context,error){
 if !s.Config.SharedServerEnabled{return ctx,nil}
 binding,ok:=agentrun.ExecutionAdmission(ctx).(agentBrowserSessionBinding)
 if !ok{return nil,agentrun.RetrySafeError{Err:errors.New("fresh authenticated run admission required")}}
 ctx=context.WithValue(ctx,agentBrowserSessionContextKey{},binding)
 if err:=s.agentLiveProviderAdmission(ctx,owner);err!=nil{return nil,agentrun.RetrySafeError{Err:err}}
 return ctx,nil
}
