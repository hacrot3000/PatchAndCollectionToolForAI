package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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
	dec.DisallowUnknownFields()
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

// Shared read-only manifest resolver; both legacy and Run Manager use it.
// Invalid arguments are ordinary repairable observations, not provider errors.
func agentManifestObservation(workspace, arguments string) (string, patchtool.AIPackDocResponse, string, bool, error) {
 name,part,err:=parseAIManifestRequest(arguments)
 if err!=nil {
  return runCollectionDiagnostic("AI_MANIFEST_INVALID", scrubAIContext(err.Error(),240)+"; use {\"name\":\"UCC\"} or catalog, exact name + part",true),patchtool.AIPackDocResponse{},"",true,nil
 }
 executable,err:=os.Executable()
 if err!=nil{return "",patchtool.AIPackDocResponse{},"",false,err}
 payload,ok:=agentUCPCapabilityHelp(workspace,name)
 if ok&&part>1 {return runCollectionDiagnostic("AI_MANIFEST_INVALID","Grammar help has one part; omit part or use part=1.",true),patchtool.AIPackDocResponse{},name,true,nil}
 if !ok {
  payload,err=patchtool.ReadAIDoc(workspace,executable,name,part)
  if err!=nil{return runCollectionDiagnostic("AI_MANIFEST_UNAVAILABLE","Document unavailable; request catalog and exact part. No document delivered.",true),payload,name,true,nil}
 }
 // The doc reader returns explicit semantic denials as values, not Go errors.
 // They are not delivered documents and must consume the repair budget.
 if payload.Status=="not_found"||payload.Status=="exhausted" {return runCollectionDiagnostic("AI_MANIFEST_INVALID",scrubAIContext(payload.Message,240),true),payload,name,true,nil}
 observed,err:=json.Marshal(payload)
 if err!=nil{return "",payload,name,false,err}
 if name=="full_sync"&&payload.Name!=""{name=payload.Name}
 return string(observed),payload,name,false,nil
}

// Note only the actual prepared document; this ledger never grants execution
// or replaces the authoritative provider journal. Unknown egress stays unknown.
func agentNoteManifest(workspace,sessionID,providerID,modelID string,identity patchtool.ProjectIdentity,name,status string,payload patchtool.AIPackDocResponse) {
 if name==""||!agentManifestDeliveryStatus(payload.Status){return}
 scope:=ucm.Scope{Workspace:workspace,ProjectKey:identity.Key,ProjectID:identity.ID,SessionID:sessionID,ProviderID:providerID+":"+modelID}
 if ledger,err:=ucm.OpenDocSync(workspace);err==nil{
  _=ledger.Note(scope,ucm.DocSyncState{Name:name,Status:status,Part:payload.Part,Parts:payload.Parts,SyncPart:payload.SyncPart,SyncParts:payload.SyncParts,Fingerprint:payload.Fingerprint,ContentSHA256:payload.ContentSHA256})
 }
}

func agentManifestDeliveryStatus(status string)bool{
 switch status{case "help","catalog","delivered_part":return true};return false
}
