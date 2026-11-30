package server

import (
	"fmt"
	"encoding/json"
	"bletonfc/vscode_tasks_menu/internal/agentchat"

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
  RC *int `json:"rc"`
 }
 if json.Unmarshal([]byte(call.Result),&result)!=nil||result.Status!="PASS"||result.RunID!=call.RunID||result.RC==nil||*result.RC!=0{return}
 // The durable ACK remains bound to the original output. The complete
 // native proof is read from uniquely matched local History, never from
 // model-facing JSON, even when the compact summary omitted its rows.
 if _,_,ok:=s.agentReadUCEPostState(call);!ok{return}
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
