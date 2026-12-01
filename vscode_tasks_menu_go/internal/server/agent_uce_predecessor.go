package server

import (
 "encoding/json"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func ucePredecessorDenied(p *uce.StoredProposal)error{
 ref:=""
 if p!=nil{ref=p.ID}
 return &uce.UCError{Code:uce.CodePredecessor,Op:ref,Msg:"exact unchanged retired predecessor required"}
}

// A registry status is a cache, not authority. Resolve the exact current
// ledger/immutable archived call and native History plus retirement archive
// through the existing native resolver. No repair command or queue mutation.
func(s *Server) agentVerifiedUCEPredecessor(owner,sessionID,projectID string,p *uce.StoredProposal)(*uce.StoredProposal,string,error){
 deny:=ucePredecessorDenied(p)
 if p==nil||p.ValidateIdentity()!=nil||!ucePostDigest(p.PackageDigest)||!ucePostDigest(p.NormalizedArgumentsSHA){return nil,"",deny}
 store,err:=s.agentChatStore();if err!=nil{return nil,"",deny}
 x,err:=store.Get(sessionID,owner)
 if err!=nil||x.Archived||x.ProjectID!=projectID||x.Workspace!=s.agentOwnerWorkspace(){return nil,"",deny}
 call,ok:=agentFindUCEReceiptCall(store,x,p.InvocationID)
 if !ok||!ucePredecessorCallMatches(call,p)||s.agentNativePatchActive(call){return nil,"",deny}
 evidence:=s.agentObserveBoundNativeFailure(call,projectID)
 if !ucePredecessorEvidenceMatches(evidence,call,p){return nil,"",deny}
 // Do not write a stronger lifecycle to the registry based on feedback.
 // Use a detached projection for this admission only.
 verified:=*p
 verified.Terminal=true
 verified.EvidenceVerified=true
 verified.NativeRunID=call.RunID
 verified.Status=evidence.NativeStatus
 verified.MutationState=evidence.MutationState
 verified.Predecessor=uce.OutcomeRetired
 raw,err:=json.Marshal(evidence);if err!=nil{return nil,"",deny}
 return &verified,agentchat.ProviderPayloadDigest(raw),nil
}
func ucePredecessorCallMatches(call agentchat.ToolCallRecord,p *uce.StoredProposal)bool{
 return p!=nil&&call.CallID!=""&&call.CallID==p.InvocationID&&call.Name=="taskdeck_submit_patch"&&
  call.Status=="error"&&!call.TextFallback&&call.RunID!=""&&call.QueuePath!=""&&call.PackageSize>0&&
  call.PackageSHA256==p.PackageDigest&&call.ArgumentsSHA256==p.NormalizedArgumentsSHA&&
  call.FeedbackSent&&call.FeedbackStatus=="acknowledged"&&
  (p.NativeRunID==""||p.NativeRunID==call.RunID)
}
func ucePredecessorEvidenceMatches(e agentFailureEvidence,call agentchat.ToolCallRecord,p *uce.StoredProposal)bool{
 if p==nil||e.CallID!=call.CallID||e.RunID!=call.RunID||e.PackageSHA256!=call.PackageSHA256||
  e.ReceiptSHA256!=agentchat.ProviderPayloadDigest([]byte(call.Result))||
  (e.Integrity!="native_history_sha_bound"&&e.Integrity!="native_history_and_handoff_sha_bound")||
  e.Availability=="handoff_integrity_or_limit_refused"||
  (e.NativeStatus!="PREFLIGHT_FAIL"&&e.NativeStatus!="FAIL")||e.MutationState!="UNCHANGED"||
  e.Predecessor!="retired"||
  (e.PredecessorSource!="durable_native_retirement_and_archive"&&e.PredecessorSource!="native_registry_and_archive"){return false}
 // Missing cached projection can be repaired in memory, but contradictory
 // final status or positive mutation cannot be silently replaced.
 if p.Terminal&&(p.Status!=e.NativeStatus||
  (p.MutationState!=""&&p.MutationState!="UNKNOWN"&&p.MutationState!=e.MutationState)){return false}
 return true
}
