package taskdeckbridge

import (
 "context"
 "io"
 "net/http"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// Verify the live host scope and binding before every event/heartbeat. The
// request-scoped resolver must recheck authorization, not just cached cookies.
func(a *API) eventAuthorized(r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding)bool{
 if !a.available()||r.Context().Err()!=nil{return false}
 now,e:=a.Scope(r,id,agentengine.ActionObserve);if e!=nil||now!=scope{return false}
 current,e:=a.Bindings.Get(scope,id);if e!=nil||current!=binding{return false}
 engine,e:=a.Registry.Resolve(binding.Ref.Engine);return e==nil&&engine!=nil
}

// Events are invalidations only. They contain no engine/session ID, raw
// provider payload or transcript. The browser must GET a fresh authorized
// snapshot on connect/disconnect and invalidation. No replay cursor exists.
func(a *API) events(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,engine agentengine.Engine){
 if r.URL.RawQuery!=""||r.URL.ForceQuery||r.Header.Get("Last-Event-ID")!=""{fail(w,400,"snapshot_required");return}
 flusher,ok:=w.(http.Flusher);if !ok{fail(w,503,"stream_unavailable");return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel();r=r.WithContext(ctx)
 if !a.eventAuthorized(r,id,scope,binding){fail(w,404,"conversation_unavailable");return}
 sub,e:=engine.Subscribe(ctx,binding.Ref,"");if e!=nil{engineFailure(w,e);return};if sub.Close==nil||sub.Events==nil||sub.Errors==nil{if sub.Close!=nil{sub.Close()};fail(w,503,"stream_unavailable");return};defer sub.Close()
 if !a.eventAuthorized(r,id,scope,binding){fail(w,404,"conversation_unavailable");return}
 w.Header().Set("Content-Type","text/event-stream");w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Accel-Buffering","no");w.WriteHeader(200)
 writeFrame:=func(frame string)bool{
  if !a.eventAuthorized(r,id,scope,binding){return false}
  // Bound writes where supported by the HTTP server. Cancellation cannot
  // reliably unblock arbitrary custom ResponseWriters, which are not used
  // as a production transport.
  _=http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5*time.Second))
  if _,e:=io.WriteString(w,frame);e!=nil{return false};flusher.Flush();return true
 }
 const invalidate="event: snapshot_required\ndata: {}\n\n"
 if !writeFrame(invalidate){return};tick:=time.NewTicker(time.Second);defer tick.Stop()
 for{select{
 case <-ctx.Done():return
 case <-tick.C:if !writeFrame(": heartbeat\n\n"){return}
 case _,ok:=<-sub.Errors:if !ok{return};return
 case event,ok:=<-sub.Events:
  if !ok{return};if event.SessionID!=binding.Ref.ExternalID{continue}
  if !writeFrame(invalidate){return}
 }}
}
