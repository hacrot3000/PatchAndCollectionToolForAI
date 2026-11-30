package server

import (
	"archive/zip"
	"encoding/json"
	"io"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucr"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentUCRAugmentObservation(root string, identity patchtool.ProjectIdentity, observed string) string {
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
	compact, err := agentUCRCompactFromZip(root, probe.ResultZip, identity)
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

func agentUCRCompactFromZip(root, zipRel string, identity patchtool.ProjectIdentity) (string, error) {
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
		return ucr.Compact(manifest), nil
	}
	return "", io.EOF
}
