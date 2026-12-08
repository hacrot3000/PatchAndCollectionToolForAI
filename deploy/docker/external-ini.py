"""Build-only shim; reject upstream drift rather than weakening the mounts."""
from pathlib import Path

BASE = Path('vscode_tasks_menu_go/internal')


def replace(path, old, new):
    path = BASE / path
    text = path.read_text(encoding='utf-8')
    if text.count(old) != 1:
        raise SystemExit(f'{path}: upstream changed; review external INI compatibility')
    path.write_text(text.replace(old, new, 1), encoding='utf-8')


replace('projectfiles/projectfiles.go', '''func Path(workspace, name string) string {
\treturn filepath.Join(Dir(workspace), name)
}''', '''// ExternalINI is set by the project-fleet deployment.
func ExternalINI() string { return os.Getenv("TASKDECK_EXTERNAL_INI") }

func Path(workspace, name string) string {
\tif name == "vscode_tasks_menu.ini" && ExternalINI() != "" {
\t\treturn ExternalINI()
\t}
\treturn filepath.Join(Dir(workspace), name)
}''')

replace('projectfiles/projectfiles.go', '''\tif err := MigrateLegacyFiles(workspace); err != nil {''', '''\tif name == "vscode_tasks_menu.ini" && ExternalINI() != "" {
\t\tif !filepath.IsAbs(ExternalINI()) {
\t\t\treturn "", fmt.Errorf("external TaskDeck INI path must be absolute")
\t\t}
\t\treturn ExternalINI(), nil
\t}
\tif err := MigrateLegacyFiles(workspace); err != nil {''')

replace('projectfiles/projectfiles.go', '\t\tname := entry.Name()\n', '''\t\tname := entry.Name()
\t\tif name == "vscode_tasks_menu.ini" && ExternalINI() != "" {
\t\t\tcontinue
\t\t}
''')

replace('config/config.go', '\tif _, err := os.Stat(path); os.IsNotExist(err) {', '''\tif projectfiles.ExternalINI() != "" {
\t\tinfo, err := os.Lstat(path)
\t\tif err != nil {
\t\t\treturn Config{}, path, err
\t\t}
\t\tif !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
\t\t\treturn Config{}, path, fmt.Errorf("external TaskDeck INI must be a regular 0600 file")
\t\t}
\t} else if _, err := os.Stat(path); os.IsNotExist(err) {''')

replace('config/config.go', '\t}\n\tif err := os.Chmod(path, 0o600); err != nil {', '\t} else if err := os.Chmod(path, 0o600); err != nil {')

# The fleet image is immutable; prevent the browser/API from spawning the
# in-container updater. Host-side image build/update remains independent.
# Refuse to build if the exact upstream handler changes.
replace('server/selfupdate.go', '''func (s *Server) selfUpdateState(w http.ResponseWriter, r *http.Request) {
\taction := strings.TrimSpace(r.URL.Query().Get("action"))''', '''func (s *Server) selfUpdateState(w http.ResponseWriter, r *http.Request) {
\tif r.Method == http.MethodPost {
\t\thttp.Error(w, "container self-update disabled; update from host", http.StatusForbidden)
\t\treturn
\t}
\taction := strings.TrimSpace(r.URL.Query().Get("action"))''')

# Disable the CLI updater inside this image, regardless of environment overrides.
# The host fleet manager rebuilds the image without calling this code path.
cli = Path('vscode_tasks_menu_go/cmd/vscode_tasks_menu/main.go')
cli_text = cli.read_text(encoding='utf-8')
old = '\tif *selfUpdateFlag || *selfUpdateAuto {\n\t\t// Reaching this branch'
new = '\tif *selfUpdateFlag || *selfUpdateAuto {\n\t\tfatalIf(fmt.Errorf("container self-update disabled; update from host"))\n\t}\n\tif *selfUpdateFlag || *selfUpdateAuto {\n\t\t// Reaching this branch'
if cli_text.count(old) != 1:
    raise SystemExit(f'{cli}: upstream changed; review container updater guard')
cli.write_text(cli_text.replace(old, new, 1), encoding='utf-8')
