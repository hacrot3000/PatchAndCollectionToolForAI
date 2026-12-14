package config

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/projectfiles"
)

const (
	defaultGitScanDepth = 8
	maxGitScanDepth     = 12
	maxGitRepositories  = 128
)

type GitSettings struct {
	ScanEnabled               bool              `json:"scan_enabled"`
	ScanDepth                 int               `json:"scan_depth"`
	DefaultRepository         string            `json:"default_repository"`
	AutoSelectFromTerminalCWD bool              `json:"auto_select_from_terminal_cwd"`
	Repositories              map[string]string `json:"repositories"`
}

func DefaultGitSettings() GitSettings {
	return GitSettings{
		ScanEnabled:       true,
		ScanDepth:         defaultGitScanDepth,
		DefaultRepository: ".",
		Repositories:      map[string]string{},
	}
}

func normalizeGitRepositoryPath(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" || value == "." {
		return ".", nil
	}
	if len(value) > 2048 || strings.ContainsAny(value, "\r\n\x00") || strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("git repository path không hợp lệ")
	}
	clean := path.Clean(strings.TrimPrefix(value, "./"))
	if clean == "." {
		return ".", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("git repository path phải nằm trong workspace")
	}
	return clean, nil
}

func normalizeGitSettings(value GitSettings) (GitSettings, error) {
	if value.ScanDepth <= 0 {
		value.ScanDepth = defaultGitScanDepth
	}
	if value.ScanDepth > maxGitScanDepth {
		return GitSettings{}, fmt.Errorf("git.scan_depth vượt quá %d", maxGitScanDepth)
	}
	defaultRepo, err := normalizeGitRepositoryPath(value.DefaultRepository)
	if err != nil {
		return GitSettings{}, err
	}
	value.DefaultRepository = defaultRepo
	if value.Repositories == nil {
		value.Repositories = map[string]string{}
	}
	if len(value.Repositories) > maxGitRepositories {
		return GitSettings{}, fmt.Errorf("git.repositories vượt quá %d mục", maxGitRepositories)
	}
	normalized := make(map[string]string, len(value.Repositories))
	for rawName, rawPath := range value.Repositories {
		name := strings.TrimSpace(rawName)
		if name == "" || len(name) > 128 || strings.ContainsAny(name, "\r\n\x00=") {
			return GitSettings{}, fmt.Errorf("git repository name không hợp lệ")
		}
		repoPath, err := normalizeGitRepositoryPath(rawPath)
		if err != nil {
			return GitSettings{}, fmt.Errorf("git repository %q: %w", name, err)
		}
		normalized[name] = repoPath
	}
	value.Repositories = normalized
	return value, nil
}

func ReadGitSettings(workspace string) (GitSettings, error) {
	cfg := DefaultGitSettings()
	configPath, err := projectfiles.Resolve(workspace, "vscode_tasks_menu.ini")
	if err != nil {
		return GitSettings{}, err
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return GitSettings{}, fmt.Errorf("đọc %s: %w", configPath, err)
	}
	if len(data) > 1<<20 {
		return GitSettings{}, fmt.Errorf("%s quá lớn", configPath)
	}

	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		key, rawValue, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		rawValue = strings.TrimSpace(rawValue)
		switch section {
		case "git":
			switch strings.ToLower(key) {
			case "scan_enabled":
				cfg.ScanEnabled = parseBool(rawValue, true)
			case "scan_depth":
				var depth int
				if _, err := fmt.Sscanf(rawValue, "%d", &depth); err != nil {
					return GitSettings{}, fmt.Errorf("git.scan_depth không hợp lệ: %q", rawValue)
				}
				cfg.ScanDepth = depth
			case "default_repository":
				cfg.DefaultRepository = rawValue
			case "auto_select_from_terminal_cwd":
				cfg.AutoSelectFromTerminalCWD = parseBool(rawValue, false)
			}
		case "git.repositories":
			if cfg.Repositories == nil {
				cfg.Repositories = map[string]string{}
			}
			cfg.Repositories[key] = rawValue
		}
	}
	return normalizeGitSettings(cfg)
}

// CanonicalRemote is one admin-registered canonical Git remote. Only opaque
// identifiers and the validated URL are stored; a credential is never part of
// the URL and never reaches a log line.
type CanonicalRemote struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

const maxCanonicalRemotes = 32

var canonicalRemoteSCPURL = regexp.MustCompile(`^[A-Za-z0-9_.-]+@[A-Za-z0-9_.-]+:[A-Za-z0-9_./-]+$`)

// ValidateCanonicalRemoteURL admits only an allowlisted transport. A local
// file path, an arbitrary URL scheme, a Git transport helper such as ext::
// and URL-embedded credentials are all refused, so a registered canonical
// remote can never name a local directory or run a user-supplied helper.
func ValidateCanonicalRemoteURL(raw string) error {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fmt.Errorf("canonical remote URL is required")
	}
	if len(value) > 512 || strings.ContainsAny(value, "\r\n\t\x00 ") {
		return fmt.Errorf("canonical remote URL is malformed")
	}
	if strings.Contains(value, "::") {
		return fmt.Errorf("Git transport helpers are not allowed for a canonical remote")
	}
	if canonicalRemoteSCPURL.MatchString(value) {
		tail := strings.SplitN(value, ":", 2)[1]
		if strings.HasPrefix(tail, "/") {
			return fmt.Errorf("canonical remote URL must not be an absolute local path")
		}
		for _, part := range strings.Split(tail, "/") {
			if part == "." || part == ".." || part == "" {
				return fmt.Errorf("canonical remote URL path must not traverse")
			}
		}
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("canonical remote URL is malformed")
	}
	if parsed.Scheme == "" {
		return fmt.Errorf("canonical remote URL must not be a local file path")
	}
	if parsed.Opaque != "" || parsed.Fragment != "" || parsed.RawQuery != "" {
		return fmt.Errorf("canonical remote URL must not carry opaque, query or fragment parts")
	}
	switch parsed.Scheme {
	case "ssh":
		if parsed.User == nil || parsed.User.Username() == "" || parsed.User.String() != parsed.User.Username() {
			return fmt.Errorf("canonical SSH remote URL must not embed credentials")
		}
	case "https":
		if parsed.User != nil {
			return fmt.Errorf("canonical HTTPS remote URL must not embed credentials")
		}
	default:
		return fmt.Errorf("canonical remote transport is not allowlisted")
	}
	if parsed.Hostname() == "" {
		return fmt.Errorf("canonical remote URL requires a host")
	}
	escaped := strings.ToLower(parsed.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return fmt.Errorf("canonical remote URL path is malformed")
	}
	return validateCanonicalRemotePath(parsed.Path)
}

// validateCanonicalRemotePath refuses an empty or traversing repository path.
// Git interprets dot segments differently than the Go URL parser, so the path
// is checked segment by segment.
func validateCanonicalRemotePath(value string) error {
	if value == "" {
		return fmt.Errorf("canonical remote URL requires a repository path")
	}
	if strings.ContainsAny(value, "\\%\x00\r\n\t ") {
		return fmt.Errorf("canonical remote URL path is malformed")
	}
	path := strings.TrimPrefix(value, "/")
	if path == "" || strings.HasPrefix(path, "/") {
		return fmt.Errorf("canonical remote URL path is malformed")
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("canonical remote URL path must not traverse")
		}
	}
	return nil
}

// ReadCanonicalRemotes reads the admin-registered canonical remotes from the
// project configuration. Every registered URL is validated, so a configuration
// file cannot introduce an unsafe transport.
func ReadCanonicalRemotes(workspace string) ([]CanonicalRemote, error) {
	configPath, err := projectfiles.Resolve(workspace, "vscode_tasks_menu.ini")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("đọc %s: %w", configPath, err)
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("%s quá lớn", configPath)
	}
	remotes := map[string]CanonicalRemote{}
	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "git.remote" {
			continue
		}
		key, rawValue, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		id := strings.TrimSpace(key)
		value := strings.TrimSpace(rawValue)
		if id == "" || len(id) > 128 || strings.ContainsAny(id, "\r\n\x00=") {
			return nil, fmt.Errorf("canonical remote id không hợp lệ")
		}
		if _, exists := remotes[id]; exists {
			return nil, fmt.Errorf("canonical remote %q bị khai báo trùng", id)
		}
		if err := ValidateCanonicalRemoteURL(value); err != nil {
			return nil, fmt.Errorf("canonical remote %q: %w", id, err)
		}
		remotes[id] = CanonicalRemote{ID: id, URL: value}
	}
	if len(remotes) > maxCanonicalRemotes {
		return nil, fmt.Errorf("số canonical remote vượt quá %d", maxCanonicalRemotes)
	}
	ids := make([]string, 0, len(remotes))
	for id := range remotes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	ordered := make([]CanonicalRemote, 0, len(remotes))
	for _, id := range ids {
		ordered = append(ordered, remotes[id])
	}
	return ordered, nil
}

// RegisterCanonicalRemote atomically registers or replaces one canonical
// remote for the host project. The URL is fully validated before any write and
// a credential is never part of it. The caller must be authorized as a
// project administrator; the registry file itself lives outside the mutable
// per-user workspace.
func RegisterCanonicalRemote(workspace, id, remoteURL string) error {
	id = strings.TrimSpace(id)
	remoteURL = strings.TrimSpace(remoteURL)
	if id == "" || len(id) > 128 || strings.ContainsAny(id, "\r\n\x00=") {
		return fmt.Errorf("canonical remote id is invalid")
	}
	if err := ValidateCanonicalRemoteURL(remoteURL); err != nil {
		return err
	}
	configPath, err := projectfiles.Resolve(workspace, "vscode_tasks_menu.ini")
	if err != nil {
		return err
	}
	data, err := os.ReadFile(configPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", configPath, err)
	}
	lines := splitINIForRewrite(string(data))
	lines = setINIValue(lines, "git.remote", id, remoteURL)
	content := strings.Join(lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".vscode_tasks_menu.ini.canonical-remote.*")
	if err != nil {
		return fmt.Errorf("create canonical remote temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write canonical remote temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("replace canonical remote config: %w", err)
	}
	return os.Chmod(configPath, 0600)
}

// FindCanonicalRemote returns an exact, validated canonical remote ID. It
// never performs a partial or case-folded match.
func FindCanonicalRemote(workspace, id string) (CanonicalRemote, error) {
	var empty CanonicalRemote
	if id == "" || len(id) > 128 {
		return empty, fmt.Errorf("canonical remote id is invalid")
	}
	remotes, err := ReadCanonicalRemotes(workspace)
	if err != nil {
		return empty, err
	}
	for _, remote := range remotes {
		if remote.ID == id {
			return remote, nil
		}
	}
	return empty, fmt.Errorf("canonical remote %q is not registered by an administrator", id)
}

