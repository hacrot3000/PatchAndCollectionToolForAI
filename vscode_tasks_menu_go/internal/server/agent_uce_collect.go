package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type collectManifestProbe struct {
	ProjectIdentity patchtool.ProjectIdentity `json:"project_identity"`
	Status          string                    `json:"collection_status"`
	Files           []struct {
		Path        string `json:"path"`
		ArchivePath string `json:"archive_path"`
		Size        int64  `json:"size"`
		Truncated   bool   `json:"truncated"`
		Lines       int    `json:"line_count"`
	} `json:"files"`
	Reports []struct {
		ArchivePath string `json:"archive_path"`
		Truncated   bool   `json:"truncated"`
		Type        string `json:"type"`
		Title       string `json:"title"`
		LineProof   struct {
			StartLine int `json:"start_line"`
			EndLine   int `json:"end_line"`
		} `json:"line_proof"`
	} `json:"reports"`
}

// agentProjectUCECollectRefs reads ONLY an already verified native COLLECT
// result ZIP. It registers immutable F handles for files whose exact bytes
// are in that artifact and whose delivery was not truncated. The model-visible
// catalog is compact; the artifact remains in native History.
func (s *Server) agentProjectUCECollectRefs(owner, sessionID string, identity patchtool.ProjectIdentity, resultZip string) (string, error) {
	if !agentUCEToolEnabled() || resultZip == "" {
		return "", nil
	}
	path, err := agentNativeCollectionArtifactPath(s.Workspace, resultZip, ".zip")
	if err != nil {
		return "", err
	}
	status, err := agentNativeCollectionManifest(s.Workspace, resultZip, identity)
	if err != nil {
		return "", err
	}
	if status != "PASS" {
		return "", nil
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var manifestRaw []byte
	for _, f := range zr.File {
		if f.Name != "COLLECTION_MANIFEST.json" {
			continue
		}
		if f.UncompressedSize64 > 1<<20 {
			return "", fmt.Errorf("COLLECT manifest too large for UCE projection")
		}
		r, err := f.Open()
		if err != nil {
			return "", err
		}
		manifestRaw, err = io.ReadAll(io.LimitReader(r, 1<<20+1))
		r.Close()
		if err != nil || len(manifestRaw) > 1<<20 {
			return "", fmt.Errorf("COLLECT manifest unreadable")
		}
	}
	if len(manifestRaw) == 0 {
		return "", fmt.Errorf("COLLECT manifest missing for UCE projection")
	}
	var manifest collectManifestProbe
	if json.Unmarshal(manifestRaw, &manifest) != nil || manifest.ProjectIdentity != identity {
		return "", fmt.Errorf("invalid COLLECT manifest for UCE projection")
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", err
	}
	var catalog strings.Builder
	reportHandles := map[string]bool{}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		if f.UncompressedSize64 > 8<<20 {
			continue
		}
		for _, item := range manifest.Files {
			if f.Name != item.ArchivePath || item.Truncated {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return "", err
			}
			b, err := io.ReadAll(io.LimitReader(r, 8<<20+1))
			r.Close()
			if err == nil && len(b) <= 8<<20 {
				entries[item.Path] = b
			}
		}
		for _, report := range manifest.Reports {
			if f.Name != report.ArchivePath || report.Truncated || f.UncompressedSize64 > 1<<20 {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return "", err
			}
			raw, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
			r.Close()
			if err != nil || len(raw) > 1<<20 {
				continue
			}
			if strings.Contains(report.Type, "search") {
				if query, pattern, regex, exact, complete := parseUCECollectSearchReport(string(raw)); exact && complete {
					_, err := reg.AllocateRecord(scope, uce.RefSearch, uce.RegisteredRef{Kind: "search", Path: "", FullSHA256: uce.DigestString(string(raw)), Coverage: uce.Coverage{Full: true}, Origin: "native_collect_search", Receipt: resultZip, SearchLiteral: query, SearchPattern: pattern, SearchRegex: regex, Matches: parseUCECollectMatchSpans(string(raw)), Complete: true})
					if err != nil {
						return "", err
					}
					continue
				}
			}
			if strings.Contains(report.Type, "symbol") && report.LineProof.StartLine > 0 {
				path := uceCollectSourcePath(report.Title, string(raw))
				if data := entries[path]; len(data) > 0 {
					targetRef, err := reg.Register(scope, uce.RefFile, path, data, uce.Coverage{Full: true, Digest: uce.DigestString(string(data))}, "native_collect_symbol_target", resultZip, false)
					if err != nil {
						return "", err
					}
					ref, err := reg.AllocateRecord(scope, uce.RefHandle, uce.RegisteredRef{Kind: "symbol", Path: path, FullSHA256: uce.DigestString(string(data)), Bytes: len(data), Coverage: uce.Coverage{Full: true, Ranges: []uce.Span{{Start: report.LineProof.StartLine, End: report.LineProof.EndLine}}, Digest: uce.DigestString(string(data))}, Origin: "native_collect_symbol", Receipt: resultZip, Matches: map[string][]uce.Span{path: {{Start: report.LineProof.StartLine, End: report.LineProof.EndLine}}}, ProfileID: targetRef.String()})
					if err != nil {
						return "", err
					}
					reportHandles[path] = true
					fmt.Fprintf(&catalog, "%s %s lines=%d:%d sha=%s\n", ref.String(), path, report.LineProof.StartLine, report.LineProof.EndLine, uce.DigestString(string(data))[:12])
				}
			}
		}
	}
	paths := make([]string, 0, len(entries))
	for p := range entries {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if catalog.Len() == 0 {
		catalog.WriteString("UCE refs (immutable):\n")
	}
	for _, p := range paths {
		if reportHandles[p] {
			continue
		}
		coverage := uce.Coverage{Full: true, Digest: uce.DigestString(string(entries[p]))}
		ref, err := reg.Register(scope, uce.RefFile, p, entries[p], coverage, "native_collect", resultZip, false)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&catalog, "%s %s lines=%d sha=%s\n", ref.String(), p, strings.Count(string(entries[p]), "\n")+1, uce.DigestString(string(entries[p]))[:12])
	}
	return strings.TrimSpace(catalog.String()), nil
}
