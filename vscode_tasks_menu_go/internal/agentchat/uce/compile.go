package uce

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// NativePackage is the deterministic data-only PATCH plan. The Go side only
// builds bytes; the Python native runtime remains the sole source mutator.
type NativePackage struct {
	Manifest map[string]any
	Ops      map[string]any
	Bytes    []byte
	SHA256   string
	Name     string
	Targets  []string
}

type CompileOptions struct {
	Identity     patchtool.ProjectIdentity
	PatchID      string
	ProposalID   string
	CallID       string
	Resolved     *Resolution
	CheckCommand    *CommandSpec
	PreviousFailure *PreviousFailureDecl
}

// Compile maps resolved operations to OPS kinds supported by the native
// engine. No generated apply.py, no inline shell, no Python escape hatch.
func Compile(opts CompileOptions) (*NativePackage, error) {
	if opts.Resolved == nil || strings.TrimSpace(opts.PatchID) == "" {
		return nil, errors.New("missing UCE resolution or patch ID")
	}
	if opts.Identity.Key == "" || opts.Identity.ID == "" {
		return nil, errors.New("missing verified project identity")
	}
	if err := validateResolvedChanges(opts.Resolved); err != nil {
		return nil, err
	}
	ops := []map[string]any{}
	targets := []string{}
	seenTargets := map[string]bool{}
	for _, change := range opts.Resolved.Changes {
		if change.Action == "unchanged" {
			continue
		}
		if !seenTargets[change.Path] {
			seenTargets[change.Path] = true
			targets = append(targets, change.Path)
		}
	}
	sort.Strings(targets)
	if len(targets) == 0 {
		return nil, provenNoChange(opts)
	}

	for _, change := range opts.Resolved.Changes {
		f := opts.Resolved.Files[change.Path]
		if f == nil {
			return nil, fmt.Errorf("missing resolved file %q", change.Path)
		}
		switch change.Action {
		case "unchanged":
			continue
		case "delete":
			ops = append(ops, map[string]any{"id": "delete:" + change.Path, "kind": "uce_remove", "file": change.Path, "sha256": f.SHA256})
		case "create", "modify":
			oldSHA := f.SHA256
			if change.Action == "create" {
				oldSHA = ""
			}
			ops = append(ops, map[string]any{
				"id":         "write:" + change.Path,
				"kind":       "uce_write",
				"file":       change.Path,
				"sha256":     oldSHA,
				"new_sha256": f.NewSHA,
				"content":    string(f.Bytes),
				"create":     change.Action == "create",
			})
		default:
			return nil, errors.New("unknown virtual change action")
		}
	}
	if len(ops) == 0 {
		return nil, newError(CodeNoChange, 0, "", "virtual result equals original; no mutation package created")
	}
	preflight := []map[string]any{}
	for _, change := range opts.Resolved.Changes {
		if change.Action == "unchanged" {
			continue
		}
		f := opts.Resolved.Files[change.Path]
		if f == nil {
			return nil, errors.New("missing preflight source")
		}
		spec := map[string]any{"path": change.Path, "exists": change.Action != "create"}
		if change.Action != "create" && f.SHA256 != "" {
			spec["sha256"] = f.SHA256
		}
		preflight = append(preflight, spec)
	}
	// A reuse source that is not mutated is an explicit preflight-only file.
	// Never include it in native mutation targets or rollback snapshots.
	readPaths := make([]string, 0, len(opts.Resolved.ReadSources))
	for source, digest := range opts.Resolved.ReadSources {
		if _, err := validateRelativePath(source, 0); err != nil {
			return nil, err
		}
		if !validDigest(digest) {
			return nil, errors.New("invalid UCE reuse source digest")
		}
		if seenTargets[source] {
			f := opts.Resolved.Files[source]
			if f == nil || f.Local || f.SHA256 != digest {
				return nil, errors.New("UCE reuse baseline conflicts with mutation target")
			}
			continue
		}
		readPaths = append(readPaths, source)
	}
	sort.Strings(readPaths)
	for _, source := range readPaths {
		preflight = append(preflight, map[string]any{"path": source, "exists": true, "sha256": opts.Resolved.ReadSources[source], "read_only": true})
	}
	var postPatch map[string]any
	if opts.CheckCommand != nil {
		if err := ValidateCommandArgv(opts.CheckCommand.Argv); err != nil {
			return nil, err
		}
		if opts.CheckCommand.Fingerprint == "" || len(opts.CheckCommand.Fingerprint) != 64 {
			return nil, errors.New("missing post-patch command profile fingerprint")
		}
		if opts.CheckCommand.Timeout < 1 || opts.CheckCommand.Timeout > 1800 {
			return nil, errors.New("post-patch command timeout outside native bounds")
		}
		postPatch = map[string]any{
			"commands":            []map[string]any{{"name": "uce-check", "argv": opts.CheckCommand.Argv, "cwd": ".", "timeout_seconds": opts.CheckCommand.Timeout}},
			"run_when_no_changes": true,
			"no_change_reason":    "TaskDeck UCE check profile: native post-patch verification is separate from mutation success.",
			"safety_profile":      "legacy_strict",
		}
	}
	summary := "TaskDeck UCE data-only edit"
	if opts.ProposalID != "" {
		summary += " proposal=" + shortUCEForGo(opts.ProposalID)
	}
	if opts.CallID != "" {
		summary += " call=" + shortUCEForGo(opts.CallID)
	}
	rollbackStages := []string{"payload_failure"}
	if postPatch != nil {
		rollbackStages = append(rollbackStages, "post_patch_failure")
	}
	manifest := map[string]any{
		"schema_version": 1,
		"project":        map[string]any{"key": opts.Identity.Key, "id": opts.Identity.ID},
		"patch": map[string]any{
			"id":      opts.PatchID,
			"version": ContractVersion,
			"summary": summary,
		},
		"compatibility": map[string]any{"min_tool_version": "6.20.2"},
		"execution":     map[string]any{"timeout_seconds": 180},
		"targets":       targets,
		"preflight":     map[string]any{"files": preflight},
		"recovery": map[string]any{
			"rollback": map[string]any{"targets": targets, "on": rollbackStages, "max_total_bytes": 1 << 26},
		},
	}
	if postPatch != nil {
		manifest["post_patch"] = postPatch
	}
	if opts.PreviousFailure != nil {
		prev := map[string]any{"action": opts.PreviousFailure.Action, "reason": opts.PreviousFailure.Reason}
		if opts.PreviousFailure.PatchFile != "" {
			prev["patch_file"] = opts.PreviousFailure.PatchFile
		}
		if opts.PreviousFailure.PatchID != "" {
			prev["patch_id"] = opts.PreviousFailure.PatchID
		}
		manifest["batch"] = map[string]any{"previous_failure": prev}
	}
	opsDoc := map[string]any{"protocol": ContractVersion, "ops": ops}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	opsBytes, err := json.MarshalIndent(opsDoc, "", "  ")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// Admission recompiles the same immutable intent before native queue.
	// Bind deterministic ZIP bytes to that invocation; random comments and
	// map iteration would invalidate every approved package SHA on replay.
	invocation := DigestString(opts.Identity.Key + "\x00" + opts.Identity.ID + "\x00" + opts.PatchID + "\x00" + opts.ProposalID + "\x00" + opts.CallID + "\x00" + opts.Resolved.Digest())
	if err = zw.SetComment("taskdeck-uce:" + invocation); err != nil {
		return nil, err
	}
	for _, name := range []string{"PATCH_TOOL_MANIFEST.json", "PATCH_TOOL_OPS.json"} {
		body := manifestBytes
		if name == "PATCH_TOOL_OPS.json" {
			body = opsBytes
		}
		body = append(body, '\n')
		entry, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = entry.Write(body); err != nil {
			return nil, err
		}
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	sum := digestBytes(buf.Bytes())
	name := "UCE_" + sanitizePatchID(opts.PatchID) + "_" + sum[:12] + ".zip"
	return &NativePackage{Manifest: manifest, Ops: opsDoc, Bytes: buf.Bytes(), SHA256: sum, Name: name, Targets: targets}, nil
}

func shortUCEForGo(s string) string {
	if len(s) < 12 {
		return "short"
	}
	return s[:12]
}

func sanitizePatchID(id string) string {
	id = strings.TrimSpace(id)
	var out strings.Builder
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			out.WriteRune(r)
		}
		if out.Len() >= 48 {
			break
		}
	}
	if out.Len() == 0 {
		return "edit"
	}
	return out.String()
}

func (res *Resolution) Digest() string {
	paths := make([]string, 0, len(res.Files))
	for p := range res.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	for _, p := range paths {
		fmt.Fprintf(&b, "%s:%s:%s\n", p, res.Files[p].SHA256, res.Files[p].NewSHA)
	}
	sources := make([]string, 0, len(res.ReadSources))
	for p := range res.ReadSources {
		sources = append(sources, p)
	}
	sort.Strings(sources)
	for _, p := range sources {
		fmt.Fprintf(&b, "read:%s:%s\n", p, res.ReadSources[p])
	}
	registers, _ := json.Marshal(res.RegisterExports)
	fmt.Fprintf(&b, "registers:%s\n", digestBytes(registers))
	return digestBytes(b.Bytes())
}

// ValidateNativePackageCompatibility enforces the invariants the native
// schema cannot express from Go alone: no Python payload and exact targets.
func ValidateNativePackageCompatibility(pkg *NativePackage, identity patchtool.ProjectIdentity) error {
	if pkg == nil || len(pkg.Bytes) == 0 {
		return errors.New("empty UCE native package")
	}
	r, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		return err
	}
	names := map[string]bool{}
	python := 0
	for _, f := range r.File {
		names[f.Name] = true
		if strings.HasSuffix(strings.ToLower(f.Name), ".py") {
			python++
		}
		if f.Name != "PATCH_TOOL_MANIFEST.json" && f.Name != "PATCH_TOOL_OPS.json" {
			return fmt.Errorf("unexpected UCE package member %q", f.Name)
		}
	}
	if python != 0 || !names["PATCH_TOOL_MANIFEST.json"] || !names["PATCH_TOOL_OPS.json"] {
		return errors.New("UCE package must be data-only OPS with no Python payload")
	}
	p, ok := pkg.Manifest["project"].(map[string]any)
	if !ok || p["key"] != identity.Key || p["id"] != identity.ID {
		return errors.New("UCE package project identity mismatch")
	}
	return nil
}

// Preview is compact by construction: short operation records and file
// digests only. The full expanded package is available from native history.
func Preview(res *Resolution) string {
	if res == nil || len(res.Changes) == 0 {
		return ""
	}
	var b strings.Builder
	for _, change := range res.Changes {
		f := res.Files[change.Path]
		fmt.Fprintf(&b, "%s %s %s->%s\n", change.Action, path.Clean(change.Path), shortDigest(f.SHA256), shortDigest(f.NewSHA))
	}
	for _, warning := range res.FramingWarnings {
		fmt.Fprintf(&b, "warning=%s\n", warning)
	}
	return strings.TrimSpace(b.String())
}

func shortDigest(s string) string {
	if len(s) < 12 {
		return "-"
	}
	return s[:12]
}

var _ = time.Now
