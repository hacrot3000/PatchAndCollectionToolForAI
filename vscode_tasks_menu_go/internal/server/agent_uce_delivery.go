package server

import (
 "time"
 "strconv"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Transport success proves historical delivery of exact bytes, not durable
// response ACK or remote context retention. Keep this diagnostic bookkeeping
// outside provider error/retry authority. Missing proof never widens scope.
func(s *Server) agentRecordUCEWireDelivery(owner,sessionID string,p *agentchat.UCEWireProjection){
 if p==nil||!agentUCEToolEnabled(){return}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID)
 if err!=nil{
  s.recordAgentDebugEvent(owner,sessionID,"","uce_coverage","wire.confirm_failed","UCE_DELIVERY_REGISTRY_UNAVAILABLE","Exact successful provider response observed; local UCE registry unavailable; no authority granted or request replayed")
  return
 }
 rows:=uceWireDeliveryRows(p)
 if _,err=reg.ConfirmHistoricalDelivery(scope,rows);err!=nil{
  s.recordAgentDebugEvent(owner,sessionID,"","uce_coverage","wire.confirm_failed","UCE_DELIVERY_CONFIRM_FAILED","Exact successful provider response observed; UCE delivery bookkeeping failed; no authority granted or request replayed")
 }
}

func uceWireDeliveryRows(p *agentchat.UCEWireProjection)[]uce.DeliveryEvidence{
 if p==nil{return nil}
 rows:=make([]uce.DeliveryEvidence,0,len(p.Receipts))
 now:=time.Now().UTC()
 for _,v:=range p.Receipts{
  rows=append(rows,uce.DeliveryEvidence{
   ObservationBinding:uce.ObservationBinding{ObservationSHA256:v.ObservationSHA256,CatalogSHA256:v.CatalogSHA256},
   RunID:p.RunID,Attempt:p.Attempt,PayloadSHA256:p.PayloadSHA256,At:now,
  })
 }
 return rows
}

// Called synchronously by the successful-response observer, not a stream
// delta callback. Failure is diagnostic only and cannot retry provider or
// authorize execution. The existing post-router confirmation is a fallback.
func(s *Server) agentCheckpointUCEUnifiedDelivery(owner,sessionID,projectID,executionAttemptID string,p *agentchat.UCEWireProjection){
 if p==nil||!agentUCEToolEnabled(){return}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID)
 if err!=nil||scope.ProjectID!=projectID{return}
 if err=reg.RecordSuccessfulWireDelivery(scope,executionAttemptID,uceWireDeliveryRows(p));err!=nil{
  s.recordAgentDebugEvent(owner,sessionID,"","uce_coverage","wire.checkpoint_failed","","Delivery checkpoint unavailable; no provider replay")
 }
}


// The consumer exposes only counts for an explicitly identified successful
// input, not raw content, and never supplies mutation authority. A later
// request must compute its own projection; no session-wide active cache.
func(s *Server) agentReportUCEExactInput(owner,sessionID string,p *agentchat.UCEWireProjection,stage string){
 if p==nil||!agentUCEToolEnabled(){return}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID);if err!=nil{return}
 entries,err:=reg.CoverageForWire(scope,p.RunID,p.Attempt,p.PayloadSHA256);if err!=nil{return}
 files,handles,searches:=0,0,0
 for _,e:=range entries{
  switch e.Ref.Kind{case uce.RefFile:files++;case uce.RefHandle:handles++;case uce.RefSearch:searches++}
 }
 s.recordAgentDebugEvent(owner,sessionID,"","uce_coverage","wire.exact_input",stage,
  "run="+p.RunID+" attempt="+strconv.FormatUint(p.Attempt,10)+" payload_sha256="+p.PayloadSHA256+
  " direct_files="+strconv.Itoa(files)+" handles="+strconv.Itoa(handles)+" searches="+strconv.Itoa(searches)+
  " (historical carry excluded; no remote context inference)")
}

// Legacy response journal is authoritative for completed/acknowledged
// phase; the sidecar is accepted only for that same completed run.
func(s *Server) agentReportUCECommittedLegacy(store *agentchat.Store,x agentchat.Session){
 if !agentUCEToolEnabled()||x.ProviderRun==nil||x.ProviderRun.Phase!="completed"{return}
 audit,err:=store.ProviderAttempts(x.ID,x.Owner)
 if err!=nil||audit==nil||audit.RunID!=x.ProviderRun.ID||audit.UCEProjection==nil{return}
 s.agentRecoverUCECommittedDelivery(store,x)
 s.agentReportUCEExactInput(x.Owner,x.ID,audit.UCEProjection,"legacy_committed")
}

// A crash after durable response commit but before registry bookkeeping
// must not require replay. ProviderAttempts exposes a projection only for
// an actual successful response on the same acknowledged/completed run.
// Require completed here, not merely a pre-send or received checkpoint.
// Older runs or Unified without a durable projection remain unavailable.
func(s *Server) agentRecoverUCECommittedDelivery(store *agentchat.Store,x agentchat.Session){
 if store==nil||!agentUCEToolEnabled()||x.ProviderRun==nil||x.ProviderRun.Phase!="completed"{return}
 audit,err:=store.ProviderAttempts(x.ID,x.Owner)
 if err!=nil||audit==nil||audit.RunID!=x.ProviderRun.ID||audit.UCEProjection==nil{return}
 reg,scope,err:=s.agentUCERegistry(x.Owner,x.ID)
 if err!=nil||scope.ProjectID!=x.ProjectID{return}
 _=reg // agentRecordUCEWireDelivery independently resolves the same scope.
 s.agentRecordUCEWireDelivery(x.Owner,x.ID,audit.UCEProjection)
}
