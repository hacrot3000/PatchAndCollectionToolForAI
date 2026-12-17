package server

import (
 "context"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

// ExternalAgentStartup is supplied only by trusted deployment composition.
// Nil preserves the existing Native server startup. An opted-in failure
// MUST prevent HTTP/Native admission, since unresolved reservations may
// already own global slots and workspaces.
type ExternalAgentStartup interface{
 Start(context.Context,*Server)(*taskdeckbridge.API,func(context.Context)error,func(),error)
}
func(s *Server) startExternalAgent(life context.Context)(func(),error){
 if s.ExternalAgentStartup==nil{return func(){},nil}
 if s.ExternalAgentAPI!=nil||life==nil||life.Err()!=nil{return nil,agentengine.ErrConflict}
 api,monitor,closeHost,e:=s.ExternalAgentStartup.Start(life,s)
 if e!=nil{return nil,e}
 if api==nil||api.Registry==nil||!api.Enabled||monitor==nil||closeHost==nil{if closeHost!=nil{closeHost()};return nil,agentengine.ErrDisabled}
 s.ExternalAgentAPI=api
 // Keep the monitor independent of the browser and never release unresolved
 // reservations because of an observer failure. Disable the external engine
 // and stop new provider egress on a fatal monitor error.
 ctx,cancel:=context.WithCancel(life);done:=make(chan struct{})
 go func(){
  defer close(done)
  if e:=monitor(ctx);e!=nil&&!errors.Is(e,context.Canceled)&&ctx.Err()==nil{
   _=api.Registry.Enable(agentengine.OpenCodeEngine,false)
   closeHost()
   if s.Log!=nil{s.Log.Print("external agent terminal monitor stopped; engine disabled, reservations retained")}
  }
 }()
 return func(){cancel();closeHost();select{case <-done:case <-time.After(10*time.Second):};_ = api.Registry.Enable(agentengine.OpenCodeEngine,false)},nil
}
