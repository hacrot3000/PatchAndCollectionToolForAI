package ucr

import (
	"encoding/json"
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
)

// Manifest is the subset of COLLECTION_MANIFEST.json needed for compact output.
type Manifest struct {
	RequestID          string          `json:"request_id"`
	CollectionStatus   string          `json:"collection_status"`
	ActionCount        int             `json:"action_count"`
	FileCount          int             `json:"file_count"`
	ResourceIncomplete bool            `json:"resource_incomplete"`
	Reports            []ReportSummary `json:"reports"`
	Files              []ManifestFile  `json:"files"`
	ProjectIdentity    struct {
		Key string `json:"key"`
		ID  string `json:"id"`
	} `json:"project_identity"`
}

type ManifestFile struct {
	Path         string `json:"path"`
	ArchivePath  string `json:"archive_path"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	SourceAction int    `json:"source_action"`
	Generated    bool   `json:"generated,omitempty"`
}

type ReportSummary struct {
	Action      int             `json:"action"`
	Type        string          `json:"type"`
	Title       string          `json:"title"`
	ArchivePath string          `json:"archive_path"`
	Truncated   bool            `json:"truncated"`
	LineProof   json.RawMessage `json:"line_proof,omitempty"`
	UCESnapshot json.RawMessage `json:"uce_snapshot,omitempty"`
}

// Compact projects native receipt metadata for model-visible feedback.
func Compact(m Manifest) string {
	status := strings.ToUpper(strings.TrimSpace(m.CollectionStatus))
	if status == "" {
		status = "UNKNOWN"
	}
	receipt := shortID(m.RequestID)
	lines := []string{fmt.Sprintf("C %s %s", receipt, status)}
	for _, r := range m.Reports {
		line := fmt.Sprintf("%d %s", r.Action, r.Type)
		if r.Truncated || m.ResourceIncomplete {
			line += " PARTIAL"
		} else {
			line += " complete"
		}
		lines = append(lines, line)
	}
	if m.FileCount > 0 {
		lines = append(lines, fmt.Sprintf("files=%d", m.FileCount))
	}
	return strings.Join(lines, "\n")
}

func shortID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "0"
	}
	if strings.HasPrefix(id, "ucc-") && len(id) > 8 {
		return id[:12]
	}
	if len(id) > 16 {
		return id[:16]
	}
	return id
}

func ParseManifestJSON(raw []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Evidence converts a verified native manifest into UCM evidence. Generated
// report artifacts are excluded: D handles locate verified project files, not
// internal archive members.
func (m Manifest) Evidence() ucm.Evidence {
	e := ucm.Evidence{
		CollectionID:       m.RequestID,
		ReceiptID:          m.RequestID,
		Status:             m.CollectionStatus,
		ProjectKey:         m.ProjectIdentity.Key,
		ProjectID:          m.ProjectIdentity.ID,
		ResourceIncomplete: m.ResourceIncomplete,
	}
	for _, f := range m.Files {
		if f.Generated || f.Path == "" || f.SHA256 == "" {
			continue
		}
		e.Files = append(e.Files, ucm.EvidenceFile{Path: f.Path, SHA256: f.SHA256, Size: f.Size, SourceAction: f.SourceAction})
	}
	for _, r := range m.Reports {
		e.Actions = append(e.Actions, ucm.EvidenceAction{
			Index:        r.Action,
			Type:         r.Type,
			Title:        r.Title,
			ArchivePath:  r.ArchivePath,
			Truncated:    r.Truncated,
			LineProof:    hasObject(r.LineProof),
			UCELocalOnly: hasObject(r.UCESnapshot),
			Lineage:      reportLineage(r),
		})
	}
	return e
}

func hasObject(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null" && string(raw) != "false" && string(raw) != "0"
}

// reportLineage keeps only exact, local-only evidence pointers. A short digest
// prefix is a lookup hint, not an integrity claim; full bytes stay in the
// native receipt ZIP and UCE registry.
func reportLineage(r ReportSummary) []string {
	out := []string{}
	if r.ArchivePath != "" {
		out = append(out, "report:"+r.ArchivePath)
	}
	if digest := nestedString(r.LineProof, "source_revision_sha256"); digest != "" {
		out = append(out, "F:"+shortID(digest))
	}
	if digest := nestedString(r.LineProof, "report_sha256"); digest != "" {
		out = append(out, "R:"+shortID(digest))
	}
	if path := nestedString(r.UCESnapshot, "archive_path"); path != "" {
		out = append(out, "local:"+path)
	}
	return out
}

func nestedString(raw json.RawMessage, key string) string {
	if !hasObject(raw) {
		return ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	var value string
	if json.Unmarshal(obj[key], &value) != nil {
		return ""
	}
	return value
}

// CompactWithRefs publishes D/C handles from the verified manifest and adds a
// short catalogue line. F/H/Q lineage is carried by action indexes already in
// the projection; no handle is inferred from a path guess.
func CompactWithRefs(m Manifest, scope ucm.Scope) (string, error) {
	return CompactWithStore(m, scope, nil)
}

// CompactWithStore additionally persists metadata-only handles so D/C survive
// restart, compaction and provider switches without storing source bytes twice.
func CompactWithStore(m Manifest, scope ucm.Scope, store *ucm.Store) (string, error) {
	return compactWithEvidence(m, scope, store, m.Evidence())
}

func CompactBoundReceipt(m Manifest, scope ucm.Scope, store *ucm.Store, artifact, digest string) (string, map[string]string, error) {
	e := m.Evidence()
	e.ArtifactPath, e.ReceiptID = artifact, digest
	if store == nil || artifact == "" {
		return "", nil, fmt.Errorf("exact receipt store and artifact required")
	}
	handles, err := store.Publish(scope, e)
	if err != nil {
		return "", nil, err
	}
	labels := map[string]string{}
	var out strings.Builder
	out.WriteString(handles[0].Ref)
	if m.ResourceIncomplete {
		out.WriteByte('!')
	}
	for _, h := range handles[1:] {
		switch h.Kind {
		case ucm.RefDirectory:
			fmt.Fprintf(&out, " %s=%q", h.Ref, h.Path)
		case ucm.RefLog:
			labels[h.ArchivePath] = h.Ref
			fmt.Fprintf(&out, " %d:%s", h.ActionIndex, h.Ref)
			if !h.Complete {
				out.WriteByte('!')
			}
		}
	}
	return out.String(), labels, nil
}

func compactWithEvidence(m Manifest, scope ucm.Scope, store *ucm.Store, e ucm.Evidence) (string, error) {
	out := Compact(m)
	if e.CollectionID == "" || e.ReceiptID == "" || len(e.Files) == 0 && len(e.Actions) == 0 {
		return out, nil
	}
	var handles []ucm.Handle
	var err error
	if store != nil {
		handles, err = store.Publish(scope, e)
	} else {
		handles, err = ucm.NewRegistry(scope).Publish(e)
	}
	if err != nil {
		return "", err
	}
	if len(handles) > 0 {
		lines := strings.SplitN(out, "\n", 2)
		status := strings.ToUpper(strings.TrimSpace(m.CollectionStatus))
		if status == "" {
			status = "UNKNOWN"
		}
		out = "C " + handles[0].Ref + " " + status
		if len(lines) == 2 {
			out += "\n" + lines[1]
		}
	}
	if refs := ucm.Compact(handles); refs != "" {
		out += "\nrefs " + refs
	}
	return out, nil
}

func compactLineage(m Manifest) string {
	parts := []string{}
	for _, r := range m.Reports {
		for _, item := range reportLineage(r) {
			if strings.HasPrefix(item, "F:") || strings.HasPrefix(item, "R:") {
				parts = append(parts, fmt.Sprintf("%d%s", r.Action, item))
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "lineage " + strings.Join(parts, " ")
}
