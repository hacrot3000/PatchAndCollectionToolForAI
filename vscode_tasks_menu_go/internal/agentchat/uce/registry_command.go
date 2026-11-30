package uce

import (
	"encoding/json"
	"errors"
	"unicode/utf8"
)

// RegisterCommandProfile stores an owner-approved X handle in the durable registry.
func (r *Registry) RegisterCommandProfile(scope RegistryScope, profile CommandProfile) (Ref, error) {
	if scope.Contract != ContractVersion || len(profile.Argv) == 0 {
		return Ref{}, errors.New("invalid command profile registration")
	}
	if err := ValidateCommandArgv(profile.Argv); err != nil {
		return Ref{}, err
	}
	digest := DigestString(argvDigest(profile.Argv))
	entry := RegisteredRef{
		Kind:       "command",
		FullSHA256: digest,
		Bytes:      len(profile.Argv),
		Coverage:   Coverage{Full: true, Digest: digest},
		Origin:     "uce_command_profile",
		Argv:       append([]string(nil), profile.Argv...),
	}
	return r.AllocateRecord(scope, RefCommand, entry)
}

func argvDigest(argv []string) string {
	b, _ := json.Marshal(argv)
	return string(b)
}

// CommandRegistryFromCatalog rebuilds the in-memory profile table from durable X records.
func CommandRegistryFromCatalog(entries []RegisteredRef) (*CommandRegistry, error) {
	cr := NewCommandRegistry()
	for _, entry := range entries {
		if entry.Kind != "command" || len(entry.Argv) == 0 {
			continue
		}
		profile := CommandProfile{Ref: entry.Ref, Argv: append([]string(nil), entry.Argv...), Cwd: ".", Timeout: 120}
		if err := cr.Register(entry.Ref, profile); err != nil {
			return nil, err
		}
	}
	return cr, nil
}

// ExpandCommand resolves run Xn ... into argv for native command-only packaging.
func ExpandCommand(cr *CommandRegistry, p *Proposal) ([]string, int, error) {
	if p == nil || p.Command == nil {
		return nil, 0, errors.New("missing command operation")
	}
	ref, ok := ParseRef(p.Command.Profile)
	if !ok || ref.Kind != RefCommand {
		return nil, 0, newError(CodeBadReference, p.Command.Line, "run", "requires an X profile reference")
	}
	profile, err := cr.Get(ref)
	if err != nil {
		return nil, 0, err
	}
	argv := append(append([]string(nil), profile.Argv...), p.Command.Argv...)
	if err := ValidateCommandArgv(argv); err != nil {
		return nil, 0, err
	}
	return argv, profile.Timeout, nil
}

// CommandManifestJSON builds JSON accepted by the Agent command-only manifest parser.
func CommandManifestJSON(projectKey, projectID, patchID string, argv []string, timeout int, reason string) (string, error) {
	if projectKey == "" || projectID == "" || patchID == "" || len(argv) == 0 {
		return "", errors.New("missing command manifest fields")
	}
	if timeout < 1 {
		timeout = 120
	}
	if reason == "" {
		reason = "TaskDeck UCE command profile execution via native command-only PATCH lane."
	}
	if utf8.RuneCountInString(reason) < 20 {
		reason = reason + " Native approval still applies."
	}
	body := map[string]any{
		"schema_version": 1,
		"project":        map[string]string{"key": projectKey, "id": projectID},
		"patch":          map[string]any{"id": patchID, "summary": "UCE command profile"},
		"post_patch": map[string]any{
			"commands": []map[string]any{{
				"argv":            argv,
				"cwd":             ".",
				"timeout_seconds": timeout,
			}},
			"run_when_no_changes": true,
			"no_change_reason":    reason,
			"safety_profile":      "legacy_strict",
		},
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
