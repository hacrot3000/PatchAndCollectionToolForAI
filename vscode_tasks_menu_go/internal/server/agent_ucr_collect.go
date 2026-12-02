package server

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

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
	compact, labels, err := agentUCRCompactFromZip(root, probe.ResultZip, identity, requestJSON)
	if err != nil {
		body["ucr_reference_error"], _ = json.Marshal(scrubAIContext(err.Error(), 180))
	} else {
		body["ucr_bound"], _ = json.Marshal(compact)
		if len(labels) > 0 {
			body["ucr_report_labels"], _ = json.Marshal(labels)
		}
	}
	out, err := json.Marshal(body)
	if err != nil {
		return observed
	}
	return string(out)
}

func agentUCRCompactFromZip(root, zipRel string, identity patchtool.ProjectIdentity, requestJSON string) (string, map[string]string, error) {
	var request struct {
		ID        string `json:"id"`
		AIContext struct {
			Binding ucp.ToolBinding `json:"ucp_binding"`
		} `json:"ai_context"`
	}
	if err := json.Unmarshal([]byte(requestJSON), &request); err != nil {
		return "", nil, errors.New("missing bound COLLECT invocation")
	}
	b := request.AIContext.Binding
	if err := ucp.ValidateBinding(b, identity); err != nil {
		return "", nil, err
	}
	if b.Owner == "" || b.OwnerWorkspace == "" || b.ExecWorkspace != root || b.InvocationID == "" || request.ID != b.InvocationID {
		return "", nil, errors.New("invalid bound COLLECT invocation scope")
	}
	var labels map[string]string
	compact, err := agentUCRReadExactZip(root, zipRel, identity, request.ID, "", func(_ *zip.Reader, m ucr.Manifest, digest string) (string, error) {
		store, err := ucm.OpenStore(root)
		if err != nil {
			return "", err
		}
		compact, refs, err := ucr.CompactBoundReceipt(m, agentUCMScope(root, identity, b.Owner, b.ConversationID, b.RunID), store, zipRel, digest)
		labels = refs
		return compact, err
	})
	return compact, labels, err
}

// Verify and read the same open artifact; neither invocation nor digest can
// resolve to another ZIP if the original is moved, replaced or cleaned up.
func agentUCRReadExactZip(root, zipRel string, identity patchtool.ProjectIdentity, invocation, expectedDigest string, use func(*zip.Reader, ucr.Manifest, string) (string, error)) (string, error) {
	path, err := agentNativeCollectionArtifactPath(root, zipRel, ".zip")
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return "", err
	}
	var manifest ucr.Manifest
	found := false
	for _, entry := range z.File {
		if entry.Name != "COLLECTION_MANIFEST.json" {
			continue
		}
		if found || entry.UncompressedSize64 > 1<<20 {
			return "", errors.New("invalid COLLECT manifest member")
		}
		rc, err := entry.Open()
		if err != nil {
			return "", err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
		_ = rc.Close()
		if err != nil {
			return "", err
		}
		if len(raw) > 1<<20 {
			return "", errors.New("COLLECT manifest exceeds limit")
		}
		manifest, err = ucr.ParseManifestJSON(raw)
		if err != nil {
			return "", err
		}
		found = true
	}
	if !found || manifest.RequestID != invocation || manifest.ProjectIdentity.Key != identity.Key || manifest.ProjectIdentity.ID != identity.ID ||
		(manifest.CollectionStatus != "PASS" && manifest.CollectionStatus != "INCOMPLETE") {
		return "", errors.New("COLLECT manifest does not match the bound invocation")
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, io.NewSectionReader(f, 0, st.Size())); err != nil {
		return "", err
	}
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	if expectedDigest != "" && expectedDigest != digest {
		return "", errors.New("COLLECT artifact digest mismatch")
	}
	return use(z, manifest, digest)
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
		return ucr.RecallExcerpt(&z.Reader, manifest, req)
	}
	return "", false, io.EOF
}
