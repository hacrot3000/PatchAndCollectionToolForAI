package ucr

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Manifest is the subset of COLLECTION_MANIFEST.json needed for compact output.
type Manifest struct {
	RequestID          string          `json:"request_id"`
	CollectionStatus   string          `json:"collection_status"`
	ActionCount        int             `json:"action_count"`
	FileCount          int             `json:"file_count"`
	ResourceIncomplete bool            `json:"resource_incomplete"`
	Reports            []ReportSummary `json:"reports"`
}

type ReportSummary struct {
	Action    int    `json:"action"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Truncated bool   `json:"truncated"`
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
