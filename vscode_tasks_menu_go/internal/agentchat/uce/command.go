package uce

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// CommandProfile is an owner-approved, pre-existing profile. UCE never
// creates a script and runs it in the same call, never accepts inline shell,
// sudo, Git mutation or arbitrary absolute executables.
type CommandProfile struct {
	Ref     Ref      `json:"ref"`
	ID      string   `json:"id"`
	Argv    []string `json:"argv"`
	Cwd     string   `json:"cwd"`
	Timeout int      `json:"timeout_seconds"`
}

type CommandRegistry struct {
	profiles map[Ref]CommandProfile
}

func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{profiles: map[Ref]CommandProfile{}}
}

func (r *CommandRegistry) Register(ref Ref, p CommandProfile) error {
	if ref.Kind != RefCommand || ref.ID == "" || len(p.Argv) == 0 {
		return errors.New("invalid command profile handle")
	}
	if err := ValidateCommandArgv(p.Argv); err != nil {
		return err
	}
	if p.Cwd != "" && p.Cwd != "." {
		return errors.New("command profile cwd must be the project root")
	}
	if p.Timeout < 1 || p.Timeout > 1800 {
		return errors.New("command profile timeout out of range")
	}
	p.Ref, p.Cwd, p.ID = ref, ".", ref.String()
	r.profiles[ref] = p
	return nil
}

func (r *CommandRegistry) Get(ref Ref) (CommandProfile, error) {
	p, ok := r.profiles[ref]
	if !ok {
		return CommandProfile{}, newError(CodeRefExpired, 0, ref.String(), "unknown command profile")
	}
	return p, nil
}

// ValidateCommandArgv is a narrow structural gate. Native legacy_strict
// execution remains the authority over existence, executability and policy.
func ValidateCommandArgv(argv []string) error {
	if len(argv) == 0 || len(argv) > 128 || strings.TrimSpace(argv[0]) == "" {
		return newError(CodeCommandDenied, 0, "run", "empty command")
	}
	for _, arg := range argv {
		if arg == "" || strings.ContainsRune(arg, 0) || len(arg) > 4096 || strings.ContainsAny(arg, ";&|`$><\n\r") {
			return newError(CodeCommandDenied, 0, "run", "unsafe command argument")
		}
	}
	exe := argv[0]
	switch exe {
	case "ls", "tree", "pwd", "find", "grep", "rg", "cat", "head", "tail", "wc", "sed", "nl":
		return nil
	case "python", "python3", "bash", "sh", "node", "pwsh", "powershell", "powershell.exe":
		if len(argv) < 2 || !relativeScript(argv[1]) {
			return newError(CodeCommandDenied, 0, "run", "interpreter requires an existing project-relative script")
		}
		ext := strings.ToLower(path.Ext(argv[1]))
		switch exe {
		case "python", "python3":
			if ext == ".py" {
				return nil
			}
		case "bash", "sh":
			if ext == ".sh" {
				return nil
			}
		case "node":
			if ext == ".js" || ext == ".mjs" || ext == ".cjs" {
				return nil
			}
		default:
			if ext == ".ps1" {
				return nil
			}
		}
		return newError(CodeCommandDenied, 0, "run", "unsupported script extension")
	default:
		if strings.Contains(exe, "/") && relativeScript(exe) {
			return nil
		}
		return newError(CodeCommandDenied, 0, "run", "executable is not allowlisted")
	}
}

func relativeScript(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "-") || strings.HasPrefix(p, "~") || strings.ContainsAny(p, "\\:") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return path.Clean(p) != "."
}

// CommandManifest is the compact subset needed by the existing command-only
// native manifest lane. TaskDeck fills project identity and reason at compile
// time; the model never supplies either.
type CommandManifest struct {
	SchemaVersion int      `json:"schema_version"`
	PatchID       string   `json:"patch_id"`
	Name          string   `json:"name"`
	Argv          []string `json:"argv"`
	Timeout       int      `json:"timeout_seconds"`
}

func (c CommandManifest) JSON() (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (r *CommandRegistry) Catalog() string {
	refs := make([]Ref, 0, len(r.profiles))
	for ref := range r.profiles {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].String() < refs[j].String() })
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		p := r.profiles[ref]
		parts = append(parts, fmt.Sprintf("%s=%s", ref.String(), strings.Join(p.Argv, " ")))
	}
	return strings.Join(parts, "\n")
}
