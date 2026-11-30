package server

import (
 "encoding/json"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Exact ledger binding and independent History proof, not model-visible
// JSON or a registry lifecycle claim alone. A missing/retired archive or
// archived conversation ledger suppresses the optional candidate; ordinary
// revision/native planning remains authoritative.
func(s *Server) agentVerifyStalePredecessor(owner,sessionID string,parent *uce.StoredProposal)(string,bool){
 if parent==nil||parent.ValidateIdentity()!=nil||!parent.Terminal||!parent.EvidenceVerified||
  parent.Status!="PREFLIGHT_FAIL"||parent.MutationState!="UNCHANGED"||parent.NativeRunID==""||
  !ucePostDigest(parent.PackageDigest)||!ucePostDigest(parent.NormalizedArgumentsSHA){return "",false}
 store,err:=s.agentChatStore();if err!=nil{return "",false}
 x,err:=store.Get(sessionID,owner);if err!=nil||x.Workspace!=s.agentOwnerWorkspace(){return "",false}
 var call agentchat.ToolCallRecord
 matches:=0
 for _,v:=range x.ToolCalls{
  if v.CallID==parent.InvocationID{call=v;matches++}
 }
 if matches!=1||!stalePredecessorLedgerMatches(call,parent){return "",false}
 // Reuse the exact History selector; its unique run, project, package and
 // native result checks are required. Never use latest-match recovery.
 candidate:=call;candidate.Status="running"
 status,raw,run,found:=s.agentFinalResultFromHistory(candidate)
 if !found||status!="error"||run!=parent.NativeRunID||!stalePredecessorReceiptMatches(raw,parent){return "",false}
 return agentchat.ProviderPayloadDigest([]byte(raw)),true
}
func stalePredecessorLedgerMatches(call agentchat.ToolCallRecord,parent *uce.StoredProposal)bool{
 return parent!=nil&&call.CallID==parent.InvocationID&&call.Name=="taskdeck_submit_patch"&&
  call.Status=="error"&&!call.TextFallback&&call.PackageSHA256==parent.PackageDigest&&
  call.RunID==parent.NativeRunID&&call.ArgumentsSHA256==parent.NormalizedArgumentsSHA&&
  call.QueuePath!=""&&call.PackageSize>0
}
func stalePredecessorReceiptMatches(raw string,parent *uce.StoredProposal)bool{
 if parent==nil{return false}
 var r struct{
  Source string `json:"source"`
  Status string `json:"status"`
  RunID string `json:"run_id"`
  Mutation string `json:"mutation_state"`
  Unchanged *bool `json:"project_unchanged"`
 }
 return json.Unmarshal([]byte(raw),&r)==nil&&r.Source=="native_patch_history"&&
  r.Status=="PREFLIGHT_FAIL"&&r.Status==parent.Status&&r.RunID==parent.NativeRunID&&
  r.Mutation=="UNCHANGED"&&r.Mutation==parent.MutationState&&r.Unchanged!=nil&&*r.Unchanged
}
