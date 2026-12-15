package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"strconv"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	cp "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/session"
	"bletonfc/vscode_tasks_menu/internal/tasks"
)

// Native COLLECT is the ONLY production Collection executor for Agent Chat.
// Requests go through the same /api/patch/paste queue, native Patch Tool
// session, prompt selection, Python collector, ZIP/TXT artifacts and History
// as manually submitted Collection requests. There is no second source reader.
const agentNativeCollectionTextBudget = 96 << 10

// The native COLLECT schema, not the Agent, is authoritative over actions,
// limits, search coverage and large (including decompile/IDA) source files.
// Typed function calls can omit project identity: TaskDeck supplies its exact
// authoritative identity. Any supplied identity must already match. Plain
// text requests must explicitly include BOTH values.
func agentNativeCollectionRequest(raw string, identity patchtool.ProjectIdentity, requireIdentity bool, resolvers ...ucc.PathResolver) ([]byte, error) {
	var err error
	raw, err = agentExpandCollectionToolArguments(raw, resolvers...)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw) > 256<<10 {
		return nil, errors.New("native COLLECT request is empty or exceeds 256 KiB")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	var request map[string]json.RawMessage
	if err := dec.Decode(&request); err != nil {
		return nil, fmt.Errorf("invalid native COLLECT JSON: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("native COLLECT must contain exactly one JSON object")
	}
	if len(request) == 0 {
		return nil, errors.New("native COLLECT request must be a JSON object")
	}
	for key := range request {
		switch key {
		case "id", "title", "project", "ai_context", "actions", "limits":
		default:
			return nil, fmt.Errorf("unexpected native COLLECT field %q", key)
		}
	}
	if err := agentCollectionIdentity(request["project"], identity, requireIdentity); err != nil {
		return nil, err
	}
	if err := ucp.RejectClientBinding([]byte(raw)); err != nil {
		return nil, err
	}
	var actions []json.RawMessage
	if json.Unmarshal(request["actions"], &actions) != nil || len(actions) == 0 {
		return nil, errors.New("native COLLECT requires nonempty actions array")
	}
	bound, _ := json.Marshal(identity)
	request["project"] = bound
	out, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if err := ucp.EnforceBoundProject(out, identity); err != nil {
		return nil, err
	}
	return out, nil
}

// A standalone Collection JSON produced as assistant TEXT is still a pending
// tool request, not a completed answer. Keep recognition separate from schema
// validity: an invalid request must get visible feedback rather than silently
// returning "completed" while the UI shows "AI requested Collection".
func agentNativeCollectionTextRequest(text string, identity patchtool.ProjectIdentity) ([]byte, bool, error) {
	// Never execute commands embedded in prose or arbitrary Python.
	raw := unwrapPasteFence(text)
	if !strings.HasPrefix(raw, "{") || !strings.HasSuffix(raw, "}") {
		return nil, false, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		if strings.Contains(raw, `"actions"`) && strings.Contains(raw, `"project"`) {
			return nil, true, fmt.Errorf("malformed native COLLECT JSON: %w", err)
		}
		return nil, false, nil
	}
	if _, ok := probe["actions"]; !ok {
		return nil, false, nil
	}
	// Both project fields are mandatory for a text-only model response.
	body, err := agentNativeCollectionRequest(raw, identity, true)
	return body, true, err
}

// Queue through the SAME validated native Paste text handler used by humans.
// On failure, do not invoke a fallback file reader or silently replay a run.
func (s *Server) agentQueueNativeCollection(ctx context.Context, body []byte) (patchUploadResult, error) {
	data, err := json.Marshal(patchPasteRequest{Kind: "collect", Name: "agent-collection", Text: string(body)})
	if err != nil {
		return patchUploadResult{}, err
	}
	req := httptest.NewRequest(http.MethodPost, "/api/patch/paste", bytes.NewReader(data)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.patchPaste(w, req)
	if w.Code != http.StatusCreated {
		return patchUploadResult{}, fmt.Errorf("native COLLECT queue refused HTTP %d: %s", w.Code, scrubAIContext(w.Body.String(), 500))
	}
	var receipt patchUploadResult
	if json.Unmarshal(w.Body.Bytes(), &receipt) != nil || receipt.Name == "" || receipt.QueuePath == "" || len(receipt.SHA256) != 64 {
		return patchUploadResult{}, errors.New("native COLLECT queue did not provide a valid package receipt")
	}
	if err := s.agentVerifyQueuedPackage(receipt); err != nil {
		return patchUploadResult{}, err
	}
	return receipt, nil
}

func agentNativeCollectionFinalItem(state session.ProtocolState, name string, index int) (session.ProtocolItemState, bool) {
	for _, item := range state.Items {
		if item.Name != name || strings.ToUpper(item.Kind) != "COLLECT" || item.Index != index || item.RunID == "" {
			continue
		}
		switch strings.ToUpper(item.Status) {
		case "PASS", "FAIL", "INCOMPLETE", "PREFLIGHT_FAIL":
			return item, true
		}
	}
	return session.ProtocolItemState{}, false
}

func agentNativeCollectionArtifacts(state session.ProtocolState, item session.ProtocolItemState) (string, string) {
	var resultZip, resultText string
	for _, a := range state.Artifacts {
		if a.ItemName != item.Name || strings.ToUpper(a.ItemKind) != "COLLECT" || a.Index != item.Index ||
			(a.RunID != "" && a.RunID != item.RunID) {
			continue
		}
		switch a.ArtifactKind {
		case "collect_result_zip":
			if resultZip != "" && resultZip != a.Path {
				return "", ""
			} // ambiguous output identity
			resultZip = a.Path
		case "collect_result_text":
			if resultText != "" && resultText != a.Path {
				return "", ""
			}
			resultText = a.Path
		}
	}
	return resultZip, resultText
}

// Use only verified native COLLECT artifact paths. In particular, an attacker
// cannot ask the Agent to read arbitrary files by fabricating an artifact path.
func agentNativeCollectionArtifactPath(root, relative, ext string) (string, error) {
	if filepath.IsAbs(relative) || strings.Contains(relative, "\\") || relative == "" {
		return "", errors.New("invalid native COLLECT artifact path")
	}
	parts := strings.Split(filepath.ToSlash(filepath.Clean(relative)), "/")
	if len(parts) != 3 || parts[0] != "artifacts" || parts[1] != "patch_tool_code_collections" ||
		!strings.HasPrefix(parts[2], "CODE_COLLECTION_RESULT_") || filepath.Ext(parts[2]) != ext {
		return "", errors.New("artifact is outside native COLLECT output directory")
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	directory := filepath.Join(base, "artifacts", "patch_tool_code_collections")
	for _, check := range []string{filepath.Join(base, "artifacts"), directory, filepath.Join(directory, parts[2])} {
		st, e := os.Lstat(check)
		if e != nil {
			return "", e
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("native COLLECT artifact symlink refused")
		}
	}
	path := filepath.Join(directory, parts[2])
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return "", errors.New("native COLLECT artifact not a regular file")
	}
	return path, nil
}

func agentNativeCollectionManifest(root, relative string, identity patchtool.ProjectIdentity) (string, error) {
	path, err := agentNativeCollectionArtifactPath(root, relative, ".zip")
	if err != nil {
		return "", err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("native COLLECT ZIP unavailable: %w", err)
	}
	defer z.Close()
	for _, entry := range z.File {
		if entry.Name != "COLLECTION_MANIFEST.json" {
			continue
		}
		if entry.UncompressedSize64 > 1<<20 {
			return "", errors.New("native COLLECT manifest too large")
		}
		r, e := entry.Open()
		if e != nil {
			return "", e
		}
		raw, e := io.ReadAll(io.LimitReader(r, (1<<20)+1))
		r.Close()
		if e != nil || len(raw) > 1<<20 {
			return "", errors.New("native COLLECT manifest cannot be read")
		}
		var manifest struct {
			Project patchtool.ProjectIdentity `json:"project_identity"`
			Status  string                    `json:"collection_status"`
		}
		if json.Unmarshal(raw, &manifest) != nil || manifest.Project != identity {
			return "", errors.New("native COLLECT manifest project identity is invalid or mismatched")
		}
		if manifest.Status != "PASS" && manifest.Status != "INCOMPLETE" {
			return "", errors.New("native COLLECT manifest status is not PASS/INCOMPLETE")
		}
		return manifest.Status, nil
	}
	return "", errors.New("native COLLECT ZIP is missing COLLECTION_MANIFEST.json")
}

// The opt-out is passed only by an admitted owner-authorized native source read.
// Diagnostics and unrelated callers retain the default scrubber.
func agentSourceExcerpt(text string, limit int, unmasked bool) string {
 if !unmasked{return scrubAIContext(text,limit)}
 if len(text)>limit{return text[:limit]+"\n[TRUNCATED]"}
 return text
}
func agentNativeCollectionTextExcerpt(root, relative string, unmasked ...bool) (string, bool, error) {
 rawSource:=len(unmasked)>0&&unmasked[0]
	path, err := agentNativeCollectionArtifactPath(root, relative, ".txt")
	if err != nil {
		return "", false, err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return "", false, err
	}
	max := int64(agentNativeCollectionTextBudget)
	const compactReadLimit = int64(16 << 20)
	if st.Size() <= compactReadLimit {
		data, e := io.ReadAll(io.LimitReader(file, compactReadLimit+1))
		if e != nil {
			return "", false, e
		}
		text := strings.ToValidUTF8(string(data), "")
		text, _ = agentchat.NativeCollectionEvidenceCompanion(text)
		if int64(len(text)) <= max {
			return agentSourceExcerpt(text, agentNativeCollectionTextBudget,rawSource), false, nil
		}
		return compactNativeCollectionTextWindow(text,rawSource), true, nil
	}
	// Very large companions remain bounded. Preserve partial raw framing;
	// neither the proof reducer nor the wire projector may guess missing bytes.
	prefix := make([]byte, max/2)
	n, e := io.ReadFull(file, prefix)
	if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
		return "", false, e
	}
	suffix := make([]byte, max/2)
	k, e := file.ReadAt(suffix, st.Size()-int64(len(suffix)))
	if e != nil && e != io.EOF {
		return "", false, e
	}
	combined := strings.ToValidUTF8(string(prefix[:n]), "") + "\n[TRUNCATED: native COLLECT TXT exceeds the bounded read window; full ZIP/TXT preserved in Patch Tool History]\n" + strings.ToValidUTF8(string(suffix[:k]), "")
	return agentSourceExcerpt(combined, agentNativeCollectionTextBudget+256,rawSource), true, nil
}

func compactNativeCollectionTextWindow(text string, unmasked ...bool) string {
 rawSource:=len(unmasked)>0&&unmasked[0]
	max := agentNativeCollectionTextBudget
	if len(text) <= max {
		return agentSourceExcerpt(text,max,rawSource)
	}
	prefix := text[:max/2]
	suffix := text[len(text)-max/2:]
	combined := prefix + "\n[TRUNCATED: requested COLLECT evidence exceeds model budget; full ZIP/TXT preserved in Patch Tool History]\n" + suffix
	return agentSourceExcerpt(combined,max+256,rawSource)
}

func agentNativeCollectionObservation(root string, identity patchtool.ProjectIdentity, nativeSession string,
	item session.ProtocolItemState, zipPath, txtPath string, unmasked ...bool) string {
	outcome := map[string]any{
		"source": "native_patch_tool_collect", "project": identity,
		"native_session_id": nativeSession, "run_id": item.RunID, "request_name": item.Name,
		"native_status": strings.ToUpper(item.Status), "status": "FAILED",
		"failure_reason": scrubAIContext(item.FailureReason, 500),
		"diagnosis_kind": item.DiagnosisKind,
		"result_zip":     zipPath, "result_text": txtPath,
		"evidence_verified": false, "partial_evidence_available": false,
	}
	if len(unmasked)>0&&unmasked[0]{outcome["source_masking"]="OFF"}else{outcome["source_masking"]="ON"}
	if item.RC != nil {
		outcome["rc"] = *item.RC
	}
	if zipPath != "" && txtPath != "" && strings.TrimSuffix(zipPath, ".zip") != strings.TrimSuffix(txtPath, ".txt") {
		outcome["artifact_error"] = "Native COLLECT ZIP/TXT do not share a stem; evidence not accepted"
		zipPath = ""
		txtPath = ""
		outcome["result_zip"] = ""
		outcome["result_text"] = ""
	}
	if zipPath != "" {
		status, err := agentNativeCollectionManifest(root, zipPath, identity)
		if err == nil {
			// rc=3 may be presented as FAIL by an outer wrapper despite a genuine
			// INCOMPLETE native artifact. Never discard the verified partial result.
			outcome["status"] = status
			outcome["evidence_verified"] = true
			outcome["partial_evidence_available"] = status == "INCOMPLETE"
			if status == "PASS" && (strings.ToUpper(item.Status) != "PASS" || item.RC == nil || *item.RC != 0) {
				outcome["status"] = "INCOMPLETE"
				outcome["partial_evidence_available"] = true
				outcome["warning"] = "Native wrapper does not prove a successful complete COLLECT"
			}
			if txtPath == "" {
				outcome["status"] = "INCOMPLETE"
				outcome["partial_evidence_available"] = true
				outcome["warning"] = "Native ZIP exists but the required same-stem TXT companion has not been observed"
			}
		} else {
			outcome["artifact_error"] = scrubAIContext(err.Error(), 240)
		}
	}
	if outcome["evidence_verified"] == true && txtPath != "" && zipPath != "" {
		excerpt, truncated, err := agentNativeCollectionTextExcerpt(root, txtPath,unmasked...)
		if err == nil {
			outcome["text_excerpt"] = excerpt
			outcome["text_excerpt_truncated"] = truncated
			agentNativeAttachAIToolSync(root, zipPath, outcome, truncated)
			if truncated && agentUCEToolEnabled() {
				outcome["uce_coverage_status"] = "UNSEEN_TRUNCATED"
				outcome["uce_next"] = "No new F/H/Q authority from this clipped observation. Use a narrower native COLLECT file/range/head/tail/search action for the required path and lines; do not repeat the same broad request. Full ZIP/TXT stays in native History."
			}
			// The warning also travels on INCOMPLETE results that never
			// reach UCE registration; redaction is not a syntax diagnostic.
			if agentUCEToolEnabled() && agentUCETextHasRedactionForMode(excerpt,outcome["source_masking"]=="OFF") {
				outcome["uce_coverage_status"] = "SOURCE_REDACTED"
				outcome["uce_next"] = agentUCEHiddenSourceAdvice
			} else if agentUCEToolEnabled() && strings.Contains(excerpt, "[UCE SOURCE PROOF UNAVAILABLE]") {
				outcome["uce_coverage_status"] = "SOURCE_PROOF_UNAVAILABLE"
				outcome["uce_next"] = agentUCEMissingProofAdvice
			}
			// Retain full-file and UCE no-truncation gates. CLP20 line
			// novelty uses exact native ZIP reports only when all their
			// bytes survived the companion excerpt.
			if outcome["status"] == "PASS" {
				full, lines := agentNativeReadProofs(root, zipPath, identity)
				if !truncated && len(full) > 0 {
					outcome["native_full_file_reads"] = full
				}
				if truncated {
					visible := lines[:0]
					for _, proof := range lines {
						if cp.NativeLineReportVisible(excerpt, proof.ActionIndex, proof.Type, proof.ReportSHA256) {
							visible = append(visible, proof)
						}
					}
					lines = visible
				}
				if len(lines) > 0 {
					outcome["native_line_reads"] = lines
				}
			}
		} else {
			outcome["text_error"] = scrubAIContext(err.Error(), 240)
			outcome["status"] = "INCOMPLETE"
			outcome["partial_evidence_available"] = true
			outcome["warning"] = "Native ZIP was verified, but its TXT companion could not be safely read"
		}
	}
	if outcome["status"] == "INCOMPLETE" || (outcome["status"] == "PASS" && outcome["text_excerpt_truncated"] == true) {
		outcome["continuation"] = agentchat.NativeCollectionRecoveryGuidance
	} else if outcome["status"] == "FAILED" {
		outcome["continuation"] = "Native COLLECT did not provide a verified result ZIP. Inspect the existing native session/History; do not claim source inspection succeeded."
	}
	body, _ := json.Marshal(outcome)
	return string(body)
}

// Native schema preflight is the SAME Python validate_request_data() that
// the COLLECT engine uses. Do not reproduce the Python rules in Go. The
// preflight reads JSON on stdin; a schema error cannot litter patchs/ with an
// unselectable COLLECT INVALID ZIP.
type agentNativeCollectValidationError struct{ Detail string }

func (e *agentNativeCollectValidationError) Error() string {
	return "COLLECT_SCHEMA_INVALID: " + e.Detail
}

func (s *Server) agentPrevalidateNativeCollect(ctx context.Context, request []byte) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate TaskDeck native runtime: %w", err)
	}
	runtimeSpec, err := patchtool.Resolve(s.Workspace, executable)
	if err != nil {
		return fmt.Errorf("resolve native COLLECT schema runtime: %w", err)
	}
	if runtimeSpec.Kind == patchtool.KindLegacyLauncher {
		return errors.New("native COLLECT schema preflight unavailable in legacy runtime; upgrade bundled Patch Tool rather than queuing an unvalidated Agent ZIP")
	}
	command, argv, err := runtimeSpec.Command(s.Workspace, []string{"validate-collect"})
	if err != nil {
		return err
	}
	limitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(limitCtx, command, argv...)
	cmd.Dir = s.Workspace
	cmd.Stdin = bytes.NewReader(request)
	cmd.Stdout = io.Discard
	var errorText bytes.Buffer
	cmd.Stderr = &errorText
	if err = cmd.Run(); err != nil {
		if e := limitCtx.Err(); e != nil {
			return fmt.Errorf("native COLLECT schema preflight timed out or cancelled: %w", e)
		}
		msg := scrubAIContext(strings.TrimSpace(errorText.String()), 900)
		if msg == "" {
			msg = err.Error()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 && strings.Contains(msg, "COLLECT_SCHEMA_INVALID:") {
			return &agentNativeCollectValidationError{Detail: strings.TrimSpace(strings.TrimPrefix(msg, "COLLECT_SCHEMA_INVALID:"))}
		}
		return fmt.Errorf("native COLLECT schema preflight unavailable: %s", msg)
	}
	return nil
}

// One native run per one model tool call, with exact queue-name/index/run
// binding. Use the SAME direct Python COLLECT worker as the manual Patch Tool
// Parallel COLLECT action, with its normal History, ZIP/TXT and event protocol.
// This avoids an interactive queue-selection prompt, which may contain old
// approved PATCHes or diagnostic-only COLLECT INVALID rows.

// Execution is not a read permission. The two production dispatchers explicitly
// bind the current mutation grant to the native request context.
type collectScriptGrantKey struct{}

func agentCollectHasScript(request []byte) bool {
	var body struct {
		Actions []struct {
			Type      string `json:"type"`
			Execution string `json:"execution"`
		} `json:"actions"`
	}
	if json.Unmarshal(request, &body) != nil {
		return false // native prevalidation rejects malformed requests
	}
	for _, action := range body.Actions {
		if strings.EqualFold(strings.TrimSpace(action.Type), "command") && (action.Execution == "script" || action.Execution == "run") {
			return true
		}
	}
	return false
}

func agentCollectScriptContext(ctx context.Context, granted bool) context.Context {
	return context.WithValue(ctx, collectScriptGrantKey{}, granted)
}

// Only plain numbered source reads can use this opt-out. Commands, database
// operations, search, metadata and mixed action requests stay masked.
func agentSourceOnlyCollection(request []byte)bool{
 var body struct{Actions []struct{Type string `json:"type"`} `json:"actions"`}
 if json.Unmarshal(request,&body)!=nil||len(body.Actions)==0{return false}
 for _,a:=range body.Actions{switch a.Type{case "file","range","head","tail":default:return false}}
 return true
}
func(s *Server) agentSourceMaskDisabled(owner,id string)bool{
 if s.Config.SharedServerEnabled||owner!="local"||id==""{return false}
 store,err:=s.agentChatStore();if err!=nil{return false}
 x,err:=store.Get(id,owner)
 return err==nil&&!x.Archived&&x.Workspace==s.agentOwnerWorkspace()&&x.MaskSensitiveData!=nil&&!*x.MaskSensitiveData
}
func (s *Server) agentRunNativeCollection(ctx context.Context, owner string, request []byte, identity patchtool.ProjectIdentity, agentContextID string) (string, error) {
	var err error
	if agentContextID != "" {
		requestFullSync := agentCollectRequestFullSync(request)
		merged, err := agentMergeCollectAIContext(request, "agent_chat:"+agentContextID, requestFullSync)
		if err != nil {
			return "", err
		}
		request = merged
	}
	if agentUCPCompactCollectEnabled() {
		request, err = ucp.StripBinding(request)
		if err != nil {
			return "", err
		}
	}
	if s.Config.SharedServerEnabled || owner != "local" {
		return "", errors.New("native Agent COLLECT requires an authorized local workspace; shared-server execution is not enabled")
	}
	if agentCollectHasScript(request) && ctx.Value(collectScriptGrantKey{}) != true {
		return "", errors.New("COLLECT script execution requires current Auto execute COLLECT commands authorization; use manual COLLECT queue approval if disabled")
	}
	if s.Sessions == nil {
		return "", errors.New("native Patch Tool session service unavailable")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	// Validate with the authoritative installed Python schema BEFORE
	// publishing an Agent-generated ZIP. Invalid actions become AI feedback
	// rather than accumulating in the shared manual Patch Tool queue.
	if err := s.agentPrevalidateNativeCollect(ctx, request); err != nil {
		return "", err
	}
	releaseIntent, err := s.reserveAgentNativeIntent(ctx, "COLLECT")
	if err != nil {
		return "", err
	}
	defer releaseIntent()
	if err = ctx.Err(); err != nil {
		return "", err
	}
	receipt, err := s.agentQueueNativeCollection(ctx, request)
	if err != nil {
		return "", err
	}
	spec, err := patchCollectExecution(s.Workspace, receipt.Name)
	if err != nil {
		return "", fmt.Errorf("native COLLECT worker unavailable for %s: %w", receipt.Name, err)
	}
	// Manual direct workers report an exact item index. Give this Agent run a
	// cryptographically distinct run_id so only its own final event is accepted.
	var nonce [12]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return "", err
	}
	expectedRunID := "agent_collect_" + hex.EncodeToString(nonce[:])
	nimLocal := "0"
	if !s.Config.SharedServerEnabled {
		nimLocal = "1"
	}
	// Snapshot the explicit owner preference for this worker only. No model
	// argument, process-wide environment mutation or shared-server opt-out.
	ownerOptOut:=s.agentSourceMaskDisabled(owner,agentContextID)
	unmasked:=agentSourceOnlyCollection(request)&&ownerOptOut
	maskEnv:="1";if unmasked{maskEnv="0"}
	if agentContextID!=""{
		mode:="ON";if unmasked{mode="OFF"}
		detail:="effective="+mode+"; owner_opt_out="+strconv.FormatBool(ownerOptOut)+"; numbered_source_only="+strconv.FormatBool(agentSourceOnlyCollection(request))
		s.recordAgentDebugEvent(owner,agentContextID,"","uce_coverage","source_masking.admitted","SOURCE_MASKING_"+mode,detail)
	}
	if err = tasks.ApplyEnvironmentOverrides(&spec, map[string]string{
		"TASKDECK_AGENT_MASK_SOURCE": maskEnv,
		"TASKDECK_NIM_GATEWAY_LOCAL":     nimLocal,
		"TASKDECK_PATCH_PROGRESS_RUN_ID": expectedRunID,
	}); err != nil {
		return "", err
	}
	spec.Label += agentNativeRunLabelSuffix
	meta, err := s.startAgentNativeCollectWaiting(ctx, spec)
	if err != nil {
		return "", fmt.Errorf("native COLLECT not started for %s: %w", receipt.Name, err)
	}
	releaseIntent() // native reservation now protects this worker
	nativeID := meta.ID
	defer func() {
		if ctx.Err() != nil {
			_ = s.Sessions.Stop(nativeID)
		}
	}()
	const index = 1
	provider, ok := s.Sessions.(session.ProtocolStateProvider)
	if !ok {
		return "", errors.New("native COLLECT protocol state is unavailable")
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	var final session.ProtocolItemState
	var found bool
	var finalSeenAt time.Time
	var endedAt time.Time
	for {
		if ctx.Err() != nil {
			// Stop affects the exact read-only native Collection session only.
			_ = s.Sessions.Stop(nativeID)
			return "", ctx.Err()
		}
		state, e := provider.ProtocolState(nativeID)
		if e == nil {
			final, found = agentNativeCollectionFinalItem(state, receipt.Name, index)
			// Reject unrelated or stale event reports, even in the same session.
			if found && final.RunID != expectedRunID {
				found = false
			}
			if found {
				if finalSeenAt.IsZero() {
					finalSeenAt = time.Now()
				}
				z, t := agentNativeCollectionArtifacts(state, final)
				if z != "" && t != "" {
					return s.agentNativeCollectionWithRetirement(ctx, owner, identity, receipt, nativeID, final, z, t, unmasked&&s.agentSourceMaskDisabled(owner,agentContextID)), nil
				}
				// The native item_finished event can precede the two artifact events.
				// Never lose a partial rc=3 artifact because the session closed first.
				if strings.EqualFold(final.Status, "PREFLIGHT_FAIL") ||
					time.Since(finalSeenAt) > 3*time.Second {
					return s.agentNativeCollectionWithRetirement(ctx, owner, identity, receipt, nativeID, final, z, t, unmasked&&s.agentSourceMaskDisabled(owner,agentContextID)), nil
				}
			}
		}
		// A native process may exit without an item_finished event (crash,
		// failed protocol, interrupted queue). Never leave Agent Chat RUNNING
		// indefinitely and never manufacture a successful Collection receipt.
		if meta, exists := s.Sessions.Metadata(nativeID); !exists || !strings.EqualFold(meta.Status, "running") {
			if endedAt.IsZero() {
				endedAt = time.Now()
			}
			if !found && time.Since(endedAt) > 3*time.Second {
				return "", fmt.Errorf("native COLLECT session %s ended without an exact final item for %s; inspect existing Patch Tool History", nativeID, receipt.Name)
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (s *Server) agentNativeCollectionWithRetirement(ctx context.Context, owner string, identity patchtool.ProjectIdentity, receipt patchUploadResult, nativeID string, item session.ProtocolItemState, z, t string, unmasked ...bool) string {
	observed := agentNativeCollectionObservation(s.Workspace, identity, nativeID, item, z, t,unmasked...)
	// A PASS wrapper or verified PASS artifact is never a cleanup candidate,
	// even if the model-facing observation was truncated or missing a TXT.
	switch strings.ToUpper(item.Status) {
	case "FAIL", "PREFLIGHT_FAIL", "INCOMPLETE":
	default:
		return observed
	}
	var out map[string]any
	if json.Unmarshal([]byte(observed), &out) != nil || out["status"] == "PASS" {
		return observed
	}
	retired, err := s.agentRetireFailedQueue(ctx, owner, identity, receipt, "COLLECT", item.RunID)
	if err != nil {
		out["failed_queue_cleanup"] = "retained: " + scrubAIContext(err.Error(), 200)
	} else {
		out["failed_queue_cleanup"] = retired
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return observed
	}
	return string(raw)
}
