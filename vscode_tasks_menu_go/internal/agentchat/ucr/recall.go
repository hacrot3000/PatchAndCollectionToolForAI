package ucr

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// RecallRequest asks for a bounded excerpt from one verified manifest file
// entry inside a native COLLECT ZIP. Ranges are 1-based inclusive lines.
type RecallRequest struct {
	Path       string
	Archive    string
	Start, End int
	MaxBytes   int
}

// RecallExcerpt reads at most MaxBytes from the ZIP member named Archive when
// it matches the manifest file record for Path.
func RecallExcerpt(z *zip.ReadCloser, m Manifest, req RecallRequest) (string, bool, error) {
	if z == nil || req.Path == "" || req.MaxBytes < 1 {
		return "", false, fmt.Errorf("invalid recall request")
	}
	var file *ManifestFile
	for i := range m.Files {
		if m.Files[i].Path == req.Path {
			file = &m.Files[i]
			break
		}
	}
	if file == nil || file.ArchivePath == "" {
		return "", false, fmt.Errorf("path not in verified manifest: %s", req.Path)
	}
	member := file.ArchivePath
	if req.Archive != "" {
		member = req.Archive
	}
	var entry *zip.File
	for _, f := range z.File {
		if f.Name == member {
			entry = f
			break
		}
	}
	if entry == nil {
		return "", false, fmt.Errorf("archive member missing: %s", member)
	}
	if entry.UncompressedSize64 > uint64(req.MaxBytes)*4 {
		return "", false, fmt.Errorf("artifact too large for bounded recall")
	}
	rc, err := entry.Open()
	if err != nil {
		return "", false, err
	}
	raw, err := io.ReadAll(io.LimitReader(rc, int64(req.MaxBytes*4)+1))
	_ = rc.Close()
	if err != nil || len(raw) == 0 {
		return "", false, err
	}
	if file.SHA256 != "" {
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != strings.ToLower(file.SHA256) {
			return "", false, fmt.Errorf("archive sha256 mismatch for %s", req.Path)
		}
	}
	body := string(raw)
	if req.Start < 1 && req.End < 1 {
		if len(body) > req.MaxBytes {
			return body[:req.MaxBytes], true, nil
		}
		return body, false, nil
	}
	lines := strings.Split(body, "\n")
	start := req.Start
	end := req.End
	if start < 1 {
		start = 1
	}
	if end < start {
		end = start
	}
	if start > len(lines) {
		return "", false, fmt.Errorf("start line beyond file")
	}
	if end > len(lines) {
		end = len(lines)
	}
	out := strings.Join(lines[start-1:end], "\n")
	truncated := req.End > len(lines) || len(out) > req.MaxBytes
	if len(out) > req.MaxBytes {
		out = out[:req.MaxBytes]
		truncated = true
	}
	return out, truncated, nil
}

func FormatRecallLine(path string, start, end int, truncated bool) string {
	state := "complete"
	if truncated {
		state = "PARTIAL"
	}
	if start > 0 {
		return fmt.Sprintf("R %s %d:%d %s", path, start, end, state)
	}
	return fmt.Sprintf("R %s %s", path, state)
}
