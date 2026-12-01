package server

import (
	"archive/zip"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

const agentAIToolSyncObservationBudget = 96 << 10

var agentAIToolSyncPriority = []string{
	"DATABASE_SELECT_ACTIVE_BUILDER.md",
	"COLLECT_ACTION_SCHEMA.json",
	"AI_TOOL_SYNC_CONTRACT.md",
	"CODE_COLLECTION_GUIDE.md",
	"PATCH_PACKAGE_SCHEMA.json",
	"AI_USAGE_CONTRACT.md",
}

func agentCollectRequestFullSync(request []byte) bool {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(request, &envelope) != nil {
		return false
	}
	raw, ok := envelope["ai_context"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var ctx map[string]any
	if json.Unmarshal(raw, &ctx) != nil {
		return false
	}
	force, _ := ctx["request_full_sync"].(bool)
	return force
}

func agentMergeCollectAIContext(body []byte, agentID string, requestFullSync bool) ([]byte, error) {
	var request map[string]json.RawMessage
	if json.Unmarshal(body, &request) != nil {
		return body, nil
	}
	ctx := map[string]any{"agent_id": agentID}
	if requestFullSync {
		ctx["request_full_sync"] = true
	}
	if raw, ok := request["ai_context"]; ok && len(raw) > 0 && string(raw) != "null" {
		var existing map[string]any
		if json.Unmarshal(raw, &existing) == nil {
			for k, v := range existing {
				if k!="agent_id"{ctx[k] = v}
			}
			if requestFullSync {
				ctx["request_full_sync"] = true
			}
		}
	}
	bound, err := json.Marshal(ctx)
	if err != nil {
		return body, err
	}
	request["ai_context"] = bound
	return json.Marshal(request)
}

func agentLogicalSyncDocName(zipPath string) string {
	zipPath = filepath.ToSlash(zipPath)
	if i := strings.LastIndex(zipPath, "/"); i >= 0 {
		return zipPath[i+1:]
	}
	return zipPath
}

func agentNativeAttachAIToolSync(root, zipRel string, outcome map[string]any, textTruncated bool) {
	if zipRel == "" {
		return
	}
	path, err := agentNativeCollectionArtifactPath(root, zipRel, ".zip")
	if err != nil {
		outcome["ai_tool_sync_error"] = scrubAIContext(err.Error(), 200)
		return
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		outcome["ai_tool_sync_error"] = scrubAIContext(err.Error(), 200)
		return
	}
	defer zr.Close()
	var manifest map[string]any
	for _, entry := range zr.File {
		if entry.Name != "AI_TOOL_SYNC/AI_SYNC_MANIFEST.json" {
			continue
		}
		if entry.UncompressedSize64 > 1<<20 {
			outcome["ai_tool_sync_error"] = "AI sync manifest too large"
			return
		}
		rc, err := entry.Open()
		if err != nil {
			outcome["ai_tool_sync_error"] = scrubAIContext(err.Error(), 200)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
		_ = rc.Close()
		if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &manifest) != nil {
			outcome["ai_tool_sync_error"] = "AI sync manifest unavailable"
			return
		}
		break
	}
	delivery := map[string]any{"prepared": manifest != nil}
	if manifest == nil {
		outcome["ai_tool_sync"] = delivery
		return
	}
	delivery["manifest"] = manifest
	attached, _ := manifest["full_update_attached"].(bool)
	delivery["full_update_attached"] = attached
	reason, _ := manifest["reason"].(string)
	delivery["reason"] = reason
	if attached {
		delivery["delivery_state"] = "prepared"
	} else if reason != "" {
		delivery["delivery_state"] = "suppressed"
	}
	docsByName := map[string]string{}
	for _, entry := range zr.File {
		if !strings.HasPrefix(entry.Name, "AI_TOOL_SYNC/docs/") || entry.FileInfo().IsDir() {
			continue
		}
		logical := agentLogicalSyncDocName(entry.Name)
		if entry.UncompressedSize64 > 2<<20 {
			docsByName[logical] = ""
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, (2<<20)+1))
		_ = rc.Close()
		if err != nil || len(data) > 2<<20 {
			continue
		}
		docsByName[logical] = string(data)
	}
	wantAttach := attached || textTruncated
	if !wantAttach {
		outcome["ai_tool_sync"] = delivery
		return
	}
	selected := map[string]any{}
	used := 0
	appendDoc := func(name, body string, truncated bool) {
		if body == "" {
			selected[name] = map[string]any{"status": "missing", "truncated": false}
			return
		}
		budget := agentAIToolSyncObservationBudget - used
		if budget <= 0 {
			selected[name] = map[string]any{"status": "deferred", "truncated": true, "message": "request taskdeck_ai_manifest for remaining content"}
			return
		}
		if len(body) <= budget {
			selected[name] = map[string]any{"status": "delivered", "truncated": truncated, "content": body, "bytes": len(body)}
			used += len(body)
			return
		}
		selected[name] = map[string]any{"status": "delivered_part", "truncated": true, "content": scrubAIContext(body, budget), "bytes": budget, "message": "use taskdeck_ai_manifest with exact name and part>1"}
		used = agentAIToolSyncObservationBudget
	}
	for _, name := range agentAIToolSyncPriority {
		appendDoc(name, docsByName[name], textTruncated)
	}
	if len(selected) == 0 {
		for name, body := range docsByName {
			appendDoc(name, body, textTruncated)
			if used >= agentAIToolSyncObservationBudget {
				break
			}
		}
	}
	delivery["documents"] = selected
	if used > 0 {
		delivery["delivery_state"] = "delivered"
	} else if attached {
		delivery["delivery_state"] = "prepared_not_inlined"
	}
	delivery["bytes_inlined"] = used
	delivery["companion_truncated"] = textTruncated
	outcome["ai_tool_sync"] = delivery
}
