package ucr

import (
	"archive/zip"
	"fmt"
	"io"
	"strings"
)

// RecallReportExcerpt retrieves one exact action report from a verified
// collection receipt. It never resolves a model-supplied archive path.
func RecallReportExcerpt(z *zip.ReadCloser, m Manifest, action int, archive string, start, end, maxBytes int) (string, bool, error) {
	if z == nil || action < 1 || archive == "" || start < 1 || end < start || end-start > 400 || maxBytes < 1 {
		return "", false, fmt.Errorf("invalid report recall request")
	}
	var report *ReportSummary
	for i := range m.Reports {
		if m.Reports[i].Action == action {
			report = &m.Reports[i]
			break
		}
	}
	if report == nil || report.ArchivePath != archive || !strings.HasPrefix(archive, "reports/") || strings.Contains(archive, "..") {
		return "", false, fmt.Errorf("report does not belong to the bound collection action")
	}
	var member *zip.File
	for _, entry := range z.File {
		if entry.Name == report.ArchivePath {
			if member != nil {
				return "", false, fmt.Errorf("duplicate report member")
			}
			member = entry
		}
	}
	if member == nil || member.UncompressedSize64 > 2<<20 {
		return "", false, fmt.Errorf("bounded report member unavailable")
	}
	rc, err := member.Open()
	if err != nil {
		return "", false, err
	}
	raw, err := io.ReadAll(io.LimitReader(rc, (2<<20)+1))
	_ = rc.Close()
	if err != nil || len(raw) > 2<<20 {
		return "", false, fmt.Errorf("report member read limit exceeded")
	}
	lines := strings.Split(string(raw), "\n")
	if start > len(lines) {
		return "", false, fmt.Errorf("start line beyond report")
	}
	if end > len(lines) {
		end = len(lines)
	}
	text := strings.Join(lines[start-1:end], "\n")
	partial := report.Truncated || end < len(lines) || len(text) > maxBytes
	if len(text) > maxBytes {
		text = text[:maxBytes]
	}
	return text, partial, nil
}
