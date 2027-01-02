package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type collectManifestProbe struct {
	Format          string                    `json:"format"`
	Version         int                       `json:"format_version"`
	ProjectIdentity patchtool.ProjectIdentity `json:"project_identity"`
	Status          string                    `json:"collection_status"`
	Files           []struct {
		Path        string `json:"path"`
		ArchivePath string `json:"archive_path"`
		Size        int64  `json:"size"`
		SHA256      string `json:"sha256"`
		Generated   bool   `json:"generated"`
		Truncated   bool   `json:"truncated"`
	} `json:"files"`
	Reports []struct {
		Action      int                  `json:"action"`
		ArchivePath string               `json:"archive_path"`
		Truncated   *bool                `json:"truncated"`
		Type        string               `json:"type"`
		LineProof   *nativeLineReadProof `json:"line_proof"`
		NoProofReason string `json:"uce_no_proof_reason"`
		SourceMasking string `json:"source_masking"`
		Snapshot    *struct {
			ArchivePath string `json:"archive_path"`
			Size        int64  `json:"size"`
			SHA256      string `json:"sha256"`
			LocalOnly   bool   `json:"local_only"`
		} `json:"uce_snapshot"`
	} `json:"reports"`
}

// Preserve a source-free redaction explanation on canonical and compact wire.
const agentUCEHiddenSourceAdvice = "Some COLLECT source was masked or withheld by TaskDeck. [REDACTED] and <REDACTED> are display placeholders, not disk bytes or syntax errors. Do not copy, reconstruct, or edit masked rows, guess F-refs, or repeat the same read. Use only delivered F/H/Q refs within their verified coverage; continue other files or ask the owner for a targeted repair."

func agentUCETextHasRedaction(excerpt string)bool{
 return strings.Contains(excerpt,"[UCE SOURCE REDACTED]")||strings.Contains(excerpt,"[REDACTED]")||strings.Contains(excerpt,"<REDACTED")||strings.Contains(excerpt,"[REDACTED PRIVATE KEY]")
}

// In OFF mode, literal marker strings inside numbered source are not
// redaction diagnostics. Trust explicit generated footer lines instead;
// exact snapshot/report verification remains mandatory for edit authority.
func agentUCETextHasRedactionForMode(excerpt string,unmasked bool)bool{
 if !unmasked{return agentUCETextHasRedaction(excerpt)}
 for _,line:=range strings.Split(excerpt,"\n"){
  if strings.HasPrefix(line,"[UCE SOURCE REDACTED]"){return true}
 }
 return false
}
func agentUCEObservationHasRedaction(body map[string]json.RawMessage)bool{
 var excerpt string
 return json.Unmarshal(body["text_excerpt"],&excerpt)==nil&&agentUCETextHasRedactionForMode(excerpt,string(body["source_masking"])=="\"OFF\"")
}

const agentUCEMissingProofAdvice = "Native COLLECT includes an explicit [UCE SOURCE PROOF UNAVAILABLE] reason. Follow that reason for the affected path: retry only for a changed source or smaller report/batch, not a fixed snapshot or encoding limit. Git conflict markers alone do not prevent numbered source proof. Git diff/status is not an F-ref; use a native file/range read for each unmerged path. Reuse only actual delivered refs; do not guess references or infer a syntax error."

func agentUCEObservationHasMissingProof(body map[string]json.RawMessage)bool{
 var excerpt string
 return json.Unmarshal(body["text_excerpt"],&excerpt)==nil&&strings.Contains(excerpt,"[UCE SOURCE PROOF UNAVAILABLE]")
}

// UCE catalogs are part of the same JSON tool observation. Appending free text
// after the JSON would invalidate native receipt parsers and recovery checks.
func withUCECatalog(observed, catalog string) string {
	var body map[string]json.RawMessage
	if json.Unmarshal([]byte(observed), &body) != nil || body == nil {
		return observed
	}
	raw, err := json.Marshal(catalog)
	if err != nil {
		return observed
	}
	body["uce_catalog"] = raw
	// The catalog producer binds the bytes returned by this same helper.
	// A clipped wrapper is not full coverage; complete individually
	// verified entries already admitted by the producer remain usable
	// only over their own rows, after exact historical delivery.
	if string(body["text_excerpt_truncated"])=="true"{
		body["uce_coverage_status"],_=json.Marshal("PARTIAL_CATALOG")
		body["uce_next"],_=json.Marshal("Clipped observation: use only the explicitly returned F/H/Q and their verified rows after delivery; omitted rows remain unseen. For missing rows request one narrower native COLLECT; never assume whole-file coverage.")
	}
	if agentUCEObservationHasRedaction(body){
		body["uce_coverage_status"],_=json.Marshal("PARTIAL_REDACTED_CATALOG")
		body["uce_next"],_=json.Marshal(agentUCEHiddenSourceAdvice)
	}else if agentUCEObservationHasMissingProof(body){
		body["uce_coverage_status"],_=json.Marshal("PARTIAL_SOURCE_PROOF")
		body["uce_next"],_=json.Marshal(agentUCEMissingProofAdvice)
	}
	out, err := json.Marshal(body)
	if err != nil {
		return observed
	}
	return string(out)
}

// A successful native read does not imply a usable UCE catalog. Preserve
// the real receipt and use the existing compact g/h advisory fields; never
// create a reference, fake a delivery binding or alter PASS. Apply only
// when the producer did not return a catalog.
// Only fixed verifier codes and manifest action indices enter provider
// diagnostics. Never expose source bytes, ZIP paths or arbitrary local errors.
type agentUCEProofRejection struct { reasons []string }
func (e *agentUCEProofRejection) Error() string { return "UCE source proof verification rejected: "+strings.Join(e.reasons,"; ") }
func agentUCENativeNoProofReason(code,fallback string)string{
 switch code{
 case "SOURCE_REDACTED","SOURCE_PROTECTED_FILE_TYPE","SOURCE_PRIVATE_KEY","SOURCE_SNAPSHOT_TOO_LARGE","SOURCE_CHANGED_DURING_READ","SOURCE_ENCODING_UNSUPPORTED","SOURCE_BARE_CR_UNSUPPORTED","SOURCE_STAT_UNAVAILABLE","SOURCE_EMPTY_OR_NO_ROWS","REPORT_REDACTED","REPORT_TOO_LARGE","SNAPSHOT_BUDGET_EXHAUSTED","REPORT_TRUNCATED","SNAPSHOT_MISSING","LINE_PROOF_MISSING":
  return code
 default:return fallback
 }
}
func (e *agentUCEProofRejection) add(action int,code string) {
 if len(e.reasons)>=8{return}
 if action>0{code=fmt.Sprintf("action %d: %s",action,code)}
 e.reasons=append(e.reasons,code)
}
func agentUCECollectWithoutCatalog(observed string,projectionErr error)string{
 var body map[string]json.RawMessage
 if json.Unmarshal([]byte(observed),&body)!=nil||body==nil||
  string(body["source"])!="\"native_patch_tool_collect\""||
  string(body["status"])!="\"PASS\""||string(body["evidence_verified"])!="true"{return observed}
 if len(body["uce_catalog"])>0{return observed}
 status:="NO_VERIFIED_REFS"
 advice:="No new editable F/H/Q in this result. A command/search-only result or unmatched source proof is not an edit reference. Reuse existing verified current refs if covered; otherwise request one targeted native read of the exact file and rows. If the same targeted read still returns no ref, report missing UCE evidence rather than guessing IDs or repeating the read."
 if string(body["text_excerpt_truncated"])=="true"{
  status="UNSEEN_TRUNCATED"
  advice="No new editable refs in this clipped result. Request only missing file rows; do not repeat the broad COLLECT. Existing verified current refs retain their own coverage."
 }
 if projectionErr!=nil{
  status="CATALOG_UNAVAILABLE"
  advice="Native COLLECT succeeded, but TaskDeck could not build or bind its UCE catalog. Do not guess refs or repeat the same EDIT/COLLECT. Reuse another already verified current ref if it covers the edit; otherwise report the local catalog failure for diagnosis."
 }
 if agentUCEObservationHasRedaction(body){
  status="SOURCE_REDACTED"
  advice=agentUCEHiddenSourceAdvice
 }else if agentUCEObservationHasMissingProof(body){
  status="SOURCE_PROOF_UNAVAILABLE"
  advice=agentUCEMissingProofAdvice
 }
 if rejected,ok:=projectionErr.(*agentUCEProofRejection);ok&&len(rejected.reasons)>0{
  // Native proof metadata can identify masking even when the excerpt
  // contains no redaction placeholder (e.g. a clipped report).
  if strings.Contains(rejected.Error(),"SOURCE_REDACTED") {
   status="SOURCE_REDACTED"
   advice=agentUCEHiddenSourceAdvice
  }else if status=="CATALOG_UNAVAILABLE"{status="SOURCE_PROOF_UNAVAILABLE"}
  advice+=" Verification: "+strings.Join(rejected.reasons,"; ")+"."
  switch{
  case strings.Contains(rejected.Error(),"REPORT_NOT_DELIVERED")||strings.Contains(rejected.Error(),"PACK_SOURCE_NOT_DELIVERED"):
   advice+=" If clipped, request a smaller numbered range; otherwise inspect the native ZIP/TXT delivery pipeline."
  case strings.Contains(rejected.Error(),"SOURCE_CHANGED_DURING_READ"):
   advice+=" Retry once after the file revision is stable."
  case strings.Contains(rejected.Error(),"REPORT_TOO_LARGE")||strings.Contains(rejected.Error(),"REPORT_TRUNCATED")||strings.Contains(rejected.Error(),"SNAPSHOT_BUDGET_EXHAUSTED"):
   advice+=" Narrow the report or collect one file per request."
  default:
   advice+=" Inspect the stated local verification failure; do not repeat an unchanged read."
  }
 }
 body["uce_coverage_status"],_=json.Marshal(status)
 body["uce_next"],_=json.Marshal(advice)
 b,err:=json.Marshal(body);if err!=nil||len(b)>512<<10{return observed}
 return string(b)
}

// Only an actual untruncated model-facing companion entry can prove delivery.
// Check both exact body and native entry header hash, not just ZIP membership.
func uceCompanionContains(excerpt, member, digest string, raw []byte) bool {
	if !utf8.Valid(raw) || strings.ContainsAny(member, "\r\n") || !validNativeSHA256(digest) {
		return false
	}
	body := string(raw)
	// UTF-8-sig companions decode the BOM; preserve it in the backing bytes.
	texts := []string{body}
	if strings.HasPrefix(body, "\ufeff") {
		texts = append(texts, strings.TrimPrefix(body, "\ufeff"))
	}
	for _, text := range texts {
		needle := "[BEGIN TEXT CONTENT]\n" + text + "\n[END TEXT CONTENT]\n"
		offset := 0
		for {
			at := strings.Index(excerpt[offset:], needle)
			if at < 0 {
				break
			}
			at += offset
			header := excerpt[:at]
			entry := strings.LastIndex(header, "[PTV CLEAR-TEXT ENTRY ")
			if entry >= 0 && at-entry <= 4096 {
				part := header[entry:]
				if strings.Contains(part, "\nPath        : "+member+"\n") && strings.Contains(part, "\nSHA-256     : "+digest+"\n") {
					return true
				}
			}
			offset = at + len(needle)
		}
	}
	return false
}

// uceNativeCompanionContains accepts either the archival companion framing or
// the compact model projection, whose visible path marker and exact body are
// bound to the native manifest digest already verified by the caller.
func uceNativeCompanionContains(excerpt, member, digest string, raw []byte) bool {
	if uceCompanionContains(excerpt, member, digest, raw) {
		return true
	}
	if !utf8.Valid(raw) || strings.ContainsAny(member, "\r\n") || !validNativeSHA256(digest) {
		return false
	}
	body := string(raw)
	texts := []string{body}
	if strings.HasPrefix(body, "\ufeff") {
		texts = append(texts, strings.TrimPrefix(body, "\ufeff"))
	}
	marker := "@" + member + "\n"
	for _, text := range texts {
		needle := marker + text
		if strings.HasPrefix(excerpt, needle) || strings.Contains(excerpt, "\n"+needle) {
			return true
		}
	}
	return false
}

func uceSourceRows(raw []byte) []string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func uceReportMatchesSource(report, source []byte, proof nativeLineReadProof) bool {
	rows := uceSourceRows(source)
	if len(rows) != proof.TotalLines || proof.StartLine < 1 || proof.EndLine > len(rows) || proof.EndLine < proof.StartLine {
		return false
	}
	numbered := strings.Split(string(report), "\n")
	// The native report has ten framing lines including the terminal split
	// element. Express this in terms of the inclusive row count so the
	// independent shape and snapshot validators cannot be misread.
	count := proof.EndLine-proof.StartLine+1
	if len(numbered) != count+10 {
		return false
	}
	width := len(fmt.Sprint(proof.EndLine))
	for n := proof.StartLine; n <= proof.EndLine; n++ {
		if numbered[7+n-proof.StartLine] != fmt.Sprintf("%*d: %s", width, n, rows[n-1]) {
			return false
		}
	}
	return true
}

// Read only the native artifact and the verified model-facing observation.
// Source-only snapshots are emitted by the same native line-reader read; no
// second workspace reader exists here.
func (s *Server) agentProjectUCECollectRefs(owner, sessionID string, identity patchtool.ProjectIdentity, resultZip, observed string) (string, error) {
	if !agentUCEToolEnabled() || resultZip == "" {
		return "", nil
	}
	var receipt struct {
		Source    string `json:"source"`
		Status    string `json:"status"`
		ResultZip string `json:"result_zip"`
		Verified  bool   `json:"evidence_verified"`
		Excerpt   string `json:"text_excerpt"`
		SourceMasking string `json:"source_masking"`
		Truncated *bool  `json:"text_excerpt_truncated"`
	}
	if json.Unmarshal([]byte(observed), &receipt) != nil || receipt.Source != "native_patch_tool_collect" || receipt.Status != "PASS" || !receipt.Verified || receipt.ResultZip != resultZip || receipt.Truncated == nil || receipt.Excerpt == "" {
		return "", nil
	}
	path, err := agentNativeCollectionArtifactPath(s.Workspace, resultZip, ".zip")
	if err != nil {
		return "", err
	}
	status, err := agentNativeCollectionManifest(s.Workspace, resultZip, identity)
	if err != nil || status != "PASS" {
		return "", err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	members := map[string]*zip.File{}
	for _, f := range z.File {
		if members[f.Name] != nil {
			return "", fmt.Errorf("duplicate native ZIP member")
		}
		members[f.Name] = f
	}
	remaining := int64(16 << 20)
	read := func(name string, limit int64) ([]byte, bool) {
		f := members[name]
		if f == nil || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(limit) || f.UncompressedSize64 > uint64(remaining) {
			return nil, false
		}
		in, e := f.Open()
		if e != nil {
			return nil, false
		}
		raw, e := io.ReadAll(io.LimitReader(in, limit+1))
		closeErr := in.Close()
		if e != nil || closeErr != nil || int64(len(raw)) > limit || uint64(len(raw)) != f.UncompressedSize64 {
			return nil, false
		}
		remaining -= int64(len(raw))
		return raw, true
	}
	raw, ok := read("COLLECTION_MANIFEST.json", 1<<20)
	if !ok {
		return "", fmt.Errorf("native manifest unavailable")
	}
	var m collectManifestProbe
	if json.Unmarshal(raw, &m) != nil || m.Format != "python-patch-tool-code-collection" || m.Version != 3 || m.ProjectIdentity != identity || m.Status != "PASS" {
		return "", fmt.Errorf("invalid native manifest")
	}
	type evidence struct {
		raw      []byte
		coverage uce.Coverage
	}
	sources := map[string]evidence{}
	conflicted := map[string]bool{}
	rejected := &agentUCEProofRejection{}
	// Pack entries are source snapshots only if their exact bytes were shown.
	for _, item := range m.Files {
		if item.Generated {continue}
		if item.Truncated || item.ArchivePath != "files/"+item.Path || !validNativeSHA256(item.SHA256) || item.Size < 0 || item.Size > 8<<20 {
			rejected.add(0,"PACK_SOURCE_METADATA_OR_LIMIT")
			continue
		}
		data, ok := read(item.ArchivePath, 8<<20)
		if !ok || int64(len(data)) != item.Size || uce.DigestString(string(data)) != item.SHA256 || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			rejected.add(0,"PACK_SOURCE_BYTES_UNVERIFIED")
			continue
		}
		if uceNativeCompanionContains(receipt.Excerpt, item.ArchivePath, item.SHA256, data) {
			if conflicted[item.Path] {
				continue
			}
			if prior, ok := sources[item.Path]; ok && prior.coverage.Digest != item.SHA256 {
				delete(sources, item.Path)
				conflicted[item.Path] = true
				continue
			}
			sources[item.Path] = evidence{data, uce.Coverage{ProofVersion: 1, Full: true, Digest: item.SHA256}}
		}else{
			rejected.add(0,"PACK_SOURCE_NOT_DELIVERED")
		}
	}
	// Numbered line reports may authorize only the exact shown line range.
	for _, report := range m.Reports {
		switch report.Type{case "file","range","head","tail":default:continue}
		if report.Truncated == nil || *report.Truncated || report.Action < 1 {
			rejected.add(report.Action,agentUCENativeNoProofReason(report.NoProofReason,"REPORT_TRUNCATED_OR_METADATA_INVALID"));continue
		}
		if report.LineProof == nil {
			reason:=agentUCENativeNoProofReason(report.NoProofReason,"LINE_PROOF_MISSING")
			if report.SourceMasking=="ON"||report.SourceMasking=="OFF"{reason+=" (worker masking="+report.SourceMasking+")"}
			rejected.add(report.Action,reason);continue
		}
		if report.Snapshot == nil {
			reason:=agentUCENativeNoProofReason(report.NoProofReason,"SNAPSHOT_MISSING")
			if report.SourceMasking=="ON"||report.SourceMasking=="OFF"{reason+=" (worker masking="+report.SourceMasking+")"}
			rejected.add(report.Action,reason);continue
		}
		if report.ArchivePath != fmt.Sprintf("reports/%03d_%s.md", report.Action, report.Type) {
			rejected.add(report.Action,"REPORT_PATH_MISMATCH");continue
		}
		meta := report.Snapshot
		if !meta.LocalOnly || meta.ArchivePath != fmt.Sprintf("uce_snapshots/%03d.raw", report.Action) || meta.SHA256 != report.LineProof.SourceRevisionSHA256 || meta.Size < 0 || meta.Size > 1<<20 {
			rejected.add(report.Action,"SNAPSHOT_METADATA_MISMATCH");continue
		}
		body, ok := read(report.ArchivePath, nativeFullFileReportBudget)
		if !ok {
			rejected.add(report.Action,"REPORT_BYTES_UNAVAILABLE");continue
		}
		proof := *report.LineProof
		proof.ActionIndex = report.Action
		proof, ok = validateNativeLineReport(body, report.Type, proof,receipt.SourceMasking=="OFF"&&report.SourceMasking=="OFF")
		if !ok {
			rejected.add(report.Action,"REPORT_FORMAT_OR_DIGEST_MISMATCH");continue
		}
		if !uceNativeCompanionContains(receipt.Excerpt, report.ArchivePath, proof.ReportSHA256, body) {
			rejected.add(report.Action,"REPORT_NOT_DELIVERED");continue
		}
		data, ok := read(meta.ArchivePath, 1<<20)
		if !ok || int64(len(data)) != meta.Size || uce.DigestString(string(data)) != meta.SHA256 || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			rejected.add(report.Action,"SNAPSHOT_BYTES_UNVERIFIED");continue
		}
		if !uceReportMatchesSource(body,data,proof) {
			rejected.add(report.Action,"REPORT_SNAPSHOT_ROWS_MISMATCH");continue
		}
		if conflicted[proof.Path] {
			continue
		}
		previous, exists := sources[proof.Path]
		if exists && previous.coverage.Digest != meta.SHA256 {
			// Conflicting revisions must not union coverage. Keep no authority.
			rejected.add(report.Action,"SOURCE_REVISION_CONFLICT")
			delete(sources, proof.Path)
			conflicted[proof.Path] = true
			continue
		}
		cov := uce.Coverage{ProofVersion: 1, Digest: meta.SHA256, Full: proof.StartLine == 1 && proof.EndLine == proof.TotalLines, Ranges: []uce.Span{{Start: proof.StartLine, End: proof.EndLine}}}
		if exists {
			cov.Full = cov.Full || previous.coverage.Full
			cov.Ranges = append(previous.coverage.Ranges, cov.Ranges...)
		}
		sources[proof.Path] = evidence{data, cov}
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", err
	}
	var catalog strings.Builder
	catalog.WriteString("UCE refs (immutable; delivered coverage only):\n")
	refs := map[string]uce.Ref{}
	var catalogRefs []uce.Ref
	if uceCommandEntries := reg.Catalog(scope, 256); len(uceCommandEntries) > 0 {
		for _, entry := range uceCommandEntries {
			if entry.Kind == "command" && len(entry.Argv) > 0 {
				fmt.Fprintf(&catalog, "%s command=%s\n", entry.Ref.String(), strings.Join(entry.Argv, " "))
			}
		}
	}
	paths := make([]string, 0, len(sources))
	for p := range sources {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		e := sources[p]
		ref, err := reg.Register(scope, uce.RefFile, p, e.raw, e.coverage, "native_collect", resultZip, false)
		if err != nil {
			return "", err
		}
		refs[p] = ref
		catalogRefs = append(catalogRefs, ref)
		if e.coverage.Full {
			fmt.Fprintf(&catalog, "%s %s full lines=%d\n", ref.String(), p, len(uceSourceRows(e.raw)))
		} else {
			fmt.Fprintf(&catalog, "%s %s seen=", ref.String(), p)
			for i, span := range e.coverage.Ranges {
				if i > 0 {
					catalog.WriteByte(',')
				}
				fmt.Fprintf(&catalog, "%d:%d", span.Start, span.End)
			}
			catalog.WriteByte('\n')
		}
	}
	// Emit a small number of AST-backed H refs from exactly the same
	// immutable native snapshot. Never use a symbol name or report alone.
	// Unsupported or partially seen declarations retain F range fallback.
	handleBudget := 32
	for _, p := range paths {
		if handleBudget == 0 {
			break
		}
		e := sources[p]
		if !strings.HasSuffix(p, ".go") {
			continue
		}
		blocks, blockErr := uce.VerifiedGoBlocks(p, e.raw, e.coverage, handleBudget)
		if blockErr != nil {
			continue
		}
		for _, block := range blocks {
			h, allocErr := reg.AllocateRecord(scope, uce.RefHandle, uce.RegisteredRef{Kind: "symbol", Path: p, FullSHA256: e.coverage.Digest, Origin: "native_collect_symbol", Receipt: resultZip, Language: "go", SymbolName: block.Name, ProfileID: refs[p].String(), Matches: map[string][]uce.Span{p: {block.Span}}})
			if allocErr != nil {
				continue
			}
			catalogRefs = append(catalogRefs, h)
			fmt.Fprintf(&catalog, "%s %s %s %d:%d\n", h.String(), refs[p].String(), block.Name, block.Span.Start, block.Span.End)
			handleBudget--
		}
	}
	// A search handle requires pinned F backing from this same native receipt.
	// Legacy Q records without such bindings are deliberately not authoritative.
	for _, report := range m.Reports {
		if report.Truncated == nil || *report.Truncated || report.Type != "search" || report.Action < 1 || report.ArchivePath != fmt.Sprintf("reports/%03d_search.md", report.Action) {
			continue
		}
		body, ok := read(report.ArchivePath, nativeFullFileReportBudget)
		if !ok {
			continue
		}
		digest := uce.DigestString(string(body))
		if !uceNativeCompanionContains(receipt.Excerpt, report.ArchivePath, digest, body) {
			continue
		}
		query, pattern, regexMode, exact, complete := parseUCECollectSearchReport(string(body))
		if !exact || !complete || query == "" {
			continue
		}
		snapshotBytes := map[string][]byte{}
		for path, e := range sources {
			if e.coverage.Full {
				snapshotBytes[path] = e.raw
			}
		}
		spans, verified := verifyUCECollectMatches(string(body), query, regexMode, snapshotBytes)
		if !verified || len(spans) == 0 {
			continue
		}
		bindings := map[string]uce.Ref{}
		safe := true
		for path, rs := range spans {
			e, ok := sources[path]
			if !ok || !e.coverage.Full {
				safe = false
				break
			}
			for _, span := range rs {
				if span.Start < 1 || span.End < span.Start || span.End > len(uceSourceRows(e.raw)) {
					safe = false
					break
				}
			}
			bindings[path] = refs[path]
		}
		if !safe {
			continue
		}
		q, err := reg.AllocateRecord(scope, uce.RefSearch, uce.RegisteredRef{Kind: "search", FullSHA256: digest, Origin: "native_collect_search", Receipt: resultZip, SearchLiteral: query, SearchPattern: pattern, SearchRegex: regexMode, Matches: spans, SourceRefs: bindings, Complete: true})
		if err != nil {
			return "", err
		}
		catalogRefs = append(catalogRefs, q)
		fmt.Fprintf(&catalog, "%s search files=%d\n", q.String(), len(bindings))
	}
	text := strings.TrimSpace(catalog.String())
	if len(catalogRefs) == 0 {
		if len(rejected.reasons)>0{return "",rejected}
		return "", nil
	}
	final := withUCECatalog(observed, text)
	if len(text) > 64<<10 || len(final) > 512<<10 {
		rejected.add(0,"CATALOG_OUTPUT_LIMIT");return "",rejected
	}
	bindings := []uce.ObservationBinding{{ObservationSHA256: uce.DigestString(final), CatalogSHA256: uce.DigestString(text)}}
	if compact, ok := agentchat.CompactNativeCollectionObservation(final); ok {
		bindings = append(bindings, uce.ObservationBinding{ObservationSHA256: uce.DigestString(compact), CatalogSHA256: uce.DigestString(text)})
	}
	for _, binding := range bindings {
		if err = reg.BindNativeObservation(scope, resultZip, catalogRefs, binding); err != nil {
			return "", err
		}
	}
	return text, nil
}
