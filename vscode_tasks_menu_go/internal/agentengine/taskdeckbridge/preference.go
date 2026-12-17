package taskdeckbridge

import(
 "net/http"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// This resource is separate from session creation. Preference never changes a
// binding or triggers runtime startup. An unavailable saved engine remains
// explicitly unavailable rather than silently falling back to Native.
func(a *API) preference(w http.ResponseWriter,r *http.Request){
 if a.Preferences==nil{fail(w,503,"preference_unavailable");return}
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 action:=agentengine.ActionObserve
 switch r.Method{case http.MethodGet:case http.MethodPut:action=agentengine.ActionPreference;default:fail(w,405,"method_not_allowed");return}
 scope,e:=a.Scope(r,"preference",action);if e!=nil||scope.Validate()!=nil{fail(w,404,"conversation_unavailable");return}
 if action==agentengine.ActionPreference{
  var req struct{Engine agentengine.EngineID `json:"engine"`};if !decode(w,r,&req){return};if req.Engine==""{fail(w,400,"invalid_engine");return}
  if _,e=a.Registry.Resolve(req.Engine);e!=nil{engineFailure(w,e);return}
  current,e:=a.Scope(r,"preference",action);if e!=nil||current!=scope||r.Context().Err()!=nil{fail(w,404,"conversation_unavailable");return}
  if e=a.Preferences.Set(scope,req.Engine);e!=nil{engineFailure(w,e);return}
 }
 saved,e:=a.Preferences.Get(scope);if e!=nil{engineFailure(w,e);return}
 current,e:=a.Scope(r,"preference",action);if e!=nil||current!=scope||r.Context().Err()!=nil{fail(w,404,"conversation_unavailable");return}
 _,e=a.Registry.Resolve(saved)
 write(w,200,map[string]any{"engine":saved,"available":e==nil})
}
