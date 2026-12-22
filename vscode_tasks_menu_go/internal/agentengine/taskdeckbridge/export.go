package taskdeckbridge

import (
 "encoding/json"
 "net/http"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// Every finite observation rechecks the current authoritative scope after
// potentially slow native I/O, just like continuous SSE observations.
func(a *API)liveObservation(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding)bool{
 if !a.available()||r.Context().Err()!=nil{fail(w,503,"external_engine_disabled");return false}
 current,e:=a.Scope(r,id,agentengine.ActionObserve)
 if e!=nil||current!=scope{fail(w,404,"conversation_unavailable");return false}
 saved,e:=a.Bindings.Get(scope,id)
 if e!=nil||saved!=binding{fail(w,409,"engine_binding_conflict");return false}
 engine,e:=a.Registry.Resolve(binding.Ref.Engine)
 if e!=nil||engine==nil{fail(w,503,"external_engine_disabled");return false}
 return true
}

const externalProjectionExportLimit=2<<20
type exportedMessage struct{Role string `json:"role"`;Text string `json:"text"`}
type projectionExport struct{
 Format string `json:"format"`
 ConversationID string `json:"conversation_id"`
 Engine agentengine.EngineID `json:"engine"`
 ObservedStatus agentengine.Status `json:"observed_status"`
 Coverage string `json:"coverage"`
 Messages []exportedMessage `json:"messages"`
}

// Export is an explicit authorized download of the same bounded, lossy
// display projection, never a canonical session backup. It does not freeze,
// delete, import, clone or resume a session. Active runs are not interrupted.
// Strip IDs, cursor, tool states, pending interaction data and child lineage.
func(a *API)exportProjection(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,engine agentengine.Engine){
 if r.URL.RawQuery!=""||r.URL.ForceQuery{fail(w,400,"invalid_request");return}
 snap,e:=engine.Snapshot(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}
 out:=projectionExport{Format:"taskdeck.external.projection.v1",ConversationID:id,Engine:binding.Ref.Engine,ObservedStatus:snap.Status,Coverage:"bounded_text_projection_not_canonical_history",Messages:[]exportedMessage{}}
 // Do not let a synthetic adapter turn an observation into an unbounded
 // memory allocation. No silently truncated export is described as complete.
 total:=0
 if len(snap.Messages)>8192{engineFailure(w,agentengine.ErrUnsupported);return}
 for _,m:=range snap.Messages{
  if m.Kind!="text"||(m.Role!="user"&&m.Role!="assistant"){continue}
  if !utf8.ValidString(m.Text)||len(m.Text)>externalProjectionExportLimit-total{engineFailure(w,agentengine.ErrUnsupported);return}
  total+=len(m.Text)
  out.Messages=append(out.Messages,exportedMessage{Role:m.Role,Text:m.Text})
 }
 raw,e:=json.Marshal(out)
 if e!=nil||len(raw)>externalProjectionExportLimit{engineFailure(w,agentengine.ErrUnsupported);return}
 if !a.liveObservation(w,r,id,scope,binding){return}
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Disposition","attachment; filename=\""+id+"-projection.json\"")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.WriteHeader(200)
 _,_=w.Write(raw)
}
