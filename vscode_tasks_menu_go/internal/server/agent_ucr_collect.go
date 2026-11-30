package server

import (
	"archive/zip"
	"encoding/json"
	"io"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucr"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentUCRAugmentObservation(root string, identity patchtool.ProjectIdentity, observed, requestJSON string) string {
	if !agentUCPCompactCollectEnabled() || observed == "" {
		return observed
	}
	var body map[string]json.RawMessage
	if json.Unmarshal([]byte(observed), &body) != nil || body == nil {
		return observed
	}
	var probe struct {
		ResultZip string `json:"result_zip"`
		Verified  bool   `json:"evidence_verified"`
	}
	if json.Unmarshal([]byte(observed), &probe) != nil || !probe.Verified || probe.ResultZip == "" {
		return observed
	}
	compact, err := agentUCRCompactFromZip(root, probe.ResultZip, identity, agentUCRScopeFromRequest(requestJSON, root, identity))
	if err != nil || compact == "" {
		return observed
	}
	raw, err := json.Marshal(compact)
	if err != nil {
		return observed
	}
	body["ucr_compact"] = raw
	out, err := json.Marshal(body)
	if err != nil {
		return observed
	}
	return string(out)
}

// agentUCRScopeFromRequest reads the server-injected immutable binding. The
// model never supplies this metadata; compact literals still carry full native
// scope in private storage only.
func agentUCRScopeFromRequest(requestJSON, root string, identity patchtool.ProjectIdentity) ucm.Scope {
	scope := ucm.Scope{Workspace: root, ProjectKey: identity.Key, ProjectID: identity.ID}
	var request struct {
		AIContext struct {
			Binding ucp.ToolBinding `json:"ucp_binding"`
		} `json:"ai_context"`
	}
	if json.Unmarshal([]byte(requestJSON), &request) != nil || !request.AIContext.Binding.Valid() {
		return scope
	}
	b := request.AIContext.Binding
	scope.Owner = b.OwnerWorkspace
	scope.Workspace = b.ExecWorkspace
	scope.SessionID = b.ConversationID
	scope.ProjectKey = b.Project.Key
	scope.ProjectID = b.Project.ID
	scope.RunID = b.RunID
	return scope
}

func agentUCRCompactFromZip(root, zipRel string, identity patchtool.ProjectIdentity, scope ucm.Scope) (string, error) {
	if _, err := agentNativeCollectionManifest(root, zipRel, identity); err != nil {
		return "", err
	}
	path, err := agentNativeCollectionArtifactPath(root, zipRel, ".zip")
	if err != nil {
		return "", err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	for _, entry := range z.File {
		if entry.Name != "COLLECTION_MANIFEST.json" {
			continue
		}
		if entry.UncompressedSize64 > 1<<20 {
			return "", io.ErrUnexpectedEOF
		}
		rc, err := entry.Open()
		if err != nil {
			return "", err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
		_ = rc.Close()
		if err != nil || len(raw) > 1<<20 {
			return "", err
		}
		manifest, err := ucr.ParseManifestJSON(raw)
		if err != nil {
			return "", err
		}
		agentUCRRecordManifestLedger(root, scope, manifest)
		store, storeErr := ucm.OpenStore(root)
		if storeErr != nil {
			return ucr.CompactWithRefs(manifest, scope)
		}
		return ucr.CompactWithStore(manifest, scope, store)
	}
	return "", io.EOF
}

func agentUCRRecordManifestLedger(root string, scope ucm.Scope, manifest ucr.Manifest) {
	ledger, err := ucm.OpenLedger(root)
	if err != nil {
		return
	}
	for _, f := range manifest.Files {
		if f.Path == "" || f.SHA256 == "" {
			continue
		}
		_ = ledger.NoteDelivered(scope, f.Path, strings.ToLower(f.SHA256))
	}
}

// agentUCRRecallFromZip returns a bounded source excerpt from a verified receipt.
func agentUCRRecallFromZip(root, zipRel string, identity patchtool.ProjectIdentity, req ucr.RecallRequest) (string, bool, error) {
	if _, err := agentNativeCollectionManifest(root, zipRel, identity); err != nil {
		return "", false, err
	}
	path, err := agentNativeCollectionArtifactPath(root, zipRel, ".zip")
	if err != nil {
		return "", false, err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", false, err
	}
	defer z.Close()
	for _, entry := range z.File {
		if entry.Name != "COLLECTION_MANIFEST.json" {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			return "", false, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
		_ = rc.Close()
		if err != nil {
			return "", false, err
		}
		manifest, err := ucr.ParseManifestJSON(raw)
		if err != nil {
			return "", false, err
		}
		return ucr.RecallExcerpt(z, manifest, req)
	}
	return "", false, io.EOF
}
