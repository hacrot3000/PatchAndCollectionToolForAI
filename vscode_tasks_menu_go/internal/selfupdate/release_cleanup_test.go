package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPruneReleaseDirectoriesProtectsCurrentRollbackAndLive(t *testing.T) {
	root := t.TempDir()
	names := []string{}
	for i := 0; i < 7; i++ {
		name := strings.Repeat(string(rune('1'+i)), 40)
		names = append(names, name)
		path := filepath.Join(root, name)
		makeFakeRelease(t, path)
		stamp := time.Unix(int64(i+1), 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	// Current and previous are deliberately the oldest two releases.
	current, previous := names[0], names[1]
	live := names[2]
	staging := filepath.Join(root, "."+names[3]+".new.123")
	makeFakeRelease(t, staging)
	unknown := filepath.Join(root, "user-data")
	makeFakeRelease(t, unknown)
	incomplete := filepath.Join(root, strings.Repeat("9", 40))
	if err := os.Mkdir(incomplete, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, strings.Repeat("8", 40))
	if err := os.Symlink(unknown, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	removed, err := pruneReleaseDirectories(root, current, previous, map[string]bool{live: true}, 3)
	if err != nil || removed != 3 {
		t.Fatalf("removed=%d err=%v; want 3", removed, err)
	}
	for _, path := range []string{filepath.Join(root,current), filepath.Join(root,previous), filepath.Join(root,live), filepath.Join(root,names[6]), staging, unknown, incomplete, link} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("protected path removed: %s: %v", path, err)
		}
	}
	for _, name := range names[3:6] {
		if _, err := os.Lstat(filepath.Join(root,name)); !os.IsNotExist(err) {
			t.Fatalf("old release retained: %s: %v", name, err)
		}
	}
	removed, err = pruneReleaseDirectories(root, current, previous, nil, 3)
	if err != nil || removed != 1 {
		t.Fatalf("second cleanup removed=%d err=%v; want 1 formerly live release", removed, err)
	}
}

func TestReleaseReferencesAndManagedIDs(t *testing.T) {
	root := "/mnt/Project Data/releases"
	id := strings.Repeat("a", 40)
	dev := "dev-20261201T120000Z-1234"
	pinned := map[string]bool{}
	noteReleaseReferences("python3\x00"+root+"/"+id+"/patchtool/python_patch_entry.py\x00"+root+"/"+dev+"/taskdeck", []string{root}, pinned)
	noteReleaseReferences(root+"-other/"+strings.Repeat("b",40)+"/taskdeck", []string{root}, pinned)
	if len(pinned) != 2 || !pinned[id] || !pinned[dev] {
		t.Fatalf("unexpected live refs: %v", pinned)
	}
	for _, invalid := range []string{"..", "../"+id, "."+id+".new.123", "dev-foo", "user-data"} {
		if managedReleaseID(invalid) {
			t.Fatalf("unmanaged name accepted: %q", invalid)
		}
	}
}

func TestPruneRejectsUnknownCurrent(t *testing.T) {
	root := t.TempDir()
	id := strings.Repeat("a", 40)
	path := filepath.Join(root,id)
	makeFakeRelease(t,path)
	if removed, err := pruneReleaseDirectories(root, "unknown", "", nil, 3); removed != 0 || err == nil {
		t.Fatalf("unsafe cleanup: removed=%d err=%v", removed, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestPruneGlobalReleasesPreservesActualRunningProcessAndRollback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process inventory")
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep unavailable")
	}
	program, err := os.ReadFile(sleep)
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(t.TempDir(), "Project Data", "taskdeck")
	bin := filepath.Join(t.TempDir(), "bin")
	t.Setenv("TASKDECK_APP_DIR", app)
	t.Setenv("TASKDECK_INSTALL_DIR", bin)
	root := filepath.Join(app, "releases")
	names := []string{}
	for i := 0; i < 6; i++ {
		name := strings.Repeat(string(rune('1'+i)), 40)
		names = append(names, name)
		path := filepath.Join(root, name)
		makeFakeRelease(t, path)
		stamp := time.Unix(int64(i+1), 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	current := filepath.Join(root, names[0])
	previous := filepath.Join(root, names[1])
	live := filepath.Join(root, names[2], "taskdeck")
	if err := InstallGlobalRelease(current, names[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, program, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(live, "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	removed, err := PruneGlobalReleases(filepath.Join(previous, "taskdeck"))
	if err != nil || removed != 2 {
		t.Fatalf("removed=%d err=%v; want 2", removed, err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("live executable was removed: %v", err)
	}
	if got := releaseIDForPath(root, filepath.Join(app, previousReleaseLink)); got != names[1] {
		t.Fatalf("wrong rollback marker: %q", got)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	removed, err = PruneGlobalReleases("")
	if err != nil || removed != 1 {
		t.Fatalf("after process exit removed=%d err=%v; want 1", removed, err)
	}
	if _, err := os.Stat(filepath.Join(previous, "taskdeck")); err != nil {
		t.Fatalf("rollback release was removed: %v", err)
	}
}
