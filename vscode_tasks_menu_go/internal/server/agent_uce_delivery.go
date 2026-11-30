package server

import (
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Transport success proves historical delivery of exact bytes, not durable
// response ACK or remote context retention. Keep this diagnostic bookkeeping
// outside provider error/retry authority. Missing proof never widens scope.
func(s *Server) agentRecordUCEWireDelivery(owner,sessionID string,p *agentchat.UCEWireProjection){
 if p==nil||!agentUCEToolEnabled(){return}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID);if err!=nil{return}
 rows:=make([]uce.DeliveryEvidence,0,len(p.Receipts))
 for _,v:=range p.Receipts{
  rows=append(rows,uce.DeliveryEvidence{
   ObservationBinding:uce.ObservationBinding{ObservationSHA256:v.ObservationSHA256,CatalogSHA256:v.CatalogSHA256},
   RunID:p.RunID,Attempt:p.Attempt,PayloadSHA256:p.PayloadSHA256,At:time.Now().UTC(),
  })
 }
 _,_ = reg.ConfirmHistoricalDelivery(scope,rows)
}
