package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/identity"
)

func (s *Server) agentChatContinueFromAPI(w http.ResponseWriter,r *http.Request,id string) {
	if r.Method!=http.MethodPost { http.Error(w,"method not allowed",405); return }
	if !s.requireSharedActionPermission(w,r,identity.PermissionSettingsWrite,"agent.conversation.continue_from",id) { return }
	var req struct {
		ExpectedRevision uint64 `json:"expected_revision"`
		HistoryIndex *int `json:"history_index"`
		KeepAssistant bool `json:"keep_assistant"`
		Confirm bool `json:"confirm"`
		AllowPartialArchive bool `json:"allow_partial_archive"`
	}
	dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&req)!=nil || req.HistoryIndex==nil || !req.Confirm || req.ExpectedRevision==0 {
		http.Error(w,"invalid or unconfirmed context continuation",400);return
	}
	var extra any
	if !errors.Is(dec.Decode(&extra),io.EOF){http.Error(w,"exactly one context continuation required",400);return}
	owner:=aiPlanOwner(r)
	release,ok:=s.lockAgentTurn(owner,id)
	if !ok {http.Error(w,"conversation busy; stop or reconcile active work first",409);return}
	defer release()
	store,err:=s.agentChatStore()
	if err!=nil{http.Error(w,"session storage unavailable",500);return}
	source,err:=store.Get(id,owner)
	if err!=nil{http.Error(w,"conversation not found",404);return}
	if source.Revision!=req.ExpectedRevision{http.Error(w,"conversation changed; refresh and select the message again",409);return}
	// The local turn must have actually released its request registration.
	// UNKNOWN remote inference delivery is not a reason to reuse or replay it.
	if agentRequestActive(s.agentOwnerJournalRuntimeNamespace(),owner,id){
		http.Error(w,"provider request is still stopping; retry when local cancellation finishes",409);return
	}
	if agentDBUnconfirmedSinceOwnerMessage(source){
		http.Error(w,"database write outcome is unresolved; reconcile it first",409);return
	}
	runs,err:=s.completedAgentRuns(owner,id)
	if err!=nil{http.Error(w,"run ledger unavailable; original retained",409);return}
	for _,run:=range runs{
		switch run.Status{
		case agentrun.Completed,agentrun.Failed,agentrun.Stopped:
		default: http.Error(w,"stop or reconcile all active/interrupted runs before continuing",409);return
		}
		// A separate Run Manager transcript may not yet be present in the
		// canonical conversation. Never silently drop such earlier context.
		found:=false
		for _,item:=range source.History{if item.OriginRunID==run.Spec.RunID{found=true;break}}
		if !found{http.Error(w,"separate run history is not synchronized with this conversation; original retained",409);return}
	}
	fork,archived,err:=store.ContinueFromHistory(id,owner,req.ExpectedRevision,*req.HistoryIndex,req.KeepAssistant,agentSessionLimit,req.AllowPartialArchive)
	if errors.Is(err,agentchat.ErrNotFound){http.Error(w,"conversation not found",404);return}
	if err!=nil{http.Error(w,err.Error(),409);return}
	if archived{agentDatabaseGrants.Clear(agentDBScope(source));s.cerStandingClear(owner,id)}
	w.Header().Set("Cache-Control","no-store")
	writeJSON(w,201,map[string]any{"session":fork,"source_id":id,"source_archived":archived,"execution_enabled":false})
}
