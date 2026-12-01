package server

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucr"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type agentUCRRecallRequest struct {
	Collection string
	Path       string
	Start      int
	End        int
}

func agentParseCompactRecall(raw string) (agentUCRRecallRequest, bool, error) {
	var args map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &args) != nil || args == nil {
		return agentUCRRecallRequest{}, false, nil
	}
	value := args["c"]
	if len(value) == 0 {
		return agentUCRRecallRequest{}, false, nil
	}
	var program string
	if json.Unmarshal(value, &program) != nil {
		return agentUCRRecallRequest{}, false, nil
	}
	lines := strings.Split(strings.TrimSpace(program), "\n")
	if len(lines) == 0 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "recall ") {
		return agentUCRRecallRequest{}, false, nil
	}
	if len(lines) != 1 || len(args) != 1 {
		return agentUCRRecallRequest{}, true, errors.New("recall requires exactly one line and field c")
	}
	fields := strings.Fields(lines[0])
	if len(fields) != 4 || fields[0] != "recall" {
		return agentUCRRecallRequest{}, true, errors.New("use recall Cn path start:end")
	}
	kind, _, ok := ucm.ParseRef(fields[1])
	if !ok || kind != ucm.RefCollection {
		return agentUCRRecallRequest{}, true, errors.New("recall requires a verified C handle")
	}
	path := filepath.ToSlash(fields[2])
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.ContainsAny(path, "\\\x00\r\n") {
		return agentUCRRecallRequest{}, true, errors.New("recall path must be project-relative")
	}
	span := strings.Split(fields[3], ":")
	if len(span) != 2 {
		return agentUCRRecallRequest{}, true, errors.New("recall range must be start:end")
	}
	start, e1 := strconv.Atoi(span[0])
	end, e2 := strconv.Atoi(span[1])
	if e1 != nil || e2 != nil || start < 1 || end < start || end-start > 400 {
		return agentUCRRecallRequest{}, true, errors.New("recall range must be a bounded 1-based line interval")
	}
	return agentUCRRecallRequest{Collection: fields[1], Path: path, Start: start, End: end}, true, nil
}

func agentUCRRecallByHandle(root string, identity patchtool.ProjectIdentity, scope ucm.Scope, request agentUCRRecallRequest) (string, bool, error) {
	store, err := ucm.OpenStore(root)
	if err != nil {
		return "", false, err
	}
	handle, err := store.LookupHandle(scope, request.Collection)
	if err != nil || handle.Kind != ucm.RefCollection || handle.CollectionID == "" {
		return "", false, fmt.Errorf("collection handle unavailable in bound scope")
	}
	files, complete, err := store.CollectionFiles(scope, request.Collection)
	if err != nil || !complete {
		return "", false, errors.New("partial or unavailable collection cannot serve authoritative recall")
	}
	allowed := false
	for _, file := range files {
		if file.Path == request.Path {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", false, errors.New("path is not present in the verified collection")
	}
	zipRel, err := agentUCRFindCollectionZip(root, identity, handle.CollectionID)
	if err != nil {
		return "", false, err
	}
	return agentUCRRecallFromZip(root, zipRel, identity, ucr.RecallRequest{Path: request.Path, Start: request.Start, End: request.End, MaxBytes: 16 << 10})
}

func agentUCRFindCollectionZip(root string, identity patchtool.ProjectIdentity, collectionID string) (string, error) {
	dir := filepath.Join(root, "artifacts", "patch_tool_code_collections")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	checked := 0
	found := ""
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".zip" || !strings.HasPrefix(entry.Name(), "CODE_COLLECTION_RESULT_") {
			continue
		}
		checked++
		if checked > 64 {
			return "", errors.New("collection artifact search limit exceeded")
		}
		rel := filepath.ToSlash(filepath.Join("artifacts", "patch_tool_code_collections", entry.Name()))
		if _, err := agentNativeCollectionManifest(root, rel, identity); err != nil {
			continue
		}
		path, err := agentNativeCollectionArtifactPath(root, rel, ".zip")
		if err != nil {
			continue
		}
		z, err := zip.OpenReader(path)
		if err != nil {
			continue
		}
		for _, member := range z.File {
			if member.Name != "COLLECTION_MANIFEST.json" || member.UncompressedSize64 > 1<<20 {
				continue
			}
			rc, openErr := member.Open()
			if openErr != nil {
				continue
			}
			raw, readErr := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
			_ = rc.Close()
			if readErr != nil || len(raw) > 1<<20 {
				continue
			}
			manifest, parseErr := ucr.ParseManifestJSON(raw)
			if parseErr == nil && manifest.RequestID == collectionID && manifest.ProjectIdentity.Key == identity.Key && manifest.ProjectIdentity.ID == identity.ID {
				if found != "" {
					_ = z.Close()
					return "", errors.New("collection ID maps to multiple verified artifacts")
				}
				found = rel
			}
		}
		_ = z.Close()
	}
	if found != "" {
		return found, nil
	}
	return "", errors.New("verified collection artifact expired or unavailable")
}

func agentUCRBoundScope(root string, identity patchtool.ProjectIdentity, requestJSON string) ucm.Scope {
	scope := ucm.Scope{Workspace: root, ProjectKey: identity.Key, ProjectID: identity.ID}
	var req struct {
		AIContext struct {
			Binding ucp.ToolBinding `json:"ucp_binding"`
		} `json:"ai_context"`
	}
	if json.Unmarshal([]byte(requestJSON), &req) == nil && req.AIContext.Binding.Valid() {
		binding := req.AIContext.Binding
		scope.Owner = binding.OwnerWorkspace
		scope.Workspace = binding.ExecWorkspace
		scope.SessionID = binding.ConversationID
		scope.ProjectKey = binding.Project.Key
		scope.ProjectID = binding.Project.ID
		scope.RunID = binding.RunID
	}
	return scope
}
