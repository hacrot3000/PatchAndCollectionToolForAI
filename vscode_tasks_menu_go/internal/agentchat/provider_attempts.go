package agentchat

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "time"
)

// ProviderAttempt is a DURABLE, private correlation hint for ONE outbound
// HTTP attempt. It is written BEFORE network I/O and therefore NEVER proves
// the provider received, processed or acknowledged a request. It does not
// authorize restarting or replaying SENDING/UNKNOWN.
type ProviderAttempt struct {
 Attempt uint64 `json:"attempt"`
 ClientRequestID string `json:"client_request_id"`
 PayloadSHA256 string `json:"payload_sha256"`
 HeaderConfigured bool `json:"header_configured"`
 RecordedAt time.Time `json:"recorded_at"`
 RetryMode RetryMode `json:"retry_mode,omitempty"`
 PayloadBytes int `json:"payload_bytes,omitempty"`
 EstimatedInputTokens int `json:"estimated_input_tokens,omitempty"`
 OutputBudget int `json:"output_budget,omitempty"`
 RecoveryGeneration int `json:"recovery_generation,omitempty"`
 Outcome ProviderAttemptOutcome `json:"outcome,omitempty"`
 HTTPStatus int `json:"http_status,omitempty"`
 // True only for a returned, non-ambiguous HTTP rejection.
 DefiniteRejection bool `json:"definite_rejection,omitempty"`
}
type ProviderAttemptAudit struct {
 RunID string `json:"run_id"`
 Total uint64 `json:"total"`
 Truncated bool `json:"truncated"`
 Attempts []ProviderAttempt `json:"attempts"`
 UCEProjection *UCEWireProjection `json:"uce_projection,omitempty"` // verified current request only; not native authority
}
type providerAttemptSidecar struct {
 Version int `json:"version"`
 RunID string `json:"run_id"`
 Total uint64 `json:"total"`
 SHA256 string `json:"sha256"`
 Attempts []ProviderAttempt `json:"attempts"`
 UCEProjection *UCEWireProjection `json:"uce_projection,omitempty"`
}
const maxProviderAttemptRecords=128
// Keep the original audit budget independent of the bounded latest-wire
// projection. 128 receipts with 256-byte call IDs (up to six JSON bytes
// per input byte), two 64-byte digests and framing fit within 256 KiB.
// A long retry history must not silently evict its latest native proof.
const maxProviderAttemptAuditBytes=64<<10
const maxProviderAttemptProjectionBytes=256<<10
const maxProviderAttemptSidecarBytes=maxProviderAttemptAuditBytes+maxProviderAttemptProjectionBytes

func (s *Store) providerAttemptsPath(id string)string{
 return filepath.Join(s.dir,id+".provider-attempts.json")
}
func providerAttemptClientID(sessionID,runID string,attempt uint64,payloadDigest string)string{
 h:=sha256.Sum256([]byte(sessionID+"\x00"+runID+"\x00"+strconv.FormatUint(attempt,10)+"\x00"+payloadDigest))
 return "td-"+hex.EncodeToString(h[:])
}
func providerAttemptDigest(items []ProviderAttempt)(string,error){
 raw,err:=json.Marshal(items)
 if err!=nil{return "",err}
 d:=sha256.Sum256(raw)
 return hex.EncodeToString(d[:]),nil
}

// readProviderAttemptsLocked verifies integrity and 0600 file ownership
// while the Store's owner/project-scoped journal lock is already held.
func (s *Store) readProviderAttemptsLocked(id string)(providerAttemptSidecar,error){
 path:=s.providerAttemptsPath(id)
 fi,err:=os.Lstat(path)
 if err!=nil{return providerAttemptSidecar{},err}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||
  fi.Size()<2||fi.Size()>maxProviderAttemptSidecarBytes{
  return providerAttemptSidecar{},ErrInvalidSession
 }
 raw,err:=os.ReadFile(path)
 if err!=nil{return providerAttemptSidecar{},err}
 var rec providerAttemptSidecar
 if json.Unmarshal(raw,&rec)!=nil||rec.Version!=1||rec.RunID==""||
  rec.Total==0||len(rec.Attempts)==0||len(rec.Attempts)>maxProviderAttemptRecords||
  uint64(len(rec.Attempts))>rec.Total{return providerAttemptSidecar{},ErrInvalidSession}
 digest,err:=providerAttemptDigest(rec.Attempts)
 if err!=nil||digest!=rec.SHA256{return providerAttemptSidecar{},ErrInvalidSession}
 for i,a:=range rec.Attempts{
  if a.Attempt==0||a.Attempt>rec.Total||a.RecordedAt.IsZero()||
   len(a.PayloadSHA256)!=64||!validProviderAttemptTelemetry(a)||
   a.ClientRequestID!=providerAttemptClientID(id,rec.RunID,a.Attempt,a.PayloadSHA256)||
   (i>0&&rec.Attempts[i-1].Attempt+1!=a.Attempt){
   return providerAttemptSidecar{},ErrInvalidSession
  }
 }
 if rec.Attempts[len(rec.Attempts)-1].Attempt!=rec.Total{
  return providerAttemptSidecar{},ErrInvalidSession
 }
 // Projection is optional derived metadata. A malformed projection can never
 // block otherwise valid transport audit, nor confer coverage.
 if !validUCEWireProjection(rec.UCEProjection,rec.RunID,rec.Attempts[len(rec.Attempts)-1]){rec.UCEProjection=nil}
 if rec.UCEProjection!=nil{
  b,e:=json.Marshal(rec.UCEProjection)
  if e!=nil||len(b)>maxProviderAttemptProjectionBytes{rec.UCEProjection=nil}
 }
 audit:=rec
 audit.UCEProjection=nil
 b,e:=json.Marshal(audit)
 if e!=nil||len(b)>maxProviderAttemptAuditBytes{return providerAttemptSidecar{},ErrInvalidSession}
 return rec,nil
}

// RecordProviderAttempt fences the current canonical SENDING run and writes a
// synced, atomically replaced sidecar before ONE provider network attempt.
// Separate retry attempts get DISTINCT IDs; no successful network delivery
// may be inferred from this pre-send record. The ledger is bounded to the
// latest 128 attempts, with an explicit truncated flag for unlimited retry.
func (s *Store) RecordProviderAttempt(
 id,owner,runID string,attempt uint64,payload []byte,headerSent bool,policy ...ProviderAttemptPolicy,
)(string,error){
 if len(policy)>1{return "",ErrInvalidSession}
 if !validID(id)||runID==""||attempt==0||attempt>1000000000||
  len(payload)==0||len(payload)>maxProviderRunPayload{
  return "",ErrInvalidSession
 }
 var clientID string
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil||x.ProviderRun.Phase!="sending"||
   x.ProviderRun.ID!=runID||x.Status!="requesting_ai"{
   return ErrInvalidSession
  }
  // This locked journal read is the per-attempt admission boundary. A
  // revoked automatic feedback grant must win before a later retry is recorded
  // and sent. Explicit owner requests do not carry this marker.
  if x.ProviderRun.FeedbackAutoResume && !FeedbackAutoResumeAllowed(x){
   return ErrCollectionReplanRevoked
  }
  // Attempt 1 MUST match the exact request bytes that the canonical
  // PREPARED journal staged before the irreversible SENDING boundary.
  // Retries may use a different output cap but remain a new attempt ID.
  if attempt==1&&ProviderPayloadDigest(payload)!=x.ProviderRun.PayloadSHA256{
   return ErrInvalidSession
  }
  var record providerAttemptSidecar
  old,e:=s.readProviderAttemptsLocked(id)
  if e==nil&&old.RunID==runID{
   record=old
  }else if e!=nil&&!os.IsNotExist(e){
   // Damaged evidence is never silently overwritten. Recovery needs an
   // owner review, not an automatic request replay with lost attempt IDs.
   return e
  }
  if record.RunID==""{
   record=providerAttemptSidecar{Version:1,RunID:runID}
  }
  if record.Total+1!=attempt{return ErrStaleRevision}
  digest:=ProviderPayloadDigest(payload)
  clientID=providerAttemptClientID(id,runID,attempt,digest)
  item:=ProviderAttempt{
   Attempt:attempt,ClientRequestID:clientID,PayloadSHA256:digest,
   HeaderConfigured:headerSent,RecordedAt:time.Now().UTC(),
  }
  if len(policy)==1{
   item.RetryMode=policy[0].Mode
   item.RecoveryGeneration=policy[0].RecoveryGeneration
   item.PayloadBytes=len(payload)
   item.EstimatedInputTokens=(len(payload)+1)/2+4
   var wire struct{Output int `json:"max_output_tokens"`}
   if json.Unmarshal(payload,&wire)==nil&&wire.Output>0&&wire.Output<=1000000{item.OutputBudget=wire.Output}
   if !validProviderAttemptTelemetry(item){return ErrInvalidSession}
  }
  record.Attempts=append(record.Attempts,item)
  if len(record.Attempts)>maxProviderAttemptRecords{
   record.Attempts=append([]ProviderAttempt(nil),
    record.Attempts[len(record.Attempts)-maxProviderAttemptRecords:]...)
  }
  record.Total=attempt
  // Project only exact canonical native outputs physically present in this
  // attempt. Retry/compaction creates a fresh projection; never carry it by
  // provider or conversation ID alone. This is attempted, not delivered.
  proofSession:=x
  if (x.HistoryArchiveParts>0||x.PatchArchiveParts>0)&&uceWireNeedsArchive(x.History,payload){
   // Same verified ordered reconstruction used by full-context request
   // building. Do not bring archived ToolCalls into the execution ledger.
   proofSession,_,_,_=s.restoreOrderedHistoryLocked(x,x,true)
  }
  record.UCEProjection=buildUCEWireProjection(proofSession,runID,attempt,digest,payload)
  return s.writeProviderAttemptsLocked(id,record)
 })
 if err!=nil{return "",fmt.Errorf("cannot durably record provider attempt: %w",err)}
 return clientID,nil
}

// SuccessfulUCEAttemptProjection is used synchronously after the live
// provider call returned successfully and its exact outcome was persisted.
// It exposes historical delivery candidates only, never response ACK,
// active context retention, or permission to replay. The ordinary audit
// API still requires the acknowledged/completed canonical response phase.
func(s *Store) SuccessfulUCEAttemptProjection(id,owner,runID string,attempt uint64,digest string)(*UCEWireProjection,error){
 if !validID(id)||runID==""||attempt==0||!validGuardDigest(digest){return nil,ErrInvalidSession}
 var projection *UCEWireProjection
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil||x.ProviderRun.ID!=runID||x.ProviderRun.Phase!="sending"||x.Status!="requesting_ai"{return ErrInvalidSession}
  record,e:=s.readProviderAttemptsLocked(id);if e!=nil{return e}
  if record.RunID!=runID||record.Total!=attempt{return ErrStaleRevision}
  last:=record.Attempts[len(record.Attempts)-1]
  if last.PayloadSHA256!=digest||last.Outcome!=AttemptResponse{return ErrInvalidSession}
  projection=record.UCEProjection
  return nil
 })
 return projection,err
}

// ProviderAttempts is read-only and owner/project scoped. A legacy run
// without an audit sidecar returns nil; a corrupt existing audit fails closed.
func (s *Store) ProviderAttempts(id,owner string)(*ProviderAttemptAudit,error){
 if !validID(id){return nil,ErrNotFound}
 var result *ProviderAttemptAudit
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil{return nil}
  record,e:=s.readProviderAttemptsLocked(id)
  if os.IsNotExist(e){return nil}
  if e!=nil{return e}
  if record.RunID!=x.ProviderRun.ID{return nil}
  result=&ProviderAttemptAudit{RunID:record.RunID,Total:record.Total,
   Truncated:record.Total>uint64(len(record.Attempts)),
   Attempts:append([]ProviderAttempt(nil),record.Attempts...),
  }
  // A pre-egress record, timeout or uncommitted response is not active
  // evidence. Stateful remote history is deliberately not inferred.
  if (x.ProviderRun.Phase=="acknowledged"||x.ProviderRun.Phase=="completed")&&record.Attempts[len(record.Attempts)-1].Outcome==AttemptResponse{
   result.UCEProjection=record.UCEProjection
  }
  return nil
 })
 return result,err
}


func(s *Store) writeProviderAttemptsLocked(id string,record providerAttemptSidecar)error{
  var e error
  record.SHA256,e=providerAttemptDigest(record.Attempts)
  if e!=nil{return e}
  audit:=record
  audit.UCEProjection=nil
  auditData,e:=json.Marshal(audit);if e!=nil{return e}
  if len(auditData)>maxProviderAttemptAuditBytes{return errors.New("provider attempt audit exceeds private limit")}
  if record.UCEProjection!=nil{
   projectionData,err:=json.Marshal(record.UCEProjection)
   if err!=nil||len(projectionData)>maxProviderAttemptProjectionBytes||
    !validUCEWireProjection(record.UCEProjection,record.RunID,record.Attempts[len(record.Attempts)-1]){
    record.UCEProjection=nil
   }
  }
  data,e:=json.Marshal(record);if e!=nil{return e}
  if len(data)>maxProviderAttemptSidecarBytes{
   return errors.New("provider attempt audit exceeds private limit")
  }
  tmp,e:=os.CreateTemp(s.dir,".agent-provider-attempt-*")
  if e!=nil{return e}
  defer os.Remove(tmp.Name())
  if e=tmp.Chmod(0600);e!=nil{tmp.Close();return e}
  if _,e=tmp.Write(data);e!=nil{tmp.Close();return e}
  if e=tmp.Sync();e!=nil{tmp.Close();return e}
  if e=tmp.Close();e!=nil{return e}
  if e=os.Rename(tmp.Name(),s.providerAttemptsPath(id));e!=nil{return e}
  // Block the next network attempt if its support correlation filename
  // cannot be made durable. A recorded attempt is still NEVER delivery proof.
  return s.syncDirectory()
}
