package taskdeckbridge

import (
 "context"
 "net/http"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func(a *API)settledHistory(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,engine agentengine.Engine){
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 admission,ok:=a.Runs.(agentengine.SettledTextAdmission);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
 ctx,cancel:=context.WithTimeout(r.Context(),30*time.Second);defer cancel()
 history,e:=admission.ReadSettledHistory(ctx,engine,binding.Ref);if e!=nil{engineFailure(w,e);return}
 if !a.liveObservation(w,r,id,scope,binding){return}
 write(w,200,map[string]any{"id":id,"history":history})
}
