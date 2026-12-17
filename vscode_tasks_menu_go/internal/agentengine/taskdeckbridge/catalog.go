package taskdeckbridge

import (
 "net/http"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type catalogEntry struct {
 ID string `json:"id"`
 Engine agentengine.EngineID `json:"engine"`
 Available bool `json:"available"`
 Diagnostic string `json:"diagnostic,omitempty"`
}

// The host must resolve the reserved catalog resource using authenticated
// owner/project/workspace, then independently authorize every returned ID.
// Catalog is metadata-only; never probes or launches an engine.
func(a *API) catalog(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{fail(w,405,"method_not_allowed");return}
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 scope,e:=a.Scope(r,"catalog",agentengine.ActionObserve);if e!=nil||scope.Validate()!=nil{fail(w,404,"conversation_unavailable");return}
 items,e:=a.Bindings.Catalog(scope);if e!=nil{engineFailure(w,e);return}
 out:=make([]catalogEntry,0,len(items));for _,item:=range items{
  if !externalID.MatchString(item.ConversationID){continue}
  live,e:=a.Scope(r,item.ConversationID,agentengine.ActionObserve);if e!=nil||live!=scope{continue}
  entry:=catalogEntry{ID:item.ConversationID,Engine:item.Engine};engine,e:=a.Registry.Resolve(item.Engine)
  switch{case item.Stale:entry.Diagnostic="binding_generation_stale";case e!=nil||engine==nil:entry.Diagnostic="engine_unavailable";default:entry.Available=true}
  out=append(out,entry)
 }
 live,e:=a.Scope(r,"catalog",agentengine.ActionObserve);if e!=nil||live!=scope||r.Context().Err()!=nil{fail(w,404,"conversation_unavailable");return}
 write(w,200,map[string]any{"conversations":out})
}
