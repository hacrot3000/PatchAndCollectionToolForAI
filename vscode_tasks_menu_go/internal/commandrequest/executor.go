package commandrequest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/sshclient"
	"bletonfc/vscode_tasks_menu/internal/sshprofile"
)

// SSHProfileRevision is private server metadata, never sent to a model or
// used as a permission token. It binds the saved profile configuration,
// including its private secret reference (not secret bytes).
func SSHProfileRevision(p sshprofile.Profile)(string,error){
	p,err:=sshprofile.Normalize(p)
	if err!=nil{return "",err}
	b,err:=json.Marshal(struct{Profile sshprofile.Profile;SecretRef string}{p,p.SecretRef})
	if err!=nil{return "",err}
	h:=sha256.Sum256(b)
	return hex.EncodeToString(h[:]),nil
}

type ExecutionReceipt struct {
	Status Status
	ExitCode *int
	Console ConsoleResult
	Archive ConsoleArchive
	StartedAt time.Time
	EndedAt time.Time
	// Fixed machine code, not raw credential/backend errors.
	Diagnostic string
}

func validateRunning(e Entry,live Scope,kind string)error{
	if e.Status!=Running||e.Scope!=live||e.Block.Target.Type!=kind||e.StartedAt.IsZero(){return errors.New("execution is not admitted")}
	d,err:=ApprovalDigest(live,e.Block)
	if err!=nil||d!=e.ApprovalDigest{return errors.New("approval binding changed")}
	return nil
}

// shellArgs returns only fixed interpreter/flags. The reviewed script is
// delivered via stdin, not interpolated into a local shell or SSH argv.
func shellArgs(shell string)(string,[]string,error){
	switch shell{
	case "bash":return "/bin/bash",[]string{"--noprofile","--norc","-s"},nil
	case "sh":return "/bin/sh",[]string{"-s"},nil
	default:return "",nil,errors.New("unsupported interpreter")
	}
}

// One interpreter per block. Use an interpreter flag, never textual
// rewriting/splitting of user-reviewed source (quotes, heredocs, control flow).
// POSIX errexit intentionally respects conditional/handled failures.
func shellArgsForBlock(b Block)(string,[]string,error){
 shell,args,err:=shellArgs(b.Shell)
 if err!=nil{return shell,nil,err}
 if b.StopOnError{args=append(args[:len(args)-1],"-e","-s")}
 return shell,args,nil
}

// Local execution is intended for an explicitly authorized local OS owner.
// Shared-server callers MUST use an identity-bound broker instead; this
// runner does not implement impersonation, workspace sandboxing or ACLs.
// The server must validate the live owner/generation and durably commit Begin
// before using this function. No caller may retry an admitted Entry.
func RunLocal(ctx context.Context,e Entry,live Scope)(ExecutionReceipt,error){
	if live.SharedProjectID!=""||live.Owner!="local"{return ExecutionReceipt{},errors.New("shared principal requires isolated supervisor")}
	if err:=validateRunning(e,live,"local");err!=nil{return ExecutionReceipt{},err}
	root,err:=filepath.EvalSymlinks(live.Workspace)
	if err!=nil||!filepath.IsAbs(root)||filepath.Clean(root)!=filepath.Clean(live.Workspace){return ExecutionReceipt{},errors.New("workspace path changed")}
	info,err:=os.Stat(root)
	if err!=nil||!info.IsDir(){return ExecutionReceipt{},errors.New("workspace unavailable")}
	shell,args,err:=shellArgsForBlock(e.Block)
	if err!=nil{return ExecutionReceipt{},err}
	return runProcess(ctx,e.Block,false,func(ctx context.Context)*exec.Cmd{
		cmd:=exec.CommandContext(ctx,shell,args...)
		cmd.Dir=root
		// Never inherit arbitrary provider credentials, askpass tickets,
		// BASH_ENV, LD_PRELOAD, API tokens or workspace-controlled PATH.
		cmd.Env=[]string{"PATH=/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin","LANG=C.UTF-8","HOME="+os.Getenv("HOME")}
		return cmd
	}),nil
}

// RunSSH requires the server-resolved saved profile and any one-use
// askpass environment prepared by TaskDeck's existing secret broker. Never
// accept a hostname, executable, secret or env map from the model/browser.
// Use verified known_hosts entries; enroll a new host separately.
func RunSSH(ctx context.Context,e Entry,live Scope,p sshprofile.Profile,askpassEnv []string)(ExecutionReceipt,error){
	if live.SharedProjectID!=""||live.Owner!="local"{return ExecutionReceipt{},errors.New("shared principal requires isolated supervisor")}
	if err:=validateRunning(e,live,"ssh");err!=nil{return ExecutionReceipt{},err}
	p,err:=sshprofile.Normalize(p)
	if err!=nil{return ExecutionReceipt{},err}
	rev,err:=SSHProfileRevision(p)
	if err!=nil||rev!=live.TargetRevision||p.ID!=e.Block.Target.ProfileID{return ExecutionReceipt{},errors.New("SSH profile changed")}
	executable,err:=sshclient.FindOpenSSH()
	if err!=nil{return ExecutionReceipt{},err}
	shell,args,err:=shellArgsForBlock(e.Block)
	if err!=nil{return ExecutionReceipt{},err}
	command,err:=sshclient.BuildRemoteCommand(executable,p,shell+" "+strings.Join(args," "))
	if err!=nil{return ExecutionReceipt{},err}
	// Local-owner CER uses the same trusted OS-account OpenSSH config as
	// the existing SSH profile terminal/probe. In particular IdentityAgent,
	// IdentityFile and distribution authentication policy must not disappear
	// just because the reviewed script uses stdin. Shared CER never enters
	// this path and continues to use its provisioned isolated configuration.
	// Explicit options take precedence: no forwarding, connection reuse,
	// LocalCommand or configured RemoteCommand, strict host-key checking.
	// Do not import an implicit proxy; only the saved profile's jump is used.
	prefix:=[]string{"-o","StrictHostKeyChecking=yes","-o","ClearAllForwardings=yes","-o","ForwardAgent=no","-o","ControlMaster=no","-o","ControlPath=none","-o","PermitLocalCommand=no","-o","RemoteCommand=none","-o","RequestTTY=no","-o","CanonicalizeHostname=no","-o","HostName="+p.Host}
	if p.ProxyJump==""{prefix=append(prefix,"-o","ProxyCommand=none","-o","ProxyJump=none")}
	// The local OS owner is trusted to manage their SSH config (including
	// Match rules). No model or browser-supplied config/env is accepted.
	env:=[]string{"PATH=/usr/local/bin:/usr/bin:/bin","HOME="+os.Getenv("HOME"),"LANG=C.UTF-8"}
	if sock:=os.Getenv("SSH_AUTH_SOCK");sock!=""&&p.AuthMethod!=sshprofile.AuthPassword{env=append(env,"SSH_AUTH_SOCK="+sock)}
	if p.SecretRef!=""{
		allowed:=map[string]bool{"DISPLAY":true,"SSH_ASKPASS":true,"SSH_ASKPASS_REQUIRE":true,"TASKDECK_SSH_ASKPASS":true,"TASKDECK_SSH_ASKPASS_SOCKET":true,"TASKDECK_SSH_ASKPASS_TOKEN":true}
		seen:=map[string]bool{}
		for _,v:=range askpassEnv{
			key,value,ok:=strings.Cut(v,"=")
			if !ok||!allowed[key]||seen[key]||value==""||strings.ContainsRune(value,0){return ExecutionReceipt{},errors.New("invalid trusted SSH authentication environment")}
			if key=="SSH_ASKPASS_REQUIRE"&&value!="force"||key=="TASKDECK_SSH_ASKPASS"&&value!="1"{return ExecutionReceipt{},errors.New("invalid SSH authentication mode")}
			seen[key]=true;env=append(env,v)
		}
		if len(seen)!=len(allowed){return ExecutionReceipt{},errors.New("SSH secret broker ticket required")}
	}else if len(askpassEnv)!=0{return ExecutionReceipt{},errors.New("unexpected SSH secret broker environment")}
	return runProcess(ctx,e.Block,true,func(ctx context.Context)*exec.Cmd{
		cmd:=exec.CommandContext(ctx,command.Executable,append(prefix,command.Args...)...)
		cmd.Env=env
		cmd.Dir=live.Workspace
		return cmd
	}),nil
}

func runProcess(parent context.Context,b Block,remote bool,makeCommand func(context.Context)*exec.Cmd)ExecutionReceipt{
	r:=ExecutionReceipt{Status:NotStarted,StartedAt:time.Now().UTC()}
	ctx,cancel:=context.WithTimeout(parent,time.Duration(b.TimeoutSeconds)*time.Second)
	defer cancel()
	console:=liveConsole(parent)
	cmd:=makeCommand(ctx)
	configureProcessGroup(cmd)
	cmd.Stdin=strings.NewReader(b.Script)
	cmd.Stdout=console
	cmd.Stderr=console
	// Bound inherited pipe waits even if descendants outlive the shell.
	cmd.WaitDelay=2*time.Second
	if err:=cmd.Start();err!=nil{
		r.Diagnostic="launch_failed"
	}else{
		err:=cmd.Wait()
		switch{
		case ctx.Err()!=nil:
			// Killing the SSH client or shell does not prove all remote/
			// detached descendants stopped. No automatic retry.
			r.Status=Unknown;r.Diagnostic="timeout_or_cancel"
		case err==nil:
			code:=0;r.ExitCode=&code;r.Status=Success
		default:
			var exit *exec.ExitError
			if errors.As(err,&exit)&&exit.ExitCode()>=0&&(!remote||exit.ExitCode()!=255){
				code:=exit.ExitCode();r.ExitCode=&code;r.Status=Failed
			}else{
				r.Status=Unknown;r.Diagnostic="execution_outcome_unknown"
				if remote&&exit!=nil&&exit.ExitCode()==255{r.Diagnostic="ssh_exit_255_outcome_unknown"}
			}
		}
	}
	r.EndedAt=time.Now().UTC()
	console.Finish()
	r.Archive,_=console.Snapshot()
	r.Console,_=r.Archive.Project(b.Capture)
	return r
}
