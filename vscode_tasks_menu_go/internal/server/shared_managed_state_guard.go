package server

import (
 "path"
 "path/filepath"
 "strings"
)

// TaskDeck's server-owned files are not ordinary project source. In shared
// mode, treating them as project files would expose passwords, credentials,
// private queue state, history and metadata using the daemon's OS identity.
// Detect each basename, including legacy workspace-root copies and files
// below .vscode. Slash normalization also covers Windows project paths.
func isTaskDeckManagedProjectPath(value string) bool {
 clean:=strings.ReplaceAll(strings.TrimSpace(value),"\\","/")
 clean=path.Clean(clean)
 if clean=="."||clean=="/" {return false}
 // These are reserved runtime directories at the project root, not
 // ordinary source. Never expose their raw bytes via generic file APIs:
 // they contain immutable source snapshots, model proposals and receipts.
 lower:=strings.ToLower(strings.TrimPrefix(clean,"/"))
 for _,prefix:=range taskDeckManagedRuntimeRoots {
  if lower==prefix||strings.HasPrefix(lower,prefix+"/"){return true}
 }
 for _,part:=range strings.Split(clean,"/"){
  if strings.HasPrefix(strings.ToLower(part),"vscode_tasks_menu.") {
   return true
  }
 }
 return false
}

// Resolved symlinks can disguise a managed file behind an innocent project
// filename. Reject the canonical target as well as the user supplied path.
func sharedManagedResolvedPath(root, resolved string) bool {
 relative,err:=filepath.Rel(root,resolved)
 return err==nil&&isTaskDeckManagedProjectPath(filepath.ToSlash(relative))
}


// Shared remote Git views must not return tracked copies of the same runtime
// files that generic HTTP file routes protect. Use Git's own exclude-only
// pathspecs (all paths minus exclusions), not parsing human diff output.
// These rules intentionally do not exclude ordinary nested source e.g. src/uce.
var taskDeckManagedRuntimeRoots = []string{"uce","ucm","patchs","artifacts/patch_tool","artifacts/patch_tool_code_collections"}
func TaskDeckManagedRuntimeRoots() []string {
	return append([]string(nil), taskDeckManagedRuntimeRoots...)
}

func sharedManagedGitExclusions() []string {
 out := []string{
  ":(top,exclude,icase,glob)vscode_tasks_menu.*",
  ":(top,exclude,icase,glob)vscode_tasks_menu.*/**",
  ":(top,exclude,icase,glob)**/vscode_tasks_menu.*",
  ":(top,exclude,icase,glob)**/vscode_tasks_menu.*/**",
 }
 for _, root := range taskDeckManagedRuntimeRoots {
  out = append(out, ":(top,exclude,icase,glob)"+root, ":(top,exclude,icase,glob)"+root+"/**")
 }
 return out
}
