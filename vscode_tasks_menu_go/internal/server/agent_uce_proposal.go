package server

import (
	"fmt"
	"encoding/json"
	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/patchtool"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func (s *Server) agentExpandUCEProposal(owner, sessionID string, proposal *uce.Proposal) (*uce.Proposal, error) {
	if proposal == nil || proposal.Revision == nil {
		return proposal, nil
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	stored, err := reg.LoadProposal(scope, *proposal.Revision)
	if err != nil {
		return nil, err
	}
	next, err := uce.Revise(stored, proposal, stored.ID)
	if err != nil {
		return nil, err
	}
	return next, nil
}

func (s *Server) agentPersistUCEProposal(owner, sessionID string, proposal *uce.Proposal, packageDigest string) (string, error) {
	if proposal == nil {
		return "", fmt.Errorf("missing proposal")
	}
	stored, err := uce.StoreProposal(proposal, packageDigest, "")
	if err != nil {
		return "", err
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", err
	}
	if _, err = reg.RegisterProposal(scope, stored, true); err != nil {
		return "", err
	}
	// Registry protects the full dependency closure through the P pin.
	// Independent F/Q/H pins would leak after terminal receipt.
	return stored.ID, nil
}


// Best-effort registry maintenance after a durable acknowledgement. Failure
// here must not turn a completed provider response into a retry or re-open
// the native execution. Only a native proof bound to the exact archive is
// eligible; generic PASS, unknown result or a model statement is not.
func(s *Server) agentReleaseAcknowledgedUCE(owner,sessionID string,call agentchat.ToolCallRecord){
 if !agentUCEToolEnabled()||call.Status!="done"||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"||call.RunID==""{return}
 var result struct{
  Status string `json:"status"`
  RunID string `json:"run_id"`
  Name string `json:"name"`
  RC *int `json:"rc"`
  Verified bool `json:"uce_post_state_verified"`
  Proof *ucePostState `json:"uce_post_state"`
 }
 if json.Unmarshal([]byte(call.Result),&result)!=nil||result.Status!="PASS"||result.RunID!=call.RunID||result.RC==nil||*result.RC!=0{return}
 if !result.Verified||result.Proof==nil{
  // History may have arrived after the live protocol finalization. The
  // durable ACK is for the original result; only local retention is repaired.
  candidate:=call;candidate.Status="running"
  status,raw,runID,found:=s.agentFinalResultFromHistory(candidate)
  if !found||status!="done"||runID!=call.RunID{return}
  if json.Unmarshal([]byte(raw),&result)!=nil||result.Status!="PASS"||result.RunID!=call.RunID||!result.Verified||result.Proof==nil||result.RC==nil||*result.RC!=0{return}
 }
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{return}
 pkg,ok:=s.readUCEPostPackage(call,identity);if !ok{return}
 // The committed result already passed native History verification. Recheck
 // every declared target against the package before releasing retention.
 proof:=uceNativeResult{Format:"python-patch-tool-patch-result",Version:1,PatchFile:result.Name,SHA256:call.PackageSHA256,Status:result.Status,Stage:"complete",RC:result.RC,PostState:result.Proof}
 if _,ok=verifyUCEPostState(proof,call,pkg);!ok{return}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID);if err!=nil{return}
 _ = reg.ReleaseSuccessfulProposal(scope,call.PackageSHA256,call.RunID,agentchat.ProviderPayloadDigest([]byte(call.Result)))
}


// Bounded repair from an already committed ledger, including recently
// archived receipts. No provider/native replay or status mutation. Reuse
// the exact project/worktree scope of this execution server; never guess
// a foreign run's workspace. Older archives remain available for review.
func(s *Server) agentRecoverUCEPins(store *agentchat.Store,x agentchat.Session){
 if !agentUCEToolEnabled()||store==nil{return}
 reg,scope,err:=s.agentUCERegistry(x.Owner,x.ID);if err!=nil||scope.ProjectID!=x.ProjectID{return}
 pending,err:=reg.PendingProposalPackages(scope);if err!=nil||len(pending)==0{return}
 checked:=0
 visit:=func(call agentchat.ToolCallRecord){
  if checked>=16||!pending[call.PackageSHA256]||call.Status!="done"||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"{return}
  checked++
  s.agentReleaseAcknowledgedUCE(x.Owner,x.ID,call)
 }
 for i:=len(x.ToolCalls)-1;i>=0&&checked<16;i--{visit(x.ToolCalls[i])}
 for part,n:=x.PatchArchiveParts,0;part>0&&n<4&&checked<16;part,n=part-1,n+1{
  entries,e:=store.ArchivedPatchHistory(x.ID,x.Owner,part);if e!=nil{break}
  for i:=len(entries)-1;i>=0&&checked<16;i--{visit(entries[i].Call)}
 }
}
