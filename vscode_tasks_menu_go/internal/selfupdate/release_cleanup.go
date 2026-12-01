package selfupdate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const retainedReleaseCount = 3
const previousReleaseLink = ".previous-release"

var devReleaseID = regexp.MustCompile(`^dev-[0-9]{8}T[0-9]{6}Z-[0-9]+$`)

func managedReleaseID(name string) bool {
	return validReleaseRevision(name) || devReleaseID.MatchString(name)
}

// A release must be a real, immediate child of releases, not a symlink or
// arbitrary user directory. Incomplete/staging directories are not pruned.
func managedReleaseDirectory(root, name string) bool {
	if !managedReleaseID(name) {
		return false
	}
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	for _, part := range []string{"patchtool", "patchtool/_patch_lib"} {
		info, err = os.Lstat(filepath.Join(path, filepath.FromSlash(part)))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	info, err = os.Lstat(filepath.Join(path, "taskdeck"))
	return err == nil && info.Mode().IsRegular() && releaseStructureReady(path)
}

func releaseIDForPath(root, path string) string {
	if path == "" {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if filepath.Base(resolved) == "taskdeck" {
		resolved = filepath.Dir(resolved)
	}
	if filepath.Dir(resolved) != root {
		return ""
	}
	name := filepath.Base(resolved)
	if !managedReleaseDirectory(root, name) {
		return ""
	}
	return name
}

type ReleaseCleanupResult struct {
	Removed int
	Warning error
}

// ActivateInstallerRelease joins install.sh to the same activation lock used
// by CLI/UI self-update. Hidden staging directories remain outside retention.
func ActivateInstallerRelease(ctx context.Context, prepared, id string) (ReleaseCleanupResult, error) {
	if !managedReleaseID(id) {
		return ReleaseCleanupResult{}, fmt.Errorf("invalid installer release ID %q", id)
	}
	unlock, err := AcquireGlobalUpdateLock(ctx)
	if err != nil {
		return ReleaseCleanupResult{}, err
	}
	defer unlock()
	app, err := GlobalAppRoot()
	if err != nil {
		return ReleaseCleanupResult{}, err
	}
	root := filepath.Join(app, "releases")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ReleaseCleanupResult{}, fmt.Errorf("unsafe installer releases directory %q", root)
	}
	prepared, err = filepath.Abs(prepared)
	if err != nil {
		return ReleaseCleanupResult{}, err
	}
	final := filepath.Join(root, id)
	staging := regexp.MustCompile(`^\.` + regexp.QuoteMeta(id) + `\.new\.[0-9]+$`)
	if filepath.Dir(prepared) != root || (prepared != final && !staging.MatchString(filepath.Base(prepared))) {
		return ReleaseCleanupResult{}, fmt.Errorf("invalid installer staging path %q", prepared)
	}
	info, err = os.Lstat(prepared)
	if err != nil || !info.IsDir() {
		return ReleaseCleanupResult{}, fmt.Errorf("installer release unavailable: %q", prepared)
	}
	revision := id
	binaryRevision := id
	if devReleaseID.MatchString(id) {
		revision = ""
		binaryRevision = "dev"
	}
	if err := validateReleaseBinary(ctx, prepared, binaryRevision); err != nil {
		return ReleaseCleanupResult{}, err
	}
	if prepared == final && !managedReleaseDirectory(root, id) {
		return ReleaseCleanupResult{}, fmt.Errorf("unsafe existing release %q", final)
	}
	if prepared != final {
		if _, err := os.Lstat(final); err == nil {
			if !managedReleaseDirectory(root, id) {
				return ReleaseCleanupResult{}, fmt.Errorf("unsafe existing release %q", final)
			}
			if err := validateReleaseBinary(ctx, final, binaryRevision); err != nil {
				return ReleaseCleanupResult{}, err
			}
		} else if !os.IsNotExist(err) {
			return ReleaseCleanupResult{}, err
		}
	}
	before, err := CaptureGlobalActivation()
	if err != nil {
		return ReleaseCleanupResult{}, err
	}
	if err := installGlobalReleaseAt(prepared, final, revision); err != nil {
		if rollback := RestoreGlobalActivation(before); rollback != nil {
			return ReleaseCleanupResult{}, fmt.Errorf("%v; restore previous activation: %w", err, rollback)
		}
		return ReleaseCleanupResult{}, err
	}
	if runtime.GOOS != "linux" {
		// No reliable live-release inventory on other platforms yet.
		return ReleaseCleanupResult{}, nil
	}
	removed, warning := PruneGlobalReleases(before.Executable)
	return ReleaseCleanupResult{Removed: removed, Warning: warning}, nil
}

// PruneGlobalReleases must be called under AcquireGlobalUpdateLock, and only
// after successful activation/handoff (or when no update is needed). Retention
// always protects current, the exact previous activation and live references.
func PruneGlobalReleases(previousExecutable string) (int, error) {
	if runtime.GOOS != "linux" {
		return 0, fmt.Errorf("release cleanup requires Linux /proc process inventory; nothing removed")
	}
	app, err := GlobalAppRoot()
	if err != nil {
		return 0, err
	}
	configuredRoot := filepath.Join(app, "releases")
	info, err := os.Stat(configuredRoot)
	if err != nil || !info.IsDir() {
		return 0, fmt.Errorf("unsafe releases directory %q", configuredRoot)
	}
	root, err := filepath.EvalSymlinks(configuredRoot)
	if err != nil {
		return 0, err
	}
	if filepath.Dir(root) == root {
		return 0, fmt.Errorf("refusing filesystem-root release cleanup")
	}
	currentLink := filepath.Join(app, "current")
	if info, err := os.Lstat(currentLink); err != nil || info.Mode()&os.ModeSymlink == 0 {
		return 0, fmt.Errorf("current release is not a verified symlink")
	}
	current := releaseIDForPath(root, currentLink)
	global, err := GlobalBinaryPath()
	if err != nil {
		return 0, err
	}
	if current == "" || !SameExecutablePath(global, filepath.Join(root, current, "taskdeck")) {
		return 0, fmt.Errorf("current and global executable do not identify the same managed release")
	}
	previousLink := filepath.Join(app, previousReleaseLink)
	previous := releaseIDForPath(root, previousExecutable)
	if previous != "" && previous != current {
		// The previous activation may be older than the newest releases (e.g.
		// branch switch); persist it rather than relying on modification times.
		if err := atomicSymlink(filepath.Join(root, previous), previousLink); err != nil {
			return 0, fmt.Errorf("preserve rollback release: %w", err)
		}
	}
	previous = releaseIDForPath(root, previousLink)
	pinned, err := liveReleaseReferences(configuredRoot, root)
	if err != nil {
		return 0, err
	}
	return pruneReleaseDirectories(root, current, previous, pinned, retainedReleaseCount)
}

type releaseEntry struct {
	name string
	info os.FileInfo
}

func pruneReleaseDirectories(root, current, previous string, pinned map[string]bool, count int) (int, error) {
	if count < 2 || !managedReleaseDirectory(root, current) {
		return 0, fmt.Errorf("invalid release retention plan")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	var releases []releaseEntry
	for _, entry := range entries {
		if !entry.IsDir() || !managedReleaseDirectory(root, entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return 0, err
		}
		releases = append(releases, releaseEntry{name: entry.Name(), info: info})
	}
	sort.Slice(releases, func(i, j int) bool {
		if releases[i].info.ModTime().Equal(releases[j].info.ModTime()) {
			return releases[i].name > releases[j].name
		}
		return releases[i].info.ModTime().After(releases[j].info.ModTime())
	})
	keep := map[string]bool{current: true}
	if previous != "" && managedReleaseDirectory(root, previous) {
		keep[previous] = true
	}
	for _, release := range releases {
		if len(keep) >= count {
			break
		}
		keep[release.name] = true
	}
	removed := 0
	for _, release := range releases {
		if keep[release.name] || pinned[release.name] {
			continue
		}
		path := filepath.Join(root, release.name)
		// Refuse a replaced directory (or a symlink) at deletion time.
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || !os.SameFile(info, release.info) {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return removed, fmt.Errorf("remove old TaskDeck release %q: %w", path, err)
		}
		removed++
	}
	return removed, nil
}

// Record literal paths under either the configured or resolved releases root.
// This includes an executable, cwd, argv, open file or mount beneath a release.
// Release names contain only safe ASCII characters; arbitrary path prefixes
// and sibling directories are ignored.
func noteReleaseReferences(value string, roots []string, pinned map[string]bool) {
	for _, root := range roots {
		prefix := root + string(filepath.Separator)
		rest := value
		for {
			i := strings.Index(rest, prefix)
			if i < 0 {
				break
			}
			rest = rest[i+len(prefix):]
			name := rest
			if j := strings.IndexAny(name, "/\x00 \t\r\n'\""); j >= 0 {
				name = name[:j]
			}
			if managedReleaseID(name) {
				pinned[name] = true
			}
		}
	}
}

func liveReleaseReferences(configured, resolved string) (map[string]bool, error) {
	pinned := make(map[string]bool)
	roots := []string{configured}
	if resolved != configured {
		roots = append(roots, resolved)
	}
	// Never descend into a mounted filesystem inside a release, including
	// bind mounts. Linux mountinfo escapes whitespace and backslashes.
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, fmt.Errorf("cannot inspect release mount points: %w", err)
	}
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")
	for _, line := range strings.Split(string(mounts), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 6 {
			noteReleaseReferences(unescape.Replace(fields[4]), roots, pinned)
		}
	}
	// Pin by file identity as well as path. This catches executables reached
	// through another symlink, bind mount, or hard link.
	releases, err := os.ReadDir(resolved)
	if err != nil {
		return nil, err
	}
	binaries := make(map[string]os.FileInfo)
	for _, entry := range releases {
		if managedReleaseDirectory(resolved, entry.Name()) {
			info, err := os.Stat(filepath.Join(resolved, entry.Name(), "taskdeck"))
			if err != nil {
				return nil, err
			}
			binaries[entry.Name()] = info
		}
	}
	processes, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("cannot inspect live TaskDeck processes: %w", err)
	}
	if _, err := os.Stat("/proc/self/exe"); err != nil {
		return nil, fmt.Errorf("cannot verify Linux process inventory: %w", err)
	}
	uid := strconv.Itoa(os.Getuid())
	for _, entry := range processes {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		base := filepath.Join("/proc", entry.Name())
		// Collect readable path and inode evidence even if status is hidden,
		// unavailable, or reports a different UID.
		args, argsErr := os.ReadFile(filepath.Join(base, "cmdline"))
		exe, exeErr := os.Readlink(filepath.Join(base, "exe"))
		noteReleaseReferences(string(args), roots, pinned)
		noteReleaseReferences(exe, roots, pinned)
		if info, err := os.Stat(filepath.Join(base, "exe")); err == nil {
			for name, binary := range binaries {
				if os.SameFile(info, binary) {
					pinned[name] = true
				}
			}
		}
		status, err := os.ReadFile(filepath.Join(base, "status"))
		owned := false
		if err == nil {
			for _, line := range strings.Split(string(status), "\n") {
				if strings.HasPrefix(line, "Uid:") {
					fields := strings.Fields(line)
					owned = len(fields) > 2 && (fields[1] == uid || fields[2] == uid)
					break
				}
			}
		} else if !os.IsNotExist(err) && !os.IsPermission(err) {
			return nil, err
		}
		comm, _ := os.ReadFile(filepath.Join(base, "comm"))
		taskdeckProcess := strings.Contains(strings.ToLower(string(comm)), "taskdeck") ||
			strings.Contains(strings.ToLower(string(args)), "taskdeck")
		if owned && (os.IsPermission(argsErr) || os.IsPermission(exeErr)) && taskdeckProcess {
			return nil, fmt.Errorf("cannot inspect live TaskDeck process %s; no releases removed", entry.Name())
		}
		if cwd, err := os.Readlink(filepath.Join(base, "cwd")); err == nil {
			noteReleaseReferences(cwd, roots, pinned)
		}
		// Deeper inspection is for same-user or recognizably TaskDeck processes.
		if !owned && !taskdeckProcess {
			continue
		}
		if maps, err := os.ReadFile(filepath.Join(base, "maps")); err == nil {
			noteReleaseReferences(string(maps), roots, pinned)
		}
		if fds, err := os.ReadDir(filepath.Join(base, "fd")); err == nil {
			for _, fd := range fds {
				if target, err := os.Readlink(filepath.Join(base, "fd", fd.Name())); err == nil {
					noteReleaseReferences(target, roots, pinned)
				}
			}
		}
	}
	return pinned, nil
}
