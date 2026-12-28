package server

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
)

const maxPatchPasteBytes = 8 << 20

type patchPasteRequest struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Text string `json:"text"`
}

var patchPasteSlugRE = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// unwrapPasteFence allows a text-only AI to wrap its entire response in one
// Markdown code fence without including that fence in the executable payload.
func unwrapPasteFence(input string) string {
	s := strings.TrimSpace(strings.TrimPrefix(input, "\ufeff"))
	if !strings.HasPrefix(s, "```") {
		return s
	}
	line := strings.IndexByte(s, '\n')
	if line < 0 || !strings.HasSuffix(s, "```") {
		return s
	}
	inner := strings.TrimSpace(s[line+1 : len(s)-3])
	if strings.Contains(inner, "```") {
		return s
	}
	return inner
}

// describePasteJSONError retains the validator's error and adds a location in
// the JSON payload (after removing a fence or extracting a COLLECT literal).
// Never include the entire source or the workspace's expected identity.
func describePasteJSONError(prefix string, data []byte, err error) error {
 var syntax *json.SyntaxError
 var field *json.UnmarshalTypeError
 var offset int64
 var context string
 switch {
 case errors.As(err, &syntax):
  offset = syntax.Offset
  if strings.Contains(syntax.Error(), "unexpected end") {
   offset = int64(len(data)) + 1
  }
 case errors.As(err, &field):
  offset = field.Offset
  if field.Field != "" {
   context = fmt.Sprintf("; field %q expects %s", field.Field, field.Type)
  }
 default:
  return fmt.Errorf("%s: %w", prefix, err)
 }
 // Go's JSON offsets are one-based byte positions. EOF is one byte past
 // the input; type errors locate the vicinity of the value, not its start.
 if offset < 1 || offset > int64(len(data))+1 {
  return fmt.Errorf("%s: %w%s", prefix, err, context)
 }
 before := data[:int(offset)-1]
 line := bytes.Count(before, []byte{'\n'}) + 1
 column := utf8.RuneCount(before[bytes.LastIndexByte(before, '\n')+1:]) + 1
 return fmt.Errorf("%s: %w%s (JSON payload near line %d, column %d, byte offset %d, one-based)", prefix, err, context, line, column, offset)
}

// Detect public manual paste formats. Explicit internal
// callers keep their existing kind, including compiler-bound UCE packages.
// Never fall back to executable Python when JSON or COLLECT is malformed.
func detectPatchPasteKind(input string) (string, error) {
 text := unwrapPasteFence(input)
 if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
  var object map[string]json.RawMessage
  if err := json.Unmarshal([]byte(text), &object); err != nil {
   return "", describePasteJSONError("invalid paste JSON; expected one JSON object", []byte(text), err)
  }
  if object == nil {
   return "", fmt.Errorf("paste requires one valid JSON object")
  }
  if err := ucc.ValidateUniqueJSON(text); err != nil { return "", fmt.Errorf("invalid paste JSON: %w", err) }
  kinds := []struct{ field, kind string }{{"files","patch-ops"},{"actions","collect"},{"c","collect-ucc"},{"post_patch","patch-manifest"},{"e","unsupported-uce"}}
  kind := ""
  var matches []string
  for _, candidate := range kinds {
   if _, exists := object[candidate.field]; exists {
    kind = candidate.kind
    matches = append(matches, candidate.field)
   }
  }
  if len(matches) > 1 {
   return "", fmt.Errorf("ambiguous paste: multiple payload formats (%s); submit exactly one format", strings.Join(matches, ", "))
  }
  if kind == "unsupported-uce" { return "", fmt.Errorf("raw UCE requires conversation-scoped verified references; use project-bound Compact OPS from the external AI Pack") }
  var typ string
  _ = json.Unmarshal(object["type"], &typ)
  if typ == "taskdeck_command_request" || object["blocks"] != nil {
   return "", fmt.Errorf("reviewed shell requests require Agent Chat review; for eligible commands use project-bound UCC cmd or command-only manifest")
  }
  if kind != "" { return kind, nil }
  return "", fmt.Errorf("unrecognized JSON paste: expected files, actions, c or command-only post_patch")
 }
 if regexp.MustCompile(`(?m)^\s*COLLECT_REQUEST_JSON\s*=`).MatchString(text) {
  return "collect", nil
 }
 if regexp.MustCompile(`(?m)^\s*#\s*TASKDECK_PROJECT_KEY:\s*\S+\s*$`).MatchString(text) &&
    regexp.MustCompile(`(?m)^\s*#\s*TASKDECK_PROJECT_ID:\s*\S+\s*$`).MatchString(text) {
  return "patch-python", nil
 }
 return "", fmt.Errorf("unrecognized paste: expected project-bound Compact OPS, UCC, COLLECT, command-only manifest, or manual Python")
}

func patchPasteSlug(value string) string {
	value = patchPasteSlugRE.ReplaceAllString(strings.TrimSpace(value), "-")
	value = strings.Trim(value, "-_")
	if len(value) > 48 {
		value = value[:48]
	}
	if value == "" {
		value = "text"
	}
	return value
}

func parsePastedCollectJSON(input string) ([]byte, error) {
	text := unwrapPasteFence(input)
	if !strings.HasPrefix(text, "{") {
		// Python is never executed for COLLECT. Only a declared literal is read.
		assignment := regexp.MustCompile(`(?m)^\s*COLLECT_REQUEST_JSON\s*=`)
		loc := assignment.FindStringIndex(text)
		if loc == nil {
			return nil, fmt.Errorf("COLLECT requires JSON or a Python COLLECT_REQUEST_JSON triple-quoted literal; arbitrary Python is not executed")
		}
		expression := strings.TrimSpace(text[loc[1]:])
		expression = strings.TrimPrefix(expression, "r")
		expression = strings.TrimPrefix(expression, "R")
		var quote string
		if strings.HasPrefix(expression, "\"\"\"") {
			quote = "\"\"\""
		} else if strings.HasPrefix(expression, "'''") {
			quote = "'''"
		} else {
			return nil, fmt.Errorf("COLLECT_REQUEST_JSON must use triple quotes")
		}
		expression = expression[len(quote):]
		end := strings.Index(expression, quote)
		if end < 0 {
			return nil, fmt.Errorf("unclosed COLLECT_REQUEST_JSON literal")
		}
		text = expression[:end]
	}
	if !utf8.ValidString(text) || len(text) > maxPatchPasteBytes {
		return nil, fmt.Errorf("COLLECT text must be UTF-8 within 8 MiB")
	}
	return []byte(text), nil
}

func ensurePastedIdentity(project json.RawMessage, identity patchtool.ProjectIdentity) error {
	var found struct {
		Key string `json:"key"`
		ID  string `json:"id"`
	}
	if len(project) == 0 || string(project) == "null" {
		return fmt.Errorf("missing project.key/project.id; copy both values from the current AI Pack")
	}
	if err := json.Unmarshal(project, &found); err != nil {
		return fmt.Errorf("invalid project identity (project.key and project.id must be strings): %w", err)
	}
	var missing, mismatched []string
	if found.Key == "" {
		missing = append(missing, "project.key")
	} else if found.Key != identity.Key {
		mismatched = append(mismatched, "project.key")
	}
	if found.ID == "" {
		missing = append(missing, "project.id")
	} else if found.ID != identity.ID {
		mismatched = append(mismatched, "project.id")
	}
	if len(missing) > 0 || len(mismatched) > 0 {
		var details []string
		if len(missing) > 0 {
			details = append(details, "missing "+strings.Join(missing, ", "))
		}
		if len(mismatched) > 0 {
			details = append(details, "mismatched "+strings.Join(mismatched, ", "))
		}
		return fmt.Errorf("project identity does not match this TaskDeck workspace (%s); copy both values from the current AI Pack", strings.Join(details, "; "))
	}
	return nil
}

// Manual UCC has no conversation registry. Require the external project
// identity and resolve only literal paths/aliases declared in this program.
// Native queue preflight and operator approval remain mandatory.
func pastedUCCPackage(input string, identity patchtool.ProjectIdentity, name string) ([]byte, error) {
 text := unwrapPasteFence(input)
 if err := ucc.ValidateUniqueJSON(text); err != nil { return nil, err }
 dec := json.NewDecoder(strings.NewReader(text))
 dec.DisallowUnknownFields()
 var req struct {
  Project json.RawMessage `json:"project"`
  C string `json:"c"`
  Limits map[string]any `json:"limits,omitempty"`
 }
 if err := dec.Decode(&req); err != nil { return nil, describePasteJSONError("invalid manual UCC", []byte(text), err) }
 var extra any
 if dec.Decode(&extra) != io.EOF { return nil, fmt.Errorf("manual UCC requires one JSON object") }
 if err := ensurePastedIdentity(req.Project, identity); err != nil { return nil, err }
 compiled, err := ucc.CompileRequest(req.C)
 if err != nil { return nil, fmt.Errorf("manual UCC: %s",ucc.FormatRepairHint(err)) }
 rejectRef := func(string)(string,error){return "",fmt.Errorf("manual UCC cannot resolve conversation references; use literal project paths")}
 compiled, err = ucc.ResolveActionPathsWithOptions(compiled,ucc.ResolveOptions{Dir:rejectRef,Current:rejectRef})
 if err != nil { return nil,err }
 compiled,err = ucc.MergeLimits(compiled,req.Limits)
 if err != nil {return nil,err}
 var native map[string]json.RawMessage
 if err = json.Unmarshal(compiled,&native);err!=nil{return nil,err}
 native["project"],err=json.Marshal(identity)
 if err!=nil{return nil,err}
 data,err:=json.Marshal(native)
 if err!=nil{return nil,err}
 return pastedCollectionPackage(data,identity,name)
}

func pastedCollectionPackage(data []byte, identity patchtool.ProjectIdentity, name string) ([]byte, error) {
	var request struct {
		Project json.RawMessage   `json:"project"`
		Actions []json.RawMessage `json:"actions"`
	}
	if err := json.Unmarshal(data, &request); err != nil {
		return nil, describePasteJSONError("invalid COLLECT JSON", data, err)
	}
	if err := ensurePastedIdentity(request.Project, identity); err != nil {
		return nil, err
	}
	if len(request.Actions) == 0 {
		return nil, fmt.Errorf("COLLECT requires at least one action in the top-level actions array; use the action schema from the current AI Pack")
	}
	var packed bytes.Buffer
	zw := zip.NewWriter(&packed)
	member, err := zw.Create("CODE_COLLECTION_REQUEST_" + name + ".json")
	if err != nil {
		return nil, err
	}
	if _, err = member.Write(data); err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

func pastedPythonPackage(src string, identity patchtool.ProjectIdentity, name string) ([]byte, error) {
	src = unwrapPasteFence(src)
	if !utf8.ValidString(src) || len(src) > maxPatchPasteBytes {
		return nil, fmt.Errorf("PATCH Python must be UTF-8 within 8 MiB")
	}
	if strings.TrimSpace(src) == "" || strings.ContainsRune(src, 0) {
		return nil, fmt.Errorf("PATCH Python is empty or contains NUL")
	}
	// Both identity declarations are mandatory and must match the active workspace.
	for _, pair := range []struct{ key, expected string }{
		{"TASKDECK_PROJECT_KEY:", identity.Key}, {"TASKDECK_PROJECT_ID:", identity.ID},
	} {
		header := regexp.MustCompile(`(?m)^\s*#\s*` + pair.key + `\s*(\S+)\s*$`)
		foundHeaders := header.FindAllStringSubmatch(src, -1)
		if len(foundHeaders) == 0 {
			return nil, fmt.Errorf("Python is missing # %s <active value> header from the AI Pack", pair.key)
		}
		for _, found := range foundHeaders {
			if found[1] != pair.expected {
				return nil, fmt.Errorf("Python %s header does not match this project", pair.key)
			}
		}
	}
	manifest := map[string]any{
		"schema_version": 1,
		"project":        map[string]string{"key": identity.Key, "id": identity.ID},
		"patch":          map[string]string{"id": fmt.Sprintf("cleartext-%s-%d", name, time.Now().UTC().UnixNano()), "summary": "Text-only AI Python PATCH; review before execution"},
	}
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	var packed bytes.Buffer
	zw := zip.NewWriter(&packed)
	for _, entry := range []struct {
		path string
		data []byte
	}{
		{"PATCH_TOOL_MANIFEST.json", append(manifestBytes, '\n')},
		{"entrypoint.py", []byte(src)},
	} {
		f, err := zw.Create(entry.path)
		if err != nil {
			return nil, err
		}
		if _, err = f.Write(entry.data); err != nil {
			return nil, err
		}
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// pastedUCEPackage accepts only a compiler-produced data-only ZIP envelope.
// No source text, Python or command can enter through this lane.
func pastedUCEPackage(envelope string, identity patchtool.ProjectIdentity) ([]byte, error) {
	if !strings.HasPrefix(envelope, "UCE1:") {
		return nil, fmt.Errorf("UCE paste requires a UCE1: envelope")
	}
	data, err := hex.DecodeString(strings.TrimPrefix(envelope, "UCE1:"))
	if err != nil || len(data) == 0 || len(data) > maxPatchPasteBytes {
		return nil, fmt.Errorf("invalid or oversized UCE package envelope")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid UCE package ZIP: %w", err)
	}
	var manifestRaw, opsRaw []byte
	for _, f := range zr.File {
		if f.UncompressedSize64 > 8<<20 {
			return nil, fmt.Errorf("UCE package member too large")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, 8<<20+1))
		r.Close()
		if err != nil || len(b) > 8<<20 {
			return nil, fmt.Errorf("UCE package member cannot be read")
		}
		switch f.Name {
		case "PATCH_TOOL_MANIFEST.json":
			manifestRaw = b
		case "PATCH_TOOL_OPS.json":
			opsRaw = b
		default:
			return nil, fmt.Errorf("unexpected UCE package member %q", f.Name)
		}
	}
	if len(manifestRaw) == 0 || len(opsRaw) == 0 {
		return nil, fmt.Errorf("UCE package is missing manifest or OPS document")
	}
	var manifest struct {
		Project patchtool.ProjectIdentity `json:"project"`
	}
	if json.Unmarshal(manifestRaw, &manifest) != nil || manifest.Project != identity {
		return nil, fmt.Errorf("UCE package project identity mismatch")
	}
	var ops struct {
		Ops []map[string]any `json:"ops"`
	}
	if json.Unmarshal(opsRaw, &ops) != nil || len(ops.Ops) == 0 {
		return nil, fmt.Errorf("UCE package OPS document is invalid")
	}
	for _, op := range ops.Ops {
		kind, _ := op["kind"].(string)
		if kind != "uce_write" && kind != "uce_remove" {
			return nil, fmt.Errorf("UCE package contains a non-data-only operation")
		}
	}
	return data, nil
}

// patchPaste only packages already supplied source text. It does not evaluate
// pasted Python, change project source, or bypass the normal queue/preflight.
func (s *Server) patchPaste(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// JSON-escaped Unicode may be much larger than the decoded UTF-8 payload.
	r.Body = http.MaxBytesReader(w, r.Body, 4*maxPatchPasteBytes+4096)
	defer r.Body.Close()
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
		http.Error(w, "JSON Content-Type required", http.StatusUnsupportedMediaType)
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var request patchPasteRequest
	if err := dec.Decode(&request); err != nil {
		http.Error(w, "invalid paste request: "+err.Error(), http.StatusBadRequest)
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		http.Error(w, "exactly one paste request is required", http.StatusBadRequest)
		return
	}
	if !utf8.ValidString(request.Text) || len(request.Text) == 0 || len(request.Text) > maxPatchPasteBytes {
		http.Error(w, "paste must contain valid UTF-8 text within 8 MiB", http.StatusBadRequest)
		return
	}
	if request.Kind == "" || request.Kind == "auto" {
		kind, err := detectPatchPasteKind(request.Text)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		request.Kind = kind
	}
	identity, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil {
		http.Error(w, "project identity unavailable: "+err.Error(), http.StatusConflict)
		return
	}
	slug := patchPasteSlug(request.Name)
	var body []byte
	switch request.Kind {
	case "patch-ops":
		body, err = pastedCompactOPSPackage(request.Text, identity, slug)
	case "patch-python":
		body, err = pastedPythonPackage(request.Text, identity, slug)
	case "patch-manifest":
		body, err = pastedCommandOnlyPackage(unwrapPasteFence(request.Text), identity)
	case "collect-ucc":
		body, err = pastedUCCPackage(request.Text, identity, slug)
	case "patch-uce":
		body, err = pastedUCEPackage(request.Text, identity)
	case "collect":
		var data []byte
		data, err = parsePastedCollectJSON(request.Text)
		if err == nil {
			body, err = pastedCollectionPackage(data, identity, slug)
		}
	default:
		http.Error(w, "paste kind must be patch-ops, patch-python, patch-manifest, patch-uce, collect-ucc or collect", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var salt [4]byte
	if _, err := rand.Read(salt[:]); err != nil {
		http.Error(w, "cannot generate unique queue name", http.StatusInternalServerError)
		return
	}
	prefix := "PATCH_CLEAR_TEXT_"
	if request.Kind == "collect" || request.Kind == "collect-ucc" {
		prefix = "CODE_COLLECTION_REQUEST_CLEAR_TEXT_"
	}
	filename := fmt.Sprintf("%s%s_%s_%s.zip", prefix, slug, time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(salt[:]))
    private:=false
    if origin,ok:=r.Context().Value(agentPrivateQueueOriginKey{}).(agentPrivateQueueOrigin);ok&&s.Config.SharedServerEnabled{
        if request.Kind=="collect"||request.Kind=="collect-ucc"{http.Error(w,"private Agent queue only supports PATCH",403);return}
        var nameErr error
        filename,nameErr=s.agentPrivateQueueName(r.Context(),origin)
        if nameErr!=nil{http.Error(w,"private Agent queue admission unavailable",409);return}
        private=true
    }else if isAgentPrivateQueueName(filename){http.Error(w,"reserved Agent package namespace",403);return}
	resourceID := filepath.ToSlash(filepath.Join("patchs", filename))
	lease, ok := s.acquireSharedMutation(w, r, "patch.upload", resourceID)
	if !ok {
		return
	}
	defer s.releaseSharedMutation(lease)
    if private{
        origin:=r.Context().Value(agentPrivateQueueOriginKey{}).(agentPrivateQueueOrigin)
        if e:=s.agentNativeQueueAdmission(r.Context(),origin.owner);e!=nil{http.Error(w,"private Agent staging refused",403);return}
        // Only immutable staging here. Do not touch patchs/ until the
        // canonical queued receipt has been committed and launch admitted.
        if e:=s.storeAgentPrivatePackage(origin,filename,body);e!=nil{
            http.Error(w,"private Agent package storage unavailable; queue not published",409);return
        }
        digest:=sha256.Sum256(body)
        s.auditSharedSuccess(r,"patch.upload","patch_package",resourceID,map[string]any{"input_mode":"private_stage","kind":request.Kind,"size":len(body)})
        writeJSON(w,http.StatusCreated,patchUploadResult{Name:filename,QueuePath:resourceID,Size:int64(len(body)),SHA256:hex.EncodeToString(digest[:])})
        return
    }
    dir,err:=s.patchUploadDir()
    if err!=nil{http.Error(w,"patchs queue directory unavailable or unsafe",409);return}
    target:=filepath.Join(dir,filename)
	// Publish only a completely written ZIP. A queue refresh must never
	// discover a partially written manifest or Python payload.
	file, err := os.CreateTemp(dir, ".taskdeck-patch-paste-*")
	if err != nil {
		http.Error(w, "cannot create PATCH/COLLECT queue temp file", http.StatusInternalServerError)
		return
	}
	tempName := file.Name()
	defer os.Remove(tempName)
	if _, err = file.Write(body); err != nil {
		file.Close()
		http.Error(w, "queue write failed", http.StatusInternalServerError)
		return
	}
	if err = file.Sync(); err != nil {
		file.Close()
		http.Error(w, "queue sync failed", http.StatusInternalServerError)
		return
	}
	if err = file.Chmod(0o644); err != nil {
		file.Close()
		http.Error(w, "queue chmod failed", http.StatusInternalServerError)
		return
	}
	if err = file.Close(); err != nil {
		http.Error(w, "queue close failed", http.StatusInternalServerError)
		return
	}
	if _, err = os.Lstat(target); err == nil {
		http.Error(w, "queue target already exists", http.StatusConflict)
		return
	} else if !os.IsNotExist(err) {
		http.Error(w, "queue target unavailable", http.StatusConflict)
		return
	}
    if err=os.Rename(tempName,target);err!=nil{
        http.Error(w,"queue publish failed",http.StatusInternalServerError);return
    }
	digest := sha256.Sum256(body)
	s.auditSharedSuccess(r, "patch.upload", "patch_package", resourceID, map[string]any{"input_mode": "paste", "kind": request.Kind, "size": len(body)})
	writeJSON(w, http.StatusCreated, patchUploadResult{
		Name: filename, QueuePath: resourceID, Size: int64(len(body)), SHA256: hex.EncodeToString(digest[:]),
	})
}
