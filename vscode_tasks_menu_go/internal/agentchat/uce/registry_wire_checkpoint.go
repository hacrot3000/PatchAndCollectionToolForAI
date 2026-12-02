package uce

import (
 "encoding/json"
 "errors"
)

// One successful transport observation batch, stored inside the same private
// registry transaction as the pending bindings. Not a native receipt, ACK,
// or execution instruction. Only the trusted successful-response observer
// calls RecordSuccessfulWireDelivery. No pre-egress staging.
type wireDeliveryCheckpoint struct {
 Scope RegistryScope `json:"scope"`
 ExecutionAttemptID string `json:"execution_attempt_id"`
 Evidence []DeliveryEvidence `json:"evidence"`
 SHA256 string `json:"sha256"`
}

func wireCheckpointDigest(c wireDeliveryCheckpoint)string{
 c.SHA256=""
 raw,e:=json.Marshal(c);if e!=nil{return ""}
 return digestBytes(raw)
}
func(c *wireDeliveryCheckpoint) valid()bool{
 if c==nil||c.Scope.Owner==""||c.Scope.SessionID==""||c.Scope.Workspace==""||
  c.Scope.ProjectID==""||c.Scope.Contract!=ContractVersion||c.ExecutionAttemptID==""||len(c.ExecutionAttemptID)>256||
  len(c.Evidence)==0||len(c.Evidence)>MaxWireDeliveryReceipts||!validDigest(c.SHA256)||c.SHA256!=wireCheckpointDigest(*c){return false}
 first:=c.Evidence[0]
 for _,e:=range c.Evidence{
  if !e.valid()||e.RunID!=first.RunID||e.Attempt!=first.Attempt||e.PayloadSHA256!=first.PayloadSHA256{return false}
 }
 return true
}

// A successful complete transport may precede durable run publication or
// provider ACK. Historical delivery requires only exact response evidence;
// it conveys neither of those lifecycle transitions. Persist the checkpoint
// before promotion. A process exit between the writes is recoverable by
// the next registry transaction, without contacting the provider.
func(r *Registry) RecordSuccessfulWireDelivery(scope RegistryScope,executionAttemptID string,evidence []DeliveryEvidence)error{
 if len(evidence)==0{return nil}
 c:=&wireDeliveryCheckpoint{Scope:scope,ExecutionAttemptID:executionAttemptID,Evidence:append([]DeliveryEvidence(nil),evidence...)}
 c.SHA256=wireCheckpointDigest(*c)
 if !c.valid(){return errors.New("invalid UCE successful wire checkpoint")}
 done,err:=r.begin();if err!=nil{return err};defer done()
 r.pendingDelivery=c
 if err=r.saveLocked();err!=nil{r.pendingDelivery=nil;return err}
 return r.recoverWireDeliveryLocked()
}

// Called only with the registry transaction held. The second atomic metadata
// replacement commits delivery and retires the checkpoint together. Invalid
// evidence is discarded, never interpreted as delivery. If persistence fails,
// the caller fails closed and the next transaction reloads the durable state.
func(r *Registry) recoverWireDeliveryLocked()error{
 c:=r.pendingDelivery
 if c==nil{return nil}
 if c.valid(){r.confirmHistoricalDeliveryLocked(c.Scope,c.Evidence)}
 r.pendingDelivery=nil
 return r.saveLocked()
}
