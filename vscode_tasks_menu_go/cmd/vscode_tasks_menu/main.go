package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"bletonfc/vscode_tasks_menu/internal/broker"
	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/dbmongo"
	"bletonfc/vscode_tasks_menu/internal/dbmysql"
	"bletonfc/vscode_tasks_menu/internal/dbredis"
	"bletonfc/vscode_tasks_menu/internal/dbsqlite"
	"bletonfc/vscode_tasks_menu/internal/gittextconv"
	"bletonfc/vscode_tasks_menu/internal/gitrebaseeditor"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/remoteportal"
	"bletonfc/vscode_tasks_menu/internal/selfupdate"
	"bletonfc/vscode_tasks_menu/internal/server"
	"bletonfc/vscode_tasks_menu/internal/sshaskpass"
	"bletonfc/vscode_tasks_menu/internal/state"
	"bletonfc/vscode_tasks_menu/internal/tlscert"
	terminalui "bletonfc/vscode_tasks_menu/internal/terminal"
)

var buildRevision = "dev"
var activeWorkspaceForUpdateCheck string

const reloadConfigSignal = syscall.Signal(1)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "activate-installer-release" {
		if len(os.Args) != 4 {
			fatalIf(fmt.Errorf("usage: taskdeck activate-installer-release PREPARED_RELEASE RELEASE_ID"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		result, err := selfupdate.ActivateInstallerRelease(ctx, os.Args[2], os.Args[3])
		fatalIf(err)
		reportReleaseCleanup(result.Removed, result.Warning)
		return
	}
    // Same-user, non-interactive PATCH remote SSH bridge; the bridge itself
    // enforces the profile and read-only command whitelist.
    if len(os.Args) > 1 && os.Args[1] == "patch-ssh-command" {
        if len(os.Args) != 4 || os.Args[2] != "--workspace" {
            fatalIf(fmt.Errorf("usage: taskdeck patch-ssh-command --workspace ABSOLUTE_PATH (validated JSON request on stdin)"))
            return
        }
        fatalIf(runPatchSSHCLI(os.Args[3], os.Stdin, os.Stdout, os.Stderr))
        return
    }
    // A same-user internal COLLECT bridge, not an HTTP endpoint or raw SQL
    // console. The helper itself verifies workspace identity and shared mode.
    if len(os.Args) > 1 && os.Args[1] == "collect-db-select" {
        if len(os.Args) != 4 || os.Args[2] != "--workspace" {
            fatalIf(fmt.Errorf("usage: taskdeck collect-db-select --workspace ABSOLUTE_PATH (JSON request on stdin)"))
            return
        }
        fatalIf(runCollectDBSelect(os.Args[3], os.Stdin, os.Stdout))
        return
    }
	// Host-only key approval is a LOCAL CLI subcommand. No HTTP route,
	// PHP Portal admin account or Relay ticket can execute it.
	if len(os.Args)>1 && os.Args[1]=="remote-key" {
		fatalIf(runHostRemoteKeyCLI(os.Args[2:]))
		return
	}
	if mode := gitrebaseeditor.ActiveMode(); mode != "" {
		if err := gitrebaseeditor.Run(mode, os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "TaskDeck Git rebase editor failed:", err)
			os.Exit(1)
		}
		return
	}
	if os.Getenv("TASKDECK_SSH_ASKPASS") == "1" {
		prompt := strings.Join(os.Args[1:], " ")
		if err := sshaskpass.RunHelper(
			os.Getenv("TASKDECK_SSH_ASKPASS_SOCKET"),
			os.Getenv("TASKDECK_SSH_ASKPASS_TOKEN"),
			prompt,
			os.Stdout,
		); err != nil {
			fmt.Fprintln(os.Stderr, "TaskDeck SSH askpass failed:", err)
			os.Exit(1)
		}
		return
	}
	workspace := flag.String("workspace", "", "workspace chứa .vscode/tasks.json")
	initTasks := flag.Bool("init-tasks", false, "tự tạo .vscode/tasks.json theo project khi thiếu, không cần xác nhận tương tác")
	serve := flag.Bool("serve", false, "chạy HTTP server foreground (internal)")
	terminal := flag.Bool("terminal", false, "mở terminal menu native Go")
	noBrowser := flag.Bool("no-browser", false, "không tự mở trình duyệt")
	openBrowserRequested := flag.Bool("open-browser", false, "buộc mở trình duyệt khi khởi chạy workspace (dành cho launcher)")
	statusOnly := flag.Bool("status", false, "in trạng thái daemon rồi thoát")
	stopDaemonFlag := flag.Bool("stop-daemon", false, "dừng daemon của workspace rồi thoát")
	restartDaemon := flag.Bool("restart-daemon", false, "dừng daemon cũ rồi khởi động lại")
	reloadConfigFlag := flag.Bool("reload-config", false, "nạp lại .vscode/vscode_tasks_menu.ini và restart web daemon, giữ nguyên session broker")
	selfUpdateFlag := flag.Bool("self-update", false, "kiểm tra, xác nhận và cài bản mới nhất từ GitHub")
	cleanupReleases := flag.Bool("cleanup-releases", false, "dọn release TaskDeck cũ, giữ bản hiện tại, rollback và release đang sử dụng")
	selfUpdateAuto := flag.Bool("self-update-auto", false, "tự xác nhận self-update (internal)")
	sessionBroker := flag.Bool("session-broker", false, "chạy session broker foreground (internal)")
	versionFlag := flag.Bool("version", false, "in revision của binary rồi thoát")
	gitTextconv := flag.Bool("git-textconv", false, "normalize standalone CR for Git textconv (internal)")
	handoffFD := flag.Int("handoff-fd", -1, "inherited listener fd (internal)")
	listenAddr := flag.String("listen-addr", "", "listener address override (internal)")
	selfUpdateID := flag.String("self-update-id", "", "self-update handoff id (internal)")
	cleanupLegacy := flag.Bool("cleanup-legacy", false, "dọn thành phần TaskDeck/Patch Tool legacy đã xác minh trong workspace")
	sharedAdmin := flag.String("shared-admin-bootstrap", "", "tạo admin đầu tiên trong identity DB trống (username)")
	sharedPasswordStdin := flag.Bool("shared-admin-password-stdin", false, "đọc password bootstrap từ stdin riêng thay vì nhập ẩn")
	sharedIdentityBackup := flag.String("shared-identity-backup", "", "tạo snapshot nhất quán của shared identity DB ra FILE")
	sharedIdentityRestore := flag.String("shared-identity-restore", "", "khôi phục shared identity DB từ FILE và tạo safety backup trước restore")
	sharedPasswordReset := flag.String("shared-password-reset", "", "reset password của global shared identity (username)")
	sharedPasswordResetStdin := flag.Bool("shared-password-reset-stdin", false, "đọc password reset từ stdin riêng thay vì nhập ẩn")
	dbAdapter := flag.String("db-adapter", "", "chạy database adapter foreground (internal)")
 restrictedMode:=flag.Bool("restricted",false,"enable startup-only Restricted Developer security policy")
 restrictedFile:=flag.String("restricted-policy","","absolute path to restricted policy JSON (requires --restricted)")
 restrictedVisible:=flag.Int("restricted-visible-lines",-1,"max visible source lines per request (restricted only)")
 restrictedCopy:=flag.Int("restricted-copy-lines",-1,"max copy lines (restricted only)")
 restrictedCopyBytes:=flag.Int("restricted-copy-bytes",-1,"max clipboard bytes (restricted only)")
 restrictedPerFile:=flag.Int("restricted-per-file-lines",-1,"max unique source lines per file (restricted only)")
 restrictedPerDay:=flag.Int("restricted-per-day-lines",-1,"max unique source lines per day (restricted only)")
 restrictedPercent:=flag.Int("restricted-reveal-percent",-1,"max percent of a single file revealed (restricted only)")
 restrictedCommands:=flag.String("restricted-commands","","allowed gateway command groups: git,ls,pwd or none")
 restrictedFingerprint:=flag.String("restricted-fingerprint","","immutable policy fingerprint for daemon handoff (internal)")
	flag.Parse()

	if *cleanupReleases {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		unlock, err := selfupdate.AcquireGlobalUpdateLock(ctx)
		fatalIf(err)
		removed, err := selfupdate.PruneGlobalReleases("")
		unlock()
		reportReleaseCleanup(removed, err)
		fatalIf(err)
		fmt.Printf("Đã dọn %d release TaskDeck cũ.\n", removed)
		return
	}

	if adapter := strings.ToLower(strings.TrimSpace(*dbAdapter)); adapter != "" {
		switch adapter {
		case "mysql":
			exe, err := os.Executable()
			fatalIf(err)
			fatalIf(dbmysql.RunAdapter(context.Background(), exe))
			return
		case "redis":
			exe, err := os.Executable()
			fatalIf(err)
			fatalIf(dbredis.RunAdapter(context.Background(), exe))
			return
		case "mongo":
			exe, err := os.Executable()
			fatalIf(err)
			fatalIf(dbmongo.RunAdapter(context.Background(), exe))
			return
		case "sqlite":
			exe, err := os.Executable()
			fatalIf(err)
			fatalIf(dbsqlite.RunAdapter(context.Background(), exe))
			return
		default:
			fatalIf(fmt.Errorf("unsupported database adapter %q", adapter))
			return
		}
	}

	if *versionFlag {
		fmt.Printf("taskdeck revision=%s\n", buildRevision)
		return
	}
	if *gitTextconv {
		if flag.NArg() != 1 {
			fatalIf(fmt.Errorf("--git-textconv requires exactly one file path"))
		}
		fatalIf(gittextconv.NormalizeFile(flag.Arg(0), os.Stdout))
		return
	}

	patchCommand := flag.NArg() > 0 && flag.Arg(0) == "patch"
    // Only a normal foreground CLI launch may interactively propose a project
    // scaffold. Internal services/maintenance invocations never prompt.
    normalLaunch := !(*serve || *sessionBroker || *statusOnly || *stopDaemonFlag ||
        *restartDaemon || *reloadConfigFlag || *selfUpdateFlag || *selfUpdateAuto ||
        *cleanupLegacy || *sharedAdmin != "" || *sharedIdentityBackup != "" ||
        *sharedIdentityRestore != "" || *sharedPasswordReset != "" ||
        *sharedPasswordStdin || *sharedPasswordResetStdin ||
        *handoffFD != -1 || *selfUpdateID != "" || patchCommand || flag.NArg()!=0)
    if *initTasks && !normalLaunch {
        fatalIf(fmt.Errorf("--init-tasks chỉ dùng khi mở workspace thông thường"))
    }
    stdinInteractive := false
    if info, statErr := os.Stdin.Stat(); statErr == nil {
        stdinInteractive = info.Mode()&os.ModeCharDevice != 0
    }
    if normalLaunch {
        fatalIf(bootstrapWorkspaceTasks(*workspace,os.Stdin,os.Stdout,stdinInteractive,*initTasks))
    }
	ws, err := resolveWorkspace(*workspace)
	fatalIf(err)
	// Initialize missing identities for both new and already-running workspaces.
	// A malformed existing config must fail closed rather than creating a new ID.
	_, err = patchtool.EnsureProjectIdentity(ws)
	fatalIf(err)
	if *sharedIdentityBackup != "" || *sharedIdentityRestore != "" {
		if (*sharedIdentityBackup != "" && *sharedIdentityRestore != "") ||
			*sharedAdmin != "" || *sharedPasswordStdin || *sharedPasswordReset != "" || *sharedPasswordResetStdin ||
			*serve || *sessionBroker || *terminal ||
			*selfUpdateFlag || *selfUpdateAuto || *cleanupLegacy || *statusOnly || *stopDaemonFlag ||
			*restartDaemon || *reloadConfigFlag || *noBrowser || *handoffFD != -1 ||
			strings.TrimSpace(*listenAddr) != "" || strings.TrimSpace(*selfUpdateID) != "" ||
			patchCommand || flag.NArg() != 0 {
			fatalIf(fmt.Errorf("shared identity backup/restore is a standalone maintenance command"))
		}
		cfg, _, err := config.Load(ws)
		fatalIf(err)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if *sharedIdentityBackup != "" {
			path, err := runSharedIdentityBackup(ctx, ws, cfg, *sharedIdentityBackup)
			fatalIf(err)
			fmt.Printf("Đã tạo shared identity backup: %s\n", path)
		} else {
			source, safety, err := runSharedIdentityRestore(ctx, ws, cfg, *sharedIdentityRestore)
			fatalIf(err)
			fmt.Printf("Đã restore shared identity DB từ: %s\n", source)
			fmt.Printf("Safety backup trước restore: %s\n", safety)
		}
		return
	}
	if *sharedPasswordReset != "" || *sharedPasswordResetStdin {
		if *sharedPasswordReset == "" || *sharedAdmin != "" || *sharedPasswordStdin ||
			*sharedIdentityBackup != "" || *sharedIdentityRestore != "" || *serve || *sessionBroker ||
			*terminal || *selfUpdateFlag || *selfUpdateAuto || *cleanupLegacy || *statusOnly ||
			*stopDaemonFlag || *restartDaemon || *reloadConfigFlag || *noBrowser || *handoffFD != -1 ||
			strings.TrimSpace(*listenAddr) != "" || strings.TrimSpace(*selfUpdateID) != "" ||
			patchCommand || flag.NArg() != 0 {
			fatalIf(fmt.Errorf("--shared-password-reset is a standalone maintenance command and requires a username"))
		}
		cfg, _, err := config.Load(ws)
		fatalIf(err)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		var password string
		if *sharedPasswordResetStdin {
			password, err = readBootstrapPassword(os.Stdin)
		} else {
			password, err = identity.PromptNewPassword(ctx, os.Stdin, os.Stderr)
		}
		fatalIf(err)
		fatalIf(runSharedPasswordReset(ctx, ws, cfg, *sharedPasswordReset, password))
		password = ""
		fmt.Printf("Đã reset password cho shared identity %s; toàn bộ login session của user đã bị revoke.\n", strings.TrimSpace(*sharedPasswordReset))
		return
	}
	if *sharedAdmin != "" || *sharedPasswordStdin {
		if *sharedAdmin == "" || *sharedIdentityBackup != "" || *sharedIdentityRestore != "" ||
			*sharedPasswordReset != "" || *sharedPasswordResetStdin || *serve || *sessionBroker ||
			*terminal || *selfUpdateFlag || *selfUpdateAuto || *cleanupLegacy || *statusOnly ||
			*stopDaemonFlag || *restartDaemon || *reloadConfigFlag || *noBrowser || *handoffFD != -1 ||
			strings.TrimSpace(*listenAddr) != "" || strings.TrimSpace(*selfUpdateID) != "" ||
			patchCommand || flag.NArg() != 0 {
			fatalIf(fmt.Errorf("--shared-admin-bootstrap requires a username and cannot be combined with other commands"))
		}
		cfg, _, err := config.Load(ws)
		fatalIf(err)
		fatalIf(runSharedAdminBootstrap(ws, cfg, *sharedAdmin, *sharedPasswordStdin))
		return
	}
	if *cleanupLegacy {
		if taskdeckSourceRepository(ws) {
			fmt.Println("Bỏ qua cleanup: workspace hiện tại là source repo TaskDeck.")
			return
		}
		fatalIf(cleanupLegacyTaskdeckArtifacts(ws, true))
		fatalIf(cleanupLegacyPatchRuntime(ws, true))
		return
	}
	if !*serve && !*sessionBroker && !*gitTextconv && !*selfUpdateAuto && !*openBrowserRequested {
		maybeOfferLegacyCleanup(ws)
	}
	if patchCommand {
		os.Exit(runPatchCLI(ws, flag.Args()[1:]))
	}
	if *sessionBroker {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		fatalIf(broker.Run(ctx, ws, log.New(os.Stdout, "", log.LstdFlags)))
		return
	}
	if *terminal {
		fatalIf(terminalui.Run(ws))
		return
	}
	cfg, cfgPath, err := config.Load(ws)
 fatalIf(err)
 fatalIf(applyRestrictedStartup(&cfg,restrictedCLIOptions{
  Enabled:*restrictedMode,File:*restrictedFile,VisibleLines:*restrictedVisible,
  CopyLines:*restrictedCopy,CopyBytes:*restrictedCopyBytes,PerFileLines:*restrictedPerFile,
  PerDayLines:*restrictedPerDay,RevealPercent:*restrictedPercent,
  Commands:*restrictedCommands,Fingerprint:*restrictedFingerprint,
 }))
 if *serve {
		fatalIf(serveForeground(ws, cfg, cfgPath, *handoffFD, *listenAddr, *selfUpdateID))
		return
	}
	if *selfUpdateFlag || *selfUpdateAuto {
		// Reaching this branch is already an explicit update request. The CLI
		// updater must remain usable even when the currently running web UI is
		// broken, so it never waits for browser confirmation.
		externalStartup, externalErr := server.LoadLocalExternalStartup(ws, cfg)
		fatalIf(externalErr)
		if externalStartup != nil {
			fatalIf(fmt.Errorf("managed OpenCode deployment requires administrator-controlled service update"))
			return
		}
		fatalIf(runSelfUpdate(ws, cfg))
		return
	}

	startLock, err := state.AcquireStartLock(ws)
	fatalIf(err)
	defer startLock.Close()

	if *reloadConfigFlag {
		fatalIf(reloadDaemonConfig(ws, cfg, cfgPath))
		return
	}
	if *statusOnly {
		printDaemonStatus(ws, cfg)
		return
	}
	if *stopDaemonFlag || *restartDaemon {
		fatalIf(stopExistingDaemon(ws))
		if *stopDaemonFlag && !*restartDaemon {
			return
		}
	}

	if st, err := state.Load(ws); err == nil && state.Healthy(st) {
  // Never report success for --restricted if an older daemon is already
  // running with a different (or unknown) launch policy. Requiring an
  // explicit restart avoids silently attaching to an unrestricted server.
  if cfg.Restricted!=nil {
   fatalIf(fmt.Errorf("restricted startup requires a fresh daemon; stop or explicitly restart TaskDeck using the restricted flags"))
   return
  }
		fmt.Println(st.URL)
		printRemoteFirewallGuidance(os.Stdout, cfg, st.Address)
		printRemoteSecurityWarning(cfg)
		printTLSStatus(ws, cfg)
		if (cfg.OpenBrowser || *openBrowserRequested) && !*noBrowser {
			_ = openBrowser(st.URL)
		}
		return
	}
	state.Remove(ws)
	fatalIf(startDaemon(ws))
	st, err := waitForDaemon(ws, 5*time.Second, 0)
	fatalIf(err)
	fmt.Println(st.URL)
	printRemoteFirewallGuidance(os.Stdout, cfg, st.Address)
	printRemoteSecurityWarning(cfg)
	printTLSStatus(ws, cfg)
	if (cfg.OpenBrowser || *openBrowserRequested) && !*noBrowser {
		_ = openBrowser(st.URL)
	}
}

func runPatchCLI(workspace string, args []string) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TaskDeck Patch: cannot resolve executable: %v\n", err)
		return 2
	}
	runtimeSpec, err := patchtool.Resolve(workspace, exe)
	if err != nil {
		fmt.Fprintf(os.Stderr, "TaskDeck Patch: %v\n", err)
		return 2
	}
	command, commandArgs, err := runtimeSpec.Command(workspace, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "TaskDeck Patch: %v\n", err)
		return 2
	}
	cmd := exec.Command(command, commandArgs...)
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(), "PTV_TASKDECK_EXECUTABLE="+exe)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "TaskDeck Patch: start failed: %v\n", err)
		return 2
	}
	return 0
}

func taskdeckRepositoryRemote(text string) bool {
	normalized := strings.ToLower(text)
	normalized = strings.ReplaceAll(normalized, "git@github.com:", "github.com/")
	normalized = strings.ReplaceAll(normalized, "ssh://git@github.com/", "github.com/")
	normalized = strings.ReplaceAll(normalized, "https://github.com/", "github.com/")
	return strings.Contains(normalized, "github.com/hacrot3000/patchandcollectiontoolforai")
}

func taskdeckSourceRepository(workspace string) bool {
	if _, err := os.Stat(filepath.Join(workspace, "vscode_tasks_menu_go", "go.mod")); err != nil {
		return false
	}

	gitConfig := filepath.Join(workspace, ".git", "config")
	if data, err := os.ReadFile(gitConfig); err == nil {
		return taskdeckRepositoryRemote(string(data))
	}

	// Git worktrees store .git as a file, so fall back to git only for that
	// layout. The Git root must still be exactly the active workspace.
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		workspaceAbs = filepath.Clean(workspace)
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return false
	}
	rootCmd := exec.Command(gitPath, "-C", workspace, "rev-parse", "--show-toplevel")
	out, err := rootCmd.Output()
	if err != nil {
		return false
	}
	rootAbs, err := filepath.Abs(strings.TrimSpace(string(out)))
	if err != nil {
		rootAbs = filepath.Clean(strings.TrimSpace(string(out)))
	}
	if filepath.Clean(rootAbs) != filepath.Clean(workspaceAbs) {
		return false
	}
	remoteCmd := exec.Command(gitPath, "-C", workspace, "remote", "-v")
	remotes, err := remoteCmd.Output()
	return err == nil && taskdeckRepositoryRemote(string(remotes))
}

func legacyTaskdeckArtifacts(workspace string) []string {
	candidates := []string{
		filepath.Join(workspace, "vscode_tasks_menu"),
		filepath.Join(workspace, "vscode_tasks_menu_go"),
	}
	found := make([]string, 0, len(candidates))
	for _, path := range candidates {
		if _, err := os.Lstat(path); err == nil {
			found = append(found, path)
		}
	}
	return found
}

func cleanupLegacyTaskdeckArtifacts(workspace string, forcePrompt bool) error {
	if taskdeckSourceRepository(workspace) {
		if forcePrompt {
			fmt.Println("Bỏ qua cleanup: workspace hiện tại là source repo TaskDeck.")
		}
		return nil
	}
	artifacts := legacyTaskdeckArtifacts(workspace)
	if len(artifacts) == 0 {
		if forcePrompt {
			fmt.Println("Không còn thành phần TaskDeck legacy trong workspace.")
		}
		return nil
	}
	stdinInfo, err := os.Stdin.Stat()
	if err != nil || stdinInfo.Mode()&os.ModeCharDevice == 0 {
		if forcePrompt {
			return fmt.Errorf("cleanup cần chạy từ terminal tương tác")
		}
		return nil
	}
	fmt.Println("Phát hiện thành phần TaskDeck legacy trong project:")
	for _, path := range artifacts {
		fmt.Println(" -", filepath.Base(path))
	}
	fmt.Print("Dọn dẹp và xóa các thành phần cũ này? [y/N]: ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
	default:
		fmt.Println("Đã bỏ qua cleanup.")
		return nil
	}
	for _, path := range artifacts {
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("không xóa được %s: %w", path, err)
		}
		fmt.Println("Đã xóa:", path)
	}
	return nil
}

func printLegacyPatchPaths(label string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Printf("%s (%d):\n", label, len(values))
	limit := len(values)
	if limit > 12 {
		limit = 12
	}
	for _, value := range values[:limit] {
		fmt.Println(" -", value)
	}
	if len(values) > limit {
		fmt.Printf(" - ... và %d file khác\n", len(values)-limit)
	}
}

func cleanupLegacyPatchRuntime(workspace string, forcePrompt bool) error {
	if taskdeckSourceRepository(workspace) {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		if forcePrompt {
			return fmt.Errorf("resolve executable for Patch migration: %w", err)
		}
		return nil
	}
	plan, err := patchtool.PlanLegacyMigration(workspace, exe)
	if err != nil {
		if forcePrompt {
			return fmt.Errorf("kiểm tra Patch Tool legacy: %w", err)
		}
		return nil
	}
	if !plan.Present {
		if forcePrompt {
			fmt.Println("Không còn Patch Tool runtime legacy cần migrate trong workspace.")
		}
		return nil
	}
	if !plan.Safe {
		if forcePrompt {
			fmt.Println("Giữ nguyên Patch Tool runtime legacy vì không thể xác minh an toàn toàn bộ nội dung.")
			printLegacyPatchPaths("File đã sửa hoặc khác checksum", plan.Modified)
			printLegacyPatchPaths("File lạ/không thuộc bundled runtime", plan.Unknown)
		}
		return nil
	}

	stdinInfo, err := os.Stdin.Stat()
	if err != nil || stdinInfo.Mode()&os.ModeCharDevice == 0 {
		if forcePrompt {
			return fmt.Errorf("Patch runtime migration cần chạy từ terminal tương tác")
		}
		return nil
	}
	fmt.Printf("Phát hiện Patch Tool runtime legacy đã xác minh (%d file): %s\n", len(plan.Verified), plan.LegacyRoot)
	fmt.Print("Chuyển sang TaskDeck global và giữ launcher tương thích taskdeck patch? [y/N]: ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
	default:
		fmt.Println("Đã bỏ qua Patch runtime migration.")
		return nil
	}
	applied, err := patchtool.ApplyLegacyMigration(workspace, exe)
	if err != nil {
		return fmt.Errorf("Patch runtime migration thất bại: %w", err)
	}
	fmt.Printf("Đã migrate Patch Tool legacy: %d file đã xác minh; launcher cũ (nếu có) nay chuyển tiếp sang taskdeck patch.\n", len(applied.Verified))
	return nil
}

func maybeOfferLegacyCleanup(workspace string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	global, err := selfupdate.GlobalBinaryPath()
	if err != nil {
		return
	}
	runningGlobal := selfupdate.SameExecutablePath(exe, global)
	if !runningGlobal && filepath.Base(exe) == "taskdeck" && selfupdate.ExecutableExists(global) {
		runningGlobal = true
	}
	if !runningGlobal {
		return
	}
	fmt.Println("TaskDeck đang chạy từ global app:", global)
	if err := cleanupLegacyTaskdeckArtifacts(workspace, false); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: legacy cleanup: %v\n", err)
	}
	if err := cleanupLegacyPatchRuntime(workspace, false); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: Patch runtime migration: %v\n", err)
	}
}

func resolveWorkspace(value string) (string, error) {
	if value == "" {
		var err error
		value, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(abs, ".vscode", "tasks.json")); err != nil {
		return "", fmt.Errorf("không tìm thấy %s/.vscode/tasks.json", abs)
	}
	return abs, nil
}

func resolveTLSForServe(workspace string, cfg config.Config, updateID string) (tlscert.Result, error) {
	if strings.TrimSpace(updateID) != "" {
		return tlscert.ResolveForSelfUpdate(workspace, cfg)
	}
	return tlscert.Resolve(workspace, cfg)
}

func serveForeground(ws string, cfg config.Config, cfgPath string, handoffFD int, listenAddr, updateID string) error {
	externalStartup, err := server.LoadLocalExternalStartup(ws, cfg)
	if err != nil { return err }
	if externalStartup != nil && (handoffFD >= 3 || updateID != "") {
		return fmt.Errorf("managed OpenCode deployment does not support automatic binary handoff")
	}
	activeWorkspaceForUpdateCheck = ws
	defer func() { activeWorkspaceForUpdateCheck = "" }()
	if err := state.EnsureDir(ws); err != nil {
		return err
	}
	daemonLock, err := acquireDaemonLock(ws, handoffFD >= 3)
	if err != nil {
		return err
	}
	defer daemonLock.Close()

	tlsResult, err := resolveTLSForServe(ws, cfg, updateID)
	if err != nil {
		return err
	}
	if cfg.TLS() {
		cfg.TLSCert = tlsResult.CertPath
		cfg.TLSKey = tlsResult.KeyPath
	}

	ln, err := createListener(cfg, handoffFD, listenAddr)
	if err != nil {
		return err
	}
	if err := cfg.ValidateListenerAddress(ln.Addr().String()); err != nil {
		_ = ln.Close()
		return fmt.Errorf("listener security validation: %w", err)
	}
	if externalStartup != nil {
		host, _, addressErr := net.SplitHostPort(ln.Addr().String())
		ip := net.ParseIP(host)
		if addressErr != nil || ip == nil || !ip.IsLoopback() {
			_ = ln.Close()
			return fmt.Errorf("managed OpenCode deployment requires a private loopback listener")
		}
	}
	url := publicURLForListener(cfg, ln)
	healthURL := healthURLForListener(cfg, ln)
	controlToken, err := state.NewControlToken()
	if err != nil {
		_ = ln.Close()
		return err
	}
	st := state.New(ws, url, healthURL, ln.Addr().String())
	st.ControlToken = controlToken
	if err := state.Save(st); err != nil {
		_ = ln.Close()
		return err
	}
	defer state.RemoveIfPID(ws, os.Getpid())

	logger := log.New(os.Stdout, "", log.LstdFlags)
	logger.Printf("workspace=%s", ws)
	logger.Printf("config=%s", cfgPath)
	logger.Printf("url=%s", url)
	if cfg.TLS() {
		if tlsResult.Auto {
			mode := "reused"
			if tlsResult.Created {
				mode = "created"
			}
			logger.Printf("https=self-signed mode=%s cert=%s", mode, tlsResult.CertPath)
		} else {
			logger.Printf("https=configured cert=%s", tlsResult.CertPath)
		}
	}
	for _, line := range remoteFirewallGuidance(cfg, ln.Addr().String()) {
		logger.Print(line)
	}
	if updateID != "" {
		logger.Printf("self-update handoff=%s revision=%s", updateID, buildRevision)
	}
	if warning := server.RemoteWarning(cfg); warning != "" {
		logger.Print(warning)
	}
	brokerClient, err := broker.EnsureClient(ws, logger)
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer brokerClient.Close()
	sessionService := broker.NewCompatibilityService(brokerClient)
	defer sessionService.Close()
 if cfg.Restricted!=nil && len(sessionService.List())!=0 {
  // A persistent broker may contain PTYs created before the launch-only
  // policy existed. Reattaching to them would bypass the command gateway.
  _=ln.Close()
  return fmt.Errorf("restricted startup refused: existing broker sessions must be stopped and removed before launch")
 }
	if sessionService.NeedsPatchProtocolFallback() {
		logger.Printf("session broker predates Patch protocol capabilities; preserving broker-owned terminals and using daemon-local Patch protocol sessions")
	}
	var identityStore identity.Store
	if cfg.SharedServerEnabled {
		dbPath, resolveErr := identity.ResolveDBPathForWorkspace(cfg.SharedIdentityDB, ws)
		if resolveErr != nil {
			_ = ln.Close()
			return fmt.Errorf("resolve shared identity DB: %w", resolveErr)
		}
		identityStore, err = identity.OpenSQLiteStore(context.Background(), dbPath)
		if err != nil {
			_ = ln.Close()
			return fmt.Errorf("open shared identity DB: %w", err)
		}
		defer identityStore.Close()
		logger.Printf("shared-server project=%s identity_db=%s", cfg.SharedProjectID, dbPath)
	}
	dbRuntime, err := newDatabaseRuntime(ws, logger)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("initialize database runtime: %w", err)
	}
	defer dbRuntime.Close()
	srv := &server.Server{
		Workspace: ws,
		Config: cfg,
		Log: logger,
		Sessions: sessionService,
		Identity: identityStore,
		InternalControlToken: controlToken,
		DBAdapters: dbRuntime.Registry,
		DBSessions: dbRuntime.Sessions,
		SSHTunnels: dbRuntime.Tunnels,
		ConnectionSecrets: dbRuntime.Secrets,
		OpenWorkspace: launchTaskdeckWorkspace,
		ExternalAgentStartup: externalStartup,
	}
	// Remote presence is an opt-in outbound-only daemon concern. No HTTP/WS
	// TaskDeck handlers or terminal input are exposed through the Portal.
	if cfg.RemoteAccessEnabled {
		keyPath, pathErr := remoteportal.DefaultIdentityPath(ws)
		if pathErr != nil {
			_ = ln.Close()
			return fmt.Errorf("remote identity location: %w", pathErr)
		}
		agent, agentErr := remoteportal.NewAgent(cfg.RemotePortalURL, keyPath, nil)
		if agentErr != nil {
			_ = ln.Close()
			return fmt.Errorf("remote agent initialization: %w", agentErr)
		}
		if cfg.RemotePortalPublicKey!="" {
			// Locally pinned public key only. A Relay/browser response must
			// never be used as authority to replace the Portal trust root.
			if err:=agent.ConfigurePortalGrantKey(cfg.RemotePortalPublicKey);err!=nil {
				_ = ln.Close()
				return fmt.Errorf("remote Portal verification pin: %w",err)
			}
		}
		// Explicit LOCAL opt-in. Enabling Portal's experimental UI alone
		// must never activate a password-check callback on TaskDeck.
		// Production Remote commands remain disabled even when this is on.
		if os.Getenv("TASKDECK_REMOTE_LOGIN_PROBE")=="1" {
            // Only the real local SQLite identity can authorize a pre-password
            // software key check. PHP ticket subjects never supply user IDs.
            if err:=agent.ConfigureClientKeyLocalUserLookup(srv.LookupRemoteClientLocalUserID);err!=nil {
                _ = ln.Close()
                return fmt.Errorf("remote client key lookup: %w",err)
            }
			if os.Getenv("TASKDECK_REMOTE_APP_PING")=="1" {
                if err:=agent.ConfigureEncryptedApplicationSession(srv.StartEncryptedRemotePingHost);err!=nil {
                    _=ln.Close()
                    return fmt.Errorf("remote app ping host gate: %w",err)
                }
            }
			if err:=agent.ConfigureEncryptedLoginVerifier(srv.VerifyEncryptedRemoteLogin);err!=nil {
				_ = ln.Close()
				return fmt.Errorf("remote login probe: %w",err)
			}
			logger.Print("experimental E2EE login-only credential verification enabled (no HTTP/PTY access)")
		}
		presenceCtx, stopPresence := context.WithCancel(context.Background())
		defer stopPresence()
		logger.Printf("remote presence enabled device=%s (no remote control endpoint)", agent.DeviceID())
		go func() {
			// Do not advertise this TaskDeck as online until its own HTTP server
			// has completed startup and passed a local health request.
			for !state.Healthy(st) {
				select {
				case <-presenceCtx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
			}
			if cfg.RemoteRelayURL != "" {
				// Outbound device identity + ping/pong only; no HTTP/PTY forwarding.
				go remoteportal.RunRelayLink(presenceCtx, agent, cfg.RemoteRelayURL, func(err error) {
					if err != nil { logger.Printf("relay presence warning: %v", err) }
				})
			}
			remoteportal.RunPresence(presenceCtx, agent, 20*time.Second, func(err error) {
				if err != nil {
					logger.Printf("remote heartbeat error (local TaskDeck unaffected): %v", err)
				}
			})
		}()
	}

	server.RegisterSelfUpdateCheck(srv, func(ctx context.Context) (server.SelfUpdateCheckResult, error) {
		return checkSelfUpdate(ctx, ws)
	})
	defer server.RegisterSelfUpdateCheck(srv, nil)
	server.RegisterSelfUpdateStart(srv, func() error {
		if externalStartup != nil { return fmt.Errorf("managed OpenCode deployment requires administrator-controlled service update") }
		return startAutoSelfUpdate(ws)
	})
	defer server.RegisterSelfUpdateStart(srv, nil)

	// During self-update the independent broker normally survives the web-daemon
	// replacement. Reuse those exact sessions first so task processes, PTYs,
	// session IDs and scrollback remain intact. Only recreate saved terminals when
	// the broker is genuinely empty (for example the first migration from an old
	// non-broker build).
	if updateID != "" {
		liveSessions, listErr := brokerClient.ListWithError()
		switch {
		case listErr != nil:
			logger.Printf("self-update broker session discovery warning: %v", listErr)
			_, _ = selfupdate.Update(ws, updateID, "completed", "Update completed; daemon is ready and will retry broker session discovery.", url, listErr.Error())
		case len(liveSessions) > 0:
			running := 0
			for _, meta := range liveSessions {
				if meta.Status == "running" {
					running++
				}
			}
			logger.Printf("self-update reconnected broker sessions=%d running=%d", len(liveSessions), running)
			_, _ = selfupdate.Update(ws, updateID, "completed", fmt.Sprintf("Update completed; reconnected %d broker sessions (%d running).", len(liveSessions), running), url, "")
		default:
			restored, warnings, restoreErr := srv.RestoreProjectTerminalsForStartup()
			if restoreErr != nil {
				logger.Printf("self-update terminal restore failed: %v", restoreErr)
				_, _ = selfupdate.Update(ws, updateID, "completed", "Update completed; daemon is ready but saved terminals could not be restored: "+restoreErr.Error(), url, "")
			} else {
				logger.Printf("self-update restored terminal sessions=%d", restored)
				for _, warning := range warnings {
					logger.Printf("terminal restore warning: %s", warning)
				}
				message := "Update completed; daemon is ready."
				if restored > 0 {
					message = fmt.Sprintf("Update completed; restored %d terminals.", restored)
				}
				_, _ = selfupdate.Update(ws, updateID, "completed", message, url, "")
			}
		}
	}

	server.RegisterSelfUpdateHandoff(srv, func(id string) error {
		if externalStartup != nil { return fmt.Errorf("managed OpenCode deployment does not support automatic binary handoff") }
		return handoffToUpdatedDaemon(ws, ln, id)
	})
	defer server.RegisterSelfUpdateHandoff(srv, nil)
	server.RegisterSelfUpdateDetach(srv, func(id string) error {
		if externalStartup != nil { return fmt.Errorf("managed OpenCode deployment requires administrator-controlled service stop") }
		logger.Printf("self-update detach=%s; preserving session broker", id)
		return ln.Close()
	})
	defer server.RegisterSelfUpdateDetach(srv, nil)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, reloadConfigSignal)
	serveDone := make(chan struct{})
	go func() {
		select {
		case sig := <-sigCh:
			if sig == reloadConfigSignal {
				logger.Printf("config reload signal=%s; preserving session broker", sig)
				_ = ln.Close()
				return
			}
			logger.Printf("shutdown signal=%s; freezing terminal state before broker shutdown", sig)
			srv.FreezeTerminalStatePersistence()
			_ = ln.Close()
			if err := brokerClient.ShutdownBroker(); err != nil {
				logger.Printf("session broker shutdown warning: %v", err)
			}
		case <-serveDone:
		}
	}()
	err = srv.Serve(ln)
	close(serveDone)
	signal.Stop(sigCh)
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func acquireDaemonLock(ws string, wait bool) (*os.File, error) {
	if !wait {
		return state.AcquireDaemonLock(ws)
	}
	deadline := time.Now().Add(8 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		f, err := state.AcquireDaemonLock(ws)
		if err == nil {
			return f, nil
		}
		last = err
		time.Sleep(40 * time.Millisecond)
	}
	return nil, fmt.Errorf("waiting for previous daemon lock: %w", last)
}

func createListener(cfg config.Config, handoffFD int, listenAddr string) (net.Listener, error) {
	if handoffFD >= 3 {
		file := os.NewFile(uintptr(handoffFD), "vscode_tasks_menu-handoff-listener")
		if file == nil {
			return nil, fmt.Errorf("invalid inherited listener fd %d", handoffFD)
		}
		ln, err := net.FileListener(file)
		_ = file.Close()
		if err != nil {
			return nil, fmt.Errorf("restore inherited listener: %w", err)
		}
		return ln, nil
	}
	address := strings.TrimSpace(listenAddr)
	if address == "" {
		address = cfg.Address()
	}
	return net.Listen("tcp", address)
}

func handoffToUpdatedDaemon(ws string, ln net.Listener, updateID string) error {
	provider, ok := ln.(interface{ File() (*os.File, error) })
	if !ok {
		return fmt.Errorf("listener does not support file-descriptor handoff")
	}
	listenerFile, err := provider.File()
	if err != nil {
		return fmt.Errorf("duplicate listener: %w", err)
	}
	defer listenerFile.Close()
	exe, err := preferredTaskdeckExecutable()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(state.LogPath(ws), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	args:=append([]string{"--workspace", ws, "--serve", "--handoff-fd", "3", "--self-update-id", updateID},restrictedDaemonArgs...)
 cmd := exec.Command(exe,args...)
	cmd.ExtraFiles = []*os.File{listenerFile}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Stdin = nil
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start replacement daemon: %w", err)
	}
	_ = cmd.Process.Release()
	_ = logFile.Close()
	// The child now owns a duplicated listening socket and waits for the old
	// daemon lock. The independent session broker deliberately remains alive,
	// preserving PTYs while the web daemon process is replaced.
	return ln.Close()
}

func publicURLForListener(cfg config.Config, ln net.Listener) string {
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	host := strings.TrimSpace(cfg.AdvertiseHost)
	if host == "" {
		host = cfg.Bind
	}
	if host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if cfg.TLS() {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(strings.Trim(host, "[]"), port))
}

func healthURLForListener(cfg config.Config, ln net.Listener) string {
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if cfg.TLS() {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, port))
}

func startDaemon(ws string) error {
	return startDaemonWithOptions(ws, "", "")
}

func startDaemonWithOptions(ws, listenAddr, updateID string) error {
	exe, err := preferredTaskdeckExecutable()
	if err != nil {
		return err
	}
	return startDaemonExecutableWithOptions(exe, ws, listenAddr, updateID)
}

func startDaemonExecutableWithOptions(exe, ws, listenAddr, updateID string) error {
	if err := state.EnsureDir(ws); err != nil {
		return err
	}
	if !selfupdate.ExecutableExists(exe) {
		return fmt.Errorf("TaskDeck executable is unavailable: %s", exe)
	}
	logFile, err := os.OpenFile(state.LogPath(ws), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	args := []string{"--workspace", ws, "--serve"}
	if strings.TrimSpace(listenAddr) != "" {
		args = append(args, "--listen-addr", listenAddr)
	}
	if updateID != "" {
		args = append(args, "--self-update-id", updateID)
	}
	args=append(args,restrictedDaemonArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Stdin = nil
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return err
	}
	_ = cmd.Process.Release()
	return logFile.Close()
}

func reloadDaemonConfig(ws string, cfg config.Config, cfgPath string) error {
	st, err := state.Load(ws)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("Config hợp lệ: %s\nDaemon chưa chạy; không cần reload.\n", cfgPath)
			return nil
		}
		return err
	}
	if !state.Healthy(st) {
		state.Remove(ws)
		fmt.Printf("Config hợp lệ: %s\nDaemon không còn hoạt động; đã dọn state cũ.\n", cfgPath)
		return nil
	}
	if runtime.GOOS == "windows" {
		return fmt.Errorf("-reload-config chưa hỗ trợ restart giữ session broker trên Windows; dùng -restart-daemon")
	}
	process, err := os.FindProcess(st.PID)
	if err != nil {
		return fmt.Errorf("find daemon pid %d: %w", st.PID, err)
	}
	if err := process.Signal(reloadConfigSignal); err != nil {
		return fmt.Errorf("gửi tín hiệu reload config tới daemon pid %d: %w", st.PID, err)
	}
	if err := waitForDaemonStateRelease(ws, st.PID, 5*time.Second); err != nil {
		return fmt.Errorf("reload config: %w", err)
	}
	if err := startDaemon(ws); err != nil {
		return fmt.Errorf("khởi động lại daemon sau reload config: %w", err)
	}
	next, err := waitForDaemon(ws, 8*time.Second, st.PID)
	if err != nil {
		return fmt.Errorf("reload config: %w", err)
	}
	fmt.Printf("Đã reload config: %s\n%s\n", cfgPath, next.URL)
	printRemoteFirewallGuidance(os.Stdout, cfg, next.Address)
	printRemoteSecurityWarning(cfg)
	printTLSStatus(ws, cfg)
	return nil
}

func remoteWildcardHost(host string) bool {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	return host == "0.0.0.0" || host == "::"
}

func remoteFirewallGuidance(cfg config.Config, address string) []string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(address))
	configWildcard := remoteWildcardHost(cfg.Bind)
	liveWildcard := err == nil && remoteWildcardHost(host)
	if !configWildcard && !liveWildcard {
		return nil
	}

	lines := make([]string, 0, 4)
	if configWildcard && err == nil && !liveWildcard {
		lines = append(lines, fmt.Sprintf("WARNING: config bind=%s nhưng daemon hiện listen %s; chạy --reload-config để áp dụng remote access.", cfg.Bind, address))
	}

	if err != nil || port == "" || port == "0" {
		if cfg.Port > 0 {
			port = fmt.Sprintf("%d", cfg.Port)
		} else {
			lines = append(lines, "Remote access wildcard bind đang bật; hãy mở TCP port sau khi daemon bind thành công.")
			return lines
		}
	}
	lines = append(lines,
		fmt.Sprintf("Remote access wildcard bind đang dùng TCP port %s.", port),
		fmt.Sprintf("UFW: sudo ufw allow %s/tcp", port),
		fmt.Sprintf("firewalld: sudo firewall-cmd --permanent --add-port=%s/tcp && sudo firewall-cmd --reload", port),
	)
	return lines
}
func printRemoteFirewallGuidance(w *os.File, cfg config.Config, address string) {
	for _, line := range remoteFirewallGuidance(cfg, address) {
		fmt.Fprintln(w, line)
	}
}

func printTLSStatus(ws string, cfg config.Config) {
	if !cfg.TLS() {
		fmt.Fprintln(os.Stdout, "Protocol: HTTP (TLS disabled by config)")
		return
	}
	certPath := cfg.TLSCert
	auto := false
	if !cfg.CustomTLS() {
		var err error
		certPath, _, err = tlscert.AutoPaths(ws)
		if err != nil {
			fmt.Fprintf(os.Stdout, "HTTPS: auto self-signed certificate path unavailable: %v\n", err)
			return
		}
		auto = true
	}
	if auto {
		fmt.Fprintf(os.Stdout, "HTTPS: auto self-signed certificate: %s\n", certPath)
	} else {
		fmt.Fprintf(os.Stdout, "HTTPS: configured certificate: %s\n", certPath)
	}
	if fingerprint, err := tlscert.FingerprintSHA256(certPath); err == nil {
		fmt.Fprintf(os.Stdout, "Certificate SHA-256: %s\n", fingerprint)
	}
	if auto {
		fmt.Fprintln(os.Stdout, "NOTE: self-signed HTTPS encrypts traffic but is not trusted by browsers by default; verify the fingerprint before trusting the certificate.")
	}
}

func printRemoteSecurityWarning(cfg config.Config) {
	if warning := server.RemoteWarning(cfg); warning != "" {
		fmt.Fprintln(os.Stdout, warning)
	}
}

func printDaemonStatus(ws string, cfg config.Config) {
	st, err := state.Load(ws)
	if err != nil || !state.Healthy(st) {
		if err == nil {
			state.Remove(ws)
		}
		fmt.Println("stopped")
		return
	}
	fmt.Printf("running pid=%d url=%s started=%s\n", st.PID, st.URL, st.StartedAt)
	printRemoteFirewallGuidance(os.Stdout, cfg, st.Address)
	printRemoteSecurityWarning(cfg)
	printTLSStatus(ws, cfg)
}

func stopExistingDaemon(ws string) error {
	st, err := state.Load(ws)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("Daemon chưa chạy.")
			return nil
		}
		return err
	}
	if !state.Healthy(st) {
		state.Remove(ws)
		fmt.Println("Daemon không còn hoạt động; đã dọn state cũ.")
		return nil
	}
	process, err := os.FindProcess(st.PID)
	if err != nil {
		return fmt.Errorf("find daemon pid %d: %w", st.PID, err)
	}
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("dừng daemon pid %d: %w", st.PID, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !state.Healthy(st) {
			state.Remove(ws)
			fmt.Printf("Đã dừng daemon pid=%d.\n", st.PID)
			return nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("daemon pid %d không dừng sau 5 giây", st.PID)
}

func effectiveInstalledRevision(embedded, marker string) string {
	embedded = strings.TrimSpace(embedded)
	if embedded != "" && embedded != "dev" {
		return embedded
	}
	return strings.TrimSpace(marker)
}

func shortRevision(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

func resolveWorkspaceForStateCheck() string {
	return activeWorkspaceForUpdateCheck
}

func daemonNeedsGlobalMigration(st state.State, global string) bool {
	if st.PID <= 0 || strings.TrimSpace(global) == "" {
		return false
	}
	if runtime.GOOS != "linux" {
		return false
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", st.PID))
	if err != nil {
		return false
	}
	return !selfupdate.SameExecutablePath(exe, global)
}

func checkSelfUpdate(ctx context.Context, workspace string) (server.SelfUpdateCheckResult, error) {
	settings, err := config.ReadSelfUpdateSettings(workspace)
	if err != nil {
		return server.SelfUpdateCheckResult{}, fmt.Errorf("read self-update settings: %w", err)
	}
	remote, err := selfupdate.RemoteRevisionForBranch(ctx, settings.Branch)
	if err != nil {
		return server.SelfUpdateCheckResult{}, fmt.Errorf("check latest revision for branch %q: %w", settings.Branch, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return server.SelfUpdateCheckResult{}, err
	}
	global, err := selfupdate.GlobalBinaryPath()
	if err != nil {
		return server.SelfUpdateCheckResult{}, err
	}
	markerRevision := selfupdate.InstalledRevision(global)
	installed := effectiveInstalledRevision(buildRevision, markerRevision)
	migrationPending := !selfupdate.GlobalReleaseReady(remote) || !selfupdate.SameExecutablePath(exe, global)
	if st, stateErr := state.Load(resolveWorkspaceForStateCheck()); stateErr == nil && state.Healthy(st) {
		migrationPending = migrationPending || daemonNeedsGlobalMigration(st, global)
	}
	return server.SelfUpdateCheckResult{
		Available:          migrationPending || installed != remote,
		InstalledRevision: installed,
		RemoteRevision:    remote,
	}, nil
}
func launchTaskdeckWorkspace(workspace string) error {
	abs, err := filepath.Abs(strings.TrimSpace(workspace))
	if err != nil {
		return fmt.Errorf("resolve worktree workspace: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("inspect worktree workspace: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("worktree workspace is not a directory")
	}
	exe, err := preferredTaskdeckExecutable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--workspace", abs)
	cmd.Dir = abs
	cmd.Stdin = nil
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch TaskDeck workspace: %w", err)
	}
	return cmd.Process.Release()
}

func preferredTaskdeckExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return selfupdate.PreferredBinary(exe), nil
}

func startAutoSelfUpdate(ws string) error {
	exe, err := preferredTaskdeckExecutable()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(state.LogPath(ws), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--workspace", ws, "--self-update-auto")
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Stdin = nil
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start automatic self-update: %w", err)
	}
	_ = cmd.Process.Release()
	return logFile.Close()
}

func runSelfUpdate(ws string, cfg config.Config) (err error) {
	lock, err := state.AcquireStartLock(ws)
	if err != nil {
		return err
	}
	defer lock.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	selfUpdateBranch, err := config.NormalizeSelfUpdateBranch(cfg.SelfUpdateBranch)
	if err != nil {
		return err
	}
	remote, err := selfupdate.RemoteRevisionForBranch(ctx, selfUpdateBranch)
	if err != nil {
		return fmt.Errorf("check latest revision for branch %q: %w", selfUpdateBranch, err)
	}
	// All projects on this host may share the same global release symlink.
	// Serialize the entire prepare/activate/handoff/rollback transaction,
	// then re-check the installed revision *inside* this cross-daemon lock.
	// A workspace-specific lock alone cannot protect other TaskDeck projects.
	unlockGlobal, err := selfupdate.AcquireGlobalUpdateLock(ctx)
	if err != nil {
		return fmt.Errorf("wait for another TaskDeck project to finish self-update: %w", err)
	}
	defer unlockGlobal()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	global, err := selfupdate.GlobalBinaryPath()
	if err != nil {
		return err
	}
	activationBefore, err := selfupdate.CaptureGlobalActivation()
	if err != nil {
		return fmt.Errorf("snapshot current TaskDeck activation: %w", err)
	}

	oldState, stateErr := state.Load(ws)
	daemonRunning := stateErr == nil && state.Healthy(oldState)
	oldDaemonExecutable := exe
	if daemonRunning && runtime.GOOS == "linux" {
		if runningExe, readErr := os.Readlink(fmt.Sprintf("/proc/%d/exe", oldState.PID)); readErr == nil && selfupdate.ExecutableExists(runningExe) {
			oldDaemonExecutable = runningExe
		}
	}
	migratingToGlobal := !selfupdate.SameExecutablePath(exe, global)
	if daemonRunning && daemonNeedsGlobalMigration(oldState, global) {
		migratingToGlobal = true
	}

	markerRevision := selfupdate.InstalledRevision(global)
	installedRevision := effectiveInstalledRevision(buildRevision, markerRevision)
	releaseReady := selfupdate.GlobalReleaseReady(remote)
	if !migratingToGlobal && releaseReady && installedRevision == remote {
		fmt.Printf("Đã là bản mới nhất: %s\n", remote[:12])
		cleanupReleasesAfterUpdate(activationBefore.Executable)
		return nil
	}
	if markerRevision == remote && installedRevision != remote {
		fmt.Fprintf(os.Stderr, "WARNING: revision marker=%s nhưng binary revision=%s; sẽ xác minh/cài lại release.\n", shortRevision(markerRevision), shortRevision(installedRevision))
	}

	currentURL := ""
	if daemonRunning {
		currentURL = oldState.URL
	}
	// --self-update itself is explicit confirmation from the caller.
	// Keep the request state machine for progress/reporting, but never park a
	// CLI recovery command in awaiting_confirmation.
	req, err := selfupdate.CreateRequest(ws, remote, currentURL, true)
	if err != nil {
		return err
	}
	req, err = selfupdate.BindUpdaterPID(ws, req.ID, os.Getpid())
	if err != nil {
		return err
	}
	fail := func(cause error) error {
		_, _ = selfupdate.Update(ws, req.ID, "failed", "Cập nhật thất bại.", "", cause.Error())
		return cause
	}

	if daemonRunning {
		fmt.Printf("Self-update branch: %s\n", selfUpdateBranch)
		if !releaseReady {
			fmt.Printf("Đang cài TaskDeck + Patch add-on release %s.\n", remote[:12])
		} else if migratingToGlobal {
			fmt.Printf("Đang chuyển daemon sang global TaskDeck: %s\n", global)
		} else {
			fmt.Printf("Đang cập nhật TaskDeck lên %s.\n", remote[:12])
		}
	}

	progress := func(status, message string) {
		fmt.Println(message)
		_, _ = selfupdate.Update(ws, req.ID, status, message, "", "")
	}

	if !releaseReady {
		prepared, prepareErr := selfupdate.PrepareGlobalRelease(ctx, remote, selfupdate.PrepareGlobalReleaseOptions{
			RunFullValidationTests: cfg.SelfUpdateFullValidation,
		}, progress)
		if prepareErr != nil {
			return fail(prepareErr)
		}
		finalRelease, finalErr := selfupdate.GlobalReleaseDir(remote)
		if finalErr != nil {
			return fail(finalErr)
		}
		if filepath.Clean(prepared) != filepath.Clean(finalRelease) {
			defer os.RemoveAll(prepared)
		}
		progress("installing", "Đang cài TaskDeck + Patch add-on vào versioned release…")
		if installErr := selfupdate.InstallGlobalRelease(prepared, remote); installErr != nil {
			if rollbackErr := selfupdate.RestoreGlobalActivation(activationBefore); rollbackErr != nil {
				return fail(fmt.Errorf("%v; rollback previous release failed: %w", installErr, rollbackErr))
			}
			return fail(installErr)
		}
		releaseReady = true
	} else if migratingToGlobal {
		progress("installing", "Global versioned release đã sẵn sàng; chuyển daemon sang "+global+"…")
	}

	if !releaseReady {
		return fail(fmt.Errorf("global TaskDeck release is not ready after installation"))
	}

	if !daemonRunning {
		message := "Đã cài TaskDeck + Patch add-on global release: " + global
		_, _ = selfupdate.Update(ws, req.ID, "completed", message, "", "")
		fmt.Printf("%s\n", message)
		cleanupReleasesAfterUpdate(activationBefore.Executable)
		return nil
	}

	_, _ = selfupdate.Update(ws, req.ID, "ready_restart", "Release mới đã sẵn sàng; chuẩn bị handoff daemon…", "", "")
	if err := requestDaemonHandoff(cfg, oldState, req.ID); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: socket handoff unavailable: %v; fallback restart cùng port.\n", err)
		if err := fallbackRestartAfterUpdate(ws, cfg, oldState, req.ID); err != nil {
			if recoveryErr := recoverPreviousSelfUpdate(ws, oldState, oldDaemonExecutable, activationBefore); recoveryErr != nil {
				return fail(fmt.Errorf("%v; previous release recovery failed: %w", err, recoveryErr))
			}
			return fail(err)
		}
	}
	newState, err := waitForDaemon(ws, 15*time.Second, oldState.PID)
	if err != nil {
		if latest, loadErr := selfupdate.Load(ws); loadErr == nil && latest.Status == "failed" {
			if restartErr := fallbackRestartAfterUpdate(ws, cfg, oldState, req.ID); restartErr == nil {
				newState, err = waitForDaemon(ws, 15*time.Second, oldState.PID)
			}
		}
	}
	if err != nil {
		if recoveryErr := recoverPreviousSelfUpdate(ws, oldState, oldDaemonExecutable, activationBefore); recoveryErr != nil {
			return fail(fmt.Errorf("%v; previous release recovery failed: %w", err, recoveryErr))
		}
		return fail(err)
	}

	message := "Cập nhật TaskDeck + Patch add-on hoàn tất; daemon mới đã sẵn sàng."
	if migratingToGlobal {
		message = "Đã chuyển daemon sang TaskDeck global versioned release: " + global
	}
	_, _ = selfupdate.Update(ws, req.ID, "completed", message, newState.URL, "")
	fmt.Printf("%s\n%s\n", message, newState.URL)
	cleanupReleasesAfterUpdate(activationBefore.Executable)
	if newState.URL != oldState.URL && cfg.OpenBrowser {
		_ = openBrowser(newState.URL)
	}
	return nil
}
// The global update lock is still held here. Cleanup is best effort and
// must never turn a successful activation into a failed update or rollback.
func cleanupReleasesAfterUpdate(previous string) {
	if runtime.GOOS != "linux" {
		return
	}
	removed, err := selfupdate.PruneGlobalReleases(previous)
	reportReleaseCleanup(removed, err)
}

func reportReleaseCleanup(removed int, err error) {
	if removed > 0 {
		fmt.Printf("TaskDeck release cleanup: removed %d old release(s).\n", removed)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: TaskDeck release cleanup: %v\n", err)
	}
}

func recoverPreviousSelfUpdate(ws string, old state.State, oldExecutable string, activation selfupdate.GlobalActivationSnapshot) error {
	if err := selfupdate.RestoreGlobalActivation(activation); err != nil {
		return err
	}
	if current, err := state.Load(ws); err == nil && state.Healthy(current) {
		return nil
	}

	if old.PID > 0 {
		_ = waitForDaemonStateRelease(ws, old.PID, 5*time.Second)
	}
	state.Remove(ws)
	if !selfupdate.ExecutableExists(oldExecutable) {
		return fmt.Errorf("previous daemon executable is unavailable: %s", oldExecutable)
	}
	if err := startDaemonExecutableWithOptions(oldExecutable, ws, old.Address, ""); err != nil {
		return fmt.Errorf("restart previous daemon: %w", err)
	}
	if _, err := waitForDaemon(ws, 10*time.Second, 0); err != nil {
		return fmt.Errorf("previous daemon did not recover: %w", err)
	}
	return nil
}

func requestDaemonAction(cfg config.Config, st state.State, id, action string) error {
	base := strings.TrimRight(st.HealthURL, "/")
	if base == "" {
		base = strings.TrimRight(st.URL, "/")
	}
	url := base + "/api/state/tasks?scope=self-update&action=" + action
	body, _ := json.Marshal(map[string]string{"id": id})
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token := strings.TrimSpace(st.ControlToken); token != "" {
		req.Header.Set(server.InternalControlHeader, token)
	}
	if cfg.AuthEnabled {
		req.SetBasicAuth(cfg.Username, cfg.Password)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.HasPrefix(strings.ToLower(url), "https://") {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- loopback control request only
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s endpoint returned %s", action, resp.Status)
	}
	return nil
}

func requestDaemonHandoff(cfg config.Config, st state.State, id string) error {
	return requestDaemonAction(cfg, st, id, "handoff")
}

func requestDaemonDetach(cfg config.Config, st state.State, id string) error {
	return requestDaemonAction(cfg, st, id, "detach")
}

func waitForDaemonStateRelease(ws string, oldPID int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := state.Load(ws)
		if os.IsNotExist(err) {
			return nil
		}
		if err == nil && st.PID != oldPID {
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	return fmt.Errorf("old daemon pid %d did not release runtime state", oldPID)
}

func fallbackRestartAfterUpdate(ws string, cfg config.Config, old state.State, updateID string) error {
	preserved := false
	if state.Healthy(old) {
		if err := requestDaemonDetach(cfg, old, updateID); err == nil {
			if waitErr := waitForDaemonStateRelease(ws, old.PID, 5*time.Second); waitErr == nil {
				preserved = true
			} else {
				fmt.Fprintf(os.Stderr, "WARNING: daemon detach timed out: %v; trying broker-preserving signal.\n", waitErr)
			}
		} else {
			fmt.Fprintf(os.Stderr, "WARNING: broker-preserving daemon detach unavailable: %v; trying broker-preserving signal.\n", err)
		}
		// Older shared-server binaries incorrectly required a browser cookie
		// on private-token handoff/detach (401). SIGHUP already closes only the
		// web listener and preserves the session broker, including running PTYs.
		if !preserved && cfg.SharedServerEnabled && runtime.GOOS != "windows" {
			if err := signalDaemonReloadPreservingBroker(ws, old); err != nil {
				return fmt.Errorf("shared-server update refused destructive daemon stop: %w", err)
			}
			preserved = true
		}
	} else if err := waitForDaemonStateRelease(ws, old.PID, 2*time.Second); err == nil {
		// The old listener is already gone (for example after a partial handoff).
		// Let the process finish naturally so its independent broker stays alive.
		preserved = true
	}
	if !preserved {
		if cfg.SharedServerEnabled {
			return fmt.Errorf("shared-server update cannot safely preserve session broker; manual recovery required")
		}
		if err := stopExistingDaemon(ws); err != nil {
			return err
		}
	}
	// The daemon removes its JSON state before releasing the flock, so waiting
	// for server.json alone can launch two competing replacement processes.
	if err := waitForDaemonLockRelease(ws, 8*time.Second); err != nil {
		return fmt.Errorf("previous daemon lock still held: %w", err)
	}
	if err := startDaemonWithOptions(ws, old.Address, updateID); err == nil {
		return nil
	}
	// Last resort: config may choose another ephemeral port. Browser UI receives
	// target_url after startup; launcher also opens it when configured.
	return startDaemonWithOptions(ws, "", updateID)
}

// Wait for the kernel advisory flock, not merely server.json. This is a
// startup barrier only: promptly release our probe lock before spawning.
func waitForDaemonLockRelease(ws string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		lock, err := state.AcquireDaemonLock(ws)
		if err == nil {
			return lock.Close()
		}
		last = err
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for daemon.lock: %w", last)
}

func signalDaemonReloadPreservingBroker(ws string, old state.State) error {
	if old.PID <= 0 || runtime.GOOS == "windows" {
		return fmt.Errorf("no supported daemon process for broker-preserving reload")
	}
	// Do not signal an unrelated process if this runtime state has changed.
	current, err := state.Load(ws)
	if err != nil || current.PID != old.PID {
		return fmt.Errorf("daemon changed before broker-preserving reload")
	}
	process, err := os.FindProcess(old.PID)
	if err != nil {
		return fmt.Errorf("locate daemon %d: %w", old.PID, err)
	}
	if err := process.Signal(reloadConfigSignal); err != nil {
		return fmt.Errorf("signal broker-preserving daemon reload: %w", err)
	}
	if err := waitForDaemonStateRelease(ws, old.PID, 8*time.Second); err != nil {
		return fmt.Errorf("wait for broker-preserving daemon reload: %w", err)
	}
	return nil
}

func waitForDaemon(ws string, timeout time.Duration, differentPID int) (state.State, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := state.Load(ws)
		if err == nil && (differentPID == 0 || st.PID != differentPID) && state.Healthy(st) {
			return st, nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	return state.State{}, fmt.Errorf("daemon không khởi động; xem log: %s", state.LogPath(ws))
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return nil
	}
	return cmd.Start()
}

func fatalIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}
