package ucc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// CompileRequest maps a compact program into native COLLECT JSON. Runtime
// metadata (project, ids) is intentionally minimal; the server injects identity.
func CompileRequest(raw string) ([]byte, error) {
	prog, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := ValidateNativeActions(prog.Actions); err != nil {
		return nil, err
	}
	if err := ValidateNativeLimits(prog.Limits); err != nil {
		return nil, err
	}
	root := map[string]any{
		"id":      deterministicID(prog.Digest),
		"title":   "ucc:" + prog.Digest[:12],
		"actions": prog.Actions,
	}
	if len(prog.Limits) > 0 {
		root["limits"] = prog.Limits
	}
	return json.Marshal(root)
}

// MergeLimits overlays tool-call limits onto a compiled native request.
func MergeLimits(compiled []byte, limits map[string]any) ([]byte, error) {
	if len(limits) == 0 {
		return compiled, nil
	}
	if err := ValidateNativeLimits(limits); err != nil {
		return nil, err
	}
	var root map[string]any
	if err := parseInlineJSON(string(compiled), &root); err != nil {
		return nil, err
	}
	root["limits"] = limits
	return json.Marshal(root)
}

func deterministicID(digest string) string {
	if len(digest) >= 16 {
		return "ucc-" + digest[:16]
	}
	sum := sha256.Sum256([]byte(digest))
	return "ucc-" + hex.EncodeToString(sum[:8])
}

func jsonUnmarshal(raw []byte, out any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

// ParseWireArguments accepts tool JSON {"c":"...","limits":{...}}.
func ParseWireArguments(raw string) (program string, limits map[string]any, err error) {
	var env struct {
		C      string         `json:"c"`
		Limits map[string]any `json:"limits"`
	}
	if err = json.Unmarshal([]byte(raw), &env); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(env.C) == "" {
		return "", nil, newError(CodeSyntax, 0, 0, "field c is required")
	}
	if len(env.C) > MaxPayloadBytes {
		return "", nil, newError(CodeLimit, 0, 0, "field c exceeds limit")
	}
	return env.C, env.Limits, nil
}

// FormatRepairHint turns a compact compile error into a minimum correction hint.
func FormatRepairHint(err error) string {
	if ue, ok := err.(*UCError); ok {
		base := string(ue.Code)
		if ue.Action > 0 {
			base += fmt.Sprintf(" action=%d", ue.Action)
		}
		if ue.Line > 0 {
			base += fmt.Sprintf(" line=%d", ue.Line)
		}
		return base + " " + ue.Msg
	}
	return err.Error()
}
