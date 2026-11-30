package agentchat

import (
 "strings"
 "os"
)

// ProviderSelection is the owner's durable choice for future request admission.
// It is not the binding of the current HTTP attempt and contains no secret.
type ProviderSelection struct {
 Revision uint64 `json:"revision"`
 ProviderID string `json:"provider_id"`
 ModelID string `json:"model_id"`
 ReasoningEffort string `json:"reasoning_effort"`
 ConfigVersion string `json:"config_version"`
 CredentialFingerprint string `json:"credential_fingerprint"`
}

// Retain bounded audit evidence for the superseded request. Its phase is
// not changed to ACK; this is correlation, not delivery proof.
type ProviderSelectionCheckpoint struct {
 Previous ProviderRun `json:"previous"`
 NextRunID string `json:"next_run_id"`
 SelectionRevision uint64 `json:"selection_revision"`
 Attempts *ProviderAttemptAudit `json:"attempts,omitempty"`
}
const maxProviderSelectionCheckpoints=4

func(s *Store) retainProviderSelectionCheckpoint(next *Session,old Session)error{
 checkpoint:=ProviderSelectionCheckpoint{Previous:*old.ProviderRun,NextRunID:next.ProviderRun.ID,SelectionRevision:old.NextSelection.Revision}
 a,e:=s.readProviderAttemptsLocked(old.ID)
 if e!=nil&&!os.IsNotExist(e){return e}
 if e==nil&&a.RunID==old.ProviderRun.ID{
  checkpoint.Attempts=&ProviderAttemptAudit{RunID:a.RunID,Total:a.Total,Truncated:a.Total>uint64(len(a.Attempts)),Attempts:append([]ProviderAttempt(nil),a.Attempts...)}
 }
 next.ProviderSelectionHistory=append(append([]ProviderSelectionCheckpoint(nil),old.ProviderSelectionHistory...),checkpoint)
 if len(next.ProviderSelectionHistory)>maxProviderSelectionCheckpoints{
  next.ProviderSelectionHistory=append([]ProviderSelectionCheckpoint(nil),next.ProviderSelectionHistory[len(next.ProviderSelectionHistory)-maxProviderSelectionCheckpoints:]...)
 }
 return nil
}

func validProviderSelection(v *ProviderSelection) bool {
 if v==nil{return true}
 return v.Revision>0 && v.ProviderID!="" && v.ModelID!="" &&
  len(v.ProviderID)<=128 && len(v.ModelID)<=128 && len(v.ReasoningEffort)<=32 &&
  !strings.ContainsAny(v.ProviderID+v.ModelID+v.ReasoningEffort,"\x00\r\n") &&
  v.ConfigVersion!="" && len(v.ConfigVersion)<=128 &&
  validSHA256(v.CredentialFingerprint)
}

// UpdateProviderSelection uses the metadata lock, not the active turn lease.
// An in-flight provider response can still commit using its original CAS.
func(s *Store) UpdateProviderSelection(id,owner,workspace string,observedRevision uint64,v ProviderSelection)(Session,error){
 var saved Session
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||x.Workspace!=workspace||!s.matchesProject(x){return ErrNotFound}
  if observedRevision==0||observedRevision>x.Revision{return ErrStaleRevision}
  if x.Archived||x.AutomationRevision==^uint64(0){return ErrInvalidSession}
  x.AutomationRevision++
  v.Revision=x.AutomationRevision
  if !validProviderSelection(&v){return ErrInvalidSession}
  x.NextSelection=&v
  if e=validateSession(x);e!=nil{return e}
  if e=s.writeSessionMetadataLocked(x);e!=nil{return e}
  saved=x
  return nil
 })
 return saved,err
}

// AdmitSelectedProviderRequest commits a NEW prepared request under the exact
// owner selection. Callers hold the active turn lease, validate configuration
// and credentials, and construct a canonical stateless request. A live retry
// caller must first observe the failure; startup UNKNOWN is never admitted here.
func(s *Store) AdmitSelectedProviderRequest(x Session,expectedRevision,selectionRevision uint64)(Session,error){
 var saved Session
 err:=s.withLock(func()error{
  current,e:=s.readLocked(x.ID);if e!=nil{return e}
  if current.NextSelection==nil||current.NextSelection.Revision!=selectionRevision{return ErrStaleRevision}
  saved,e=s.saveSessionWithAdmissionLocked(x,expectedRevision,"",nil,"",true)
  return e
 })
 return saved,err
}

func validSelectedProviderAdmission(old,next Session)bool{
 v,b,r:=old.NextSelection,next.TurnBinding,next.ProviderRun
 if v==nil||old.Archived||next.Archived||old.Owner!=next.Owner||
  old.Owner!="local"||next.Status!="requesting_ai"||
  b==nil||r==nil||r.Phase!="prepared"||!ValidTurnBinding(b)||
  next.ProviderID!=v.ProviderID||next.ModelID!=v.ModelID||
  next.ReasoningEffort!=v.ReasoningEffort||
  b.ProviderID!=v.ProviderID||b.ModelID!=v.ModelID||
  b.ProviderConfigVersion!=v.ConfigVersion||b.CredentialFingerprint!=v.CredentialFingerprint||
  b.ContextMode!=Stateless||b.TurnID!=r.ID||b.AttemptID!=r.ID||b.PayloadDigest!=r.PayloadSHA256||
  next.PreviousResponseID!=""||next.ConversationID!=""||old.ProviderRun==nil||
  old.ProviderRun.ID==r.ID||old.ProviderRun.Kind!=r.Kind||old.ProviderRun.CallID!=r.CallID{return false}
 switch old.ProviderRun.Phase{
 case "sending","acknowledged","completed":
  return true
 default:return false
 }
}
