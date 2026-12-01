package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentUCPCapabilityHelp(workspace, name string) (patchtool.AIPackDocResponse, bool) {
	var content string
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "UCC":
		content = ucc.CompactCatalog()
	case "UCE":
		content = uce.CompactCatalog(uce.DefaultCapabilities())
	default:
		return patchtool.AIPackDocResponse{}, false
	}
	contract := agentInstalledCollectionContract(workspace)
	sum := sha256.Sum256([]byte(contract))
	content += " native_schema_sha256=" + hex.EncodeToString(sum[:])
	return patchtool.AIPackDocResponse{Status: "help", Name: strings.ToUpper(name), Fingerprint: hex.EncodeToString(sum[:]), Content: content}, true
}

func parseAIManifestRequest(raw string) (name string, part int, err error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	var req struct {
		Name string `json:"name"`
		Part int    `json:"part"`
	}
	if err = dec.Decode(&req); err != nil {
		return "", 0, fmt.Errorf("invalid taskdeck_ai_manifest arguments: %w", err)
	}
	var trailing any
	if err = dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", 0, errors.New("taskdeck_ai_manifest arguments must contain exactly one JSON object")
	}
	name = strings.TrimSpace(req.Name)
	if name == "" {
		return "", 0, errors.New("taskdeck_ai_manifest requires non-empty name")
	}
	if len(name) > 160 || strings.ContainsAny(name, "\x00\r\n") {
		return "", 0, errors.New("taskdeck_ai_manifest name is invalid")
	}
	if req.Part < 0 {
		return "", 0, errors.New("taskdeck_ai_manifest part must be >= 0")
	}
	return name, req.Part, nil
}

// agentChatRunAIManifest auto-executes bounded authoritative document reads
// before other automatic native tools run. It never claims delivery without
// returning the requested part in the provider-visible tool output.
func (s *Server) agentChatRunAIManifest(
	ctx context.Context, store *agentchat.Store, x *agentchat.Session,
	first agentchat.ResponsesResult, provider agentchat.ProviderConfig,
	model agentchat.ModelConfig, key string, toolAvailable bool,
) (agentchat.ResponsesResult, error) {
	result := first
	for round := 0; round < 32; round++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if len(result.Calls) != 1 || !toolAvailable || result.Calls[0].Name != agentchat.AIManifestToolName {
			return result, nil
		}
		latest, err := store.Get(x.ID, x.Owner)
		if err != nil || latest.Revision != x.Revision {
			if err == nil {
				err = agentchat.ErrStaleRevision
			}
			return result, err
		}
		*x = latest
		call := result.Calls[0]
		name, part, err := parseAIManifestRequest(call.Arguments)
		if err != nil {
			observed, _ := json.Marshal(map[string]any{"status": "rejected", "error": scrubAIContext(err.Error(), 240)})
			x.History = append(x.History, result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{
				Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments,
			}))
			x.History = append(x.History, agentchat.HistoryItem{Type: "function_call_output", CallID: call.CallID, Content: string(observed)})
			x.AppendEvent("ai_manifest_rejected", x.Status, call.CallID, scrubAIContext(err.Error(), 200))
			saved, saveErr := store.Save(*x, x.Revision)
			if saveErr != nil {
				return result, saveErr
			}
			*x = saved
			return result, nil
		}
		executable, err := os.Executable()
		if err != nil {
			return result, err
		}
		var payload patchtool.AIPackDocResponse
		if help, ok := agentUCPCapabilityHelp(s.Workspace, name); ok {
			payload = help
		} else {
			payload, err = patchtool.ReadAIDoc(s.Workspace, executable, name, part)
			if err != nil {
				return result, err
			}
		}
		boundIdentity, bindErr := patchtool.ReadProjectIdentity(s.Workspace)
		var docSyncScope ucm.Scope
		var docSyncName string
		var docSyncLedger *ucm.DocSyncLedger
		if bindErr == nil {
			docSyncScope = ucm.Scope{Workspace: s.Workspace, ProjectKey: boundIdentity.Key, ProjectID: boundIdentity.ID, SessionID: x.ID, ProviderID: provider.ID + ":" + model.ID}
			docSyncName = name
			if name == "full_sync" && payload.Name != "" {
				docSyncName = payload.Name
			}
			if docSyncLedger, bindErr = ucm.OpenDocSync(s.Workspace); bindErr == nil {
				_ = docSyncLedger.Note(docSyncScope, ucm.DocSyncState{
					Name: docSyncName, Status: "prepared", Part: payload.Part, Parts: payload.Parts,
					SyncPart: payload.SyncPart, SyncParts: payload.SyncParts, Fingerprint: payload.Fingerprint, ContentSHA256: payload.ContentSHA256,
				})
			}
		}
		observed, err := json.Marshal(payload)
		if err != nil {
			return result, err
		}
		if result.Text != "" {
			x.History = append(x.History, result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{Type: "assistant", Content: result.Text}))
		}
		x.History = append(x.History, result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{
			Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments,
		}))
		x.History = append(x.History, agentchat.HistoryItem{Type: "function_call_output", CallID: call.CallID, Content: string(observed)})
		x.AppendEvent("ai_manifest_prepared", x.Status, call.CallID, name)
		saved, err := store.Save(*x, x.Revision)
		if err != nil {
			return result, err
		}
		*x = saved
		mode := x.Mode
		if mode == agentchat.Conversation && !s.agentConversationCapabilityVerified(x.Owner, provider, model) {
			mode = agentchat.Stateless
			x.PreviousResponseID = ""
			x.ConversationID = ""
		}
		reasoning := agentProviderReasoningEffort(provider, x.ReasoningEffort, model)
		limit := agentInitialOutputBudget(model, reasoning, toolAvailable)
		identity, err := patchtool.ReadProjectIdentity(s.Workspace)
		if err != nil {
			return result, err
		}
		instructions, currentInstructions := agentChatInstructionsWithAutomationParts(*x, toolAvailable, identity.Key)
		currentContract := agentInstalledCollectionContract(s.Workspace)
		payloadReq, err := s.agentBuildCachedContextRequest(store, *x, model, provider, key, agentchat.RequestConfig{
			Model: x.ModelID, Instructions: instructions, CurrentInstructions: currentInstructions,
			Mode: mode, PreviousResponseID: x.PreviousResponseID, ConversationID: x.ConversationID,
			Next:            []agentchat.HistoryItem{{Type: "function_call_output", CallID: call.CallID, Content: string(observed)}},
			MaxOutputTokens: limit, ReasoningEffort: reasoning,
			EnablePatchTool:             agentLegacyPatchToolEnabled() && toolAvailable,
			EnableEditTool:              agentUCEToolEnabled() && toolAvailable,
			EnableCollectionTool:        toolAvailable,
			EnableCompactCollectionTool: agentUCPCompactCollectEnabled() && toolAvailable,
			NativeCollectionContract:    currentContract,
		})
		if err != nil {
			return result, err
		}
		if err = prepareAgentProviderRun(store, x, "ai_manifest", call.CallID, provider, model, payloadReq); err != nil {
			return result, err
		}
		if err = markAgentProviderSending(store, x); err != nil {
			return result, err
		}
		result, err, _ = s.agentChatObservedCall(ctx, x.Owner, "ai_manifest", x.ID, provider, key, payloadReq)
		if err != nil {
			if docSyncLedger != nil {
				_ = docSyncLedger.Note(docSyncScope, ucm.DocSyncState{Name: docSyncName, Status: "unknown", Part: payload.Part, Parts: payload.Parts, SyncPart: payload.SyncPart, SyncParts: payload.SyncParts, Fingerprint: payload.Fingerprint, ContentSHA256: payload.ContentSHA256})
			}
			return result, err
		}
		if docSyncLedger != nil {
			_ = docSyncLedger.Note(docSyncScope, ucm.DocSyncState{Name: docSyncName, Status: "acknowledged", Part: payload.Part, Parts: payload.Parts, SyncPart: payload.SyncPart, SyncParts: payload.SyncParts, Fingerprint: payload.Fingerprint, ContentSHA256: payload.ContentSHA256})
		}
		x.AppendEvent("ai_manifest_acknowledged", x.Status, call.CallID, docSyncName)
		markAgentProviderOutcome(x, "acknowledged")
		recordAgentTokenUsage(x, result)
		if mode == agentchat.PreviousResponse {
			x.PreviousResponseID = result.ResponseID
		} else if mode == agentchat.Conversation {
			x.ConversationID = result.ConversationID
		}
		saved, err = store.Save(*x, x.Revision)
		if err != nil {
			return result, err
		}
		*x = saved
	}
	return result, fmt.Errorf("ai manifest continuation exceeded safe round budget")
}
