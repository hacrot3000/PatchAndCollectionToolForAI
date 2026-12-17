//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/sandbox"
)

// ContainedTaskPlan is supplied by an independent host authority. Toolchain
// binds must be curated, root-controlled, and attested by that authority;
// never copy a project path, inherited environment or provider configuration
// into the toolchain. The initial implementation exposes workspace read-only.
type ContainedTaskPlan struct{
 Key,RuntimeID,ExecutionPin string
 Generation uint64
 Workspace,Cwd,Binary,BinarySHA256,Launcher,LauncherSHA256,ToolchainPath string
 Args []string
 Toolchain []RootBind
 UID uint32
}
type ContainedTaskAuthority interface{
 CheckTask(context.Context,ContainedTaskPlan)error
}
type ContainedTaskReceipt struct{
 Intent LaunchIntent
 ExecutionPin string
 Cgroup CgroupReceipt
 Root string
 View MountView
}
type ContainedTaskOutcome struct{
 Receipt ContainedTaskReceipt
 ExitCode int
 Cancelled bool
 Console *TaskConsole `json:",omitempty"`
}
type ContainedTaskHost struct{
 journal *LaunchJournal
 cgroups *CgroupManager
 identities *IdentityPool
 authority ContainedTaskAuthority
 mu sync.Mutex
}
func OpenContainedTasks(root string,cgroups *CgroupManager,identities *IdentityPool,authority ContainedTaskAuthority)(*ContainedTaskHost,error){
 if os.Geteuid()!=0||cgroups==nil||identities==nil||authority==nil{return nil,ErrBoundary}
 j,e:=NewLaunchJournal(root);if e!=nil{return nil,e}
 st,e:=os.Lstat(root);if e!=nil||st.Mode().Perm()!=0700{return nil,ErrBoundary}
 owner,ok:=st.Sys().(*syscall.Stat_t);if !ok||owner.Uid!=0{return nil,ErrBoundary}
 return &ContainedTaskHost{journal:j,cgroups:cgroups,identities:identities,authority:authority},nil
}
func taskRootPlan(p ContainedTaskPlan,root string)(RootFSPlan,error){
 if !hexDigest(p.Key)||!hexDigest(p.ExecutionPin)||!hexDigest(p.BinarySHA256)||!hexDigest(p.LauncherSHA256)||p.RuntimeID==""||p.Generation==0||p.UID<10000||
 !mountPath(p.Workspace)||!mountPath(p.Cwd)||!within(p.Workspace,p.Cwd)||p.Binary==p.Launcher||
 !mountPath(p.Binary)||!mountPath(p.Launcher)||len(p.Toolchain)==0||len(p.Toolchain)>64||len(p.Args)>128{return RootFSPlan{},ErrBoundary}
 if within(root,p.Workspace)||within(p.Workspace,root){return RootFSPlan{},ErrBoundary}
 for _,arg:=range p.Args{if len(arg)>8192||strings.ContainsRune(arg,0){return RootFSPlan{},ErrBoundary}}
 foundBinary,foundLauncher:=false,false
 binds:=append([]RootBind(nil),p.Toolchain...)
 for _,b:=range binds{
  if !b.ReadOnly||b.Source!=b.Target||within(p.Workspace,b.Source)||within(b.Source,p.Workspace)||within(root,b.Source)||within(b.Source,root){return RootFSPlan{},ErrBoundary}
  if within(b.Target,p.Binary){foundBinary=true};if within(b.Target,p.Launcher){foundLauncher=true}
 }
 if !foundBinary||!foundLauncher{return RootFSPlan{},ErrBoundary}
 binds=append(binds,RootBind{Source:p.Workspace,Target:p.Workspace,ReadOnly:true})
 plan:=RootFSPlan{Binds:binds};if e:=plan.validate();e!=nil{return RootFSPlan{},e};return plan,nil
}
func(h *ContainedTaskHost) check(ctx context.Context,p ContainedTaskPlan)error{
 if h==nil||ctx==nil||ctx.Err()!=nil||h.authority==nil{return ErrBoundary}
 if _,e:=taskRootPlan(p,h.journal.root);e!=nil{return e}
 if e:=h.authority.CheckTask(ctx,p);e!=nil{return e}
 for path,pin:=range map[string]string{p.Binary:p.BinarySHA256,p.Launcher:p.LauncherSHA256}{if _,e:=VerifyExecutable(path,pin);e!=nil{return e}}
 for _,path:=range []string{p.Workspace,p.Cwd}{real,e:=filepath.EvalSymlinks(path);if e!=nil||real!=path{return ErrBoundary}}
 if p.ToolchainPath==""{return ErrBoundary}
 for _,path:=range filepath.SplitList(p.ToolchainPath){if !mountPath(path){return ErrBoundary};found:=false;for _,b:=range p.Toolchain{if within(b.Target,path){found=true}};if !found{return ErrBoundary}}
 return nil
}
// Start exclusively publishes an intent and cgroup/rootfs receipt before
// spawn. No retry is possible for the same key. A lost reply leaves an
// unknown outcome, recoverable only by Observe or explicit cancellation.
// Fresh PID/network namespaces and chroot are in addition to the existing
// Landlock launcher; no provider token, socket or host environment is passed.
func(h *ContainedTaskHost) Start(ctx context.Context,p ContainedTaskPlan)(ContainedTaskReceipt,error){
 if e:=h.check(ctx,p);e!=nil{return ContainedTaskReceipt{},e}
 h.mu.Lock();defer h.mu.Unlock()
 if e:=h.check(ctx,p);e!=nil{return ContainedTaskReceipt{},e}
 nonce:=make([]byte,16);if _,e:=rand.Read(nonce);e!=nil{return ContainedTaskReceipt{},e}
 i:=LaunchIntent{Key:p.Key,LaunchID:hex.EncodeToString(nonce),RuntimeID:p.RuntimeID,Generation:p.Generation,Version:"contained-task-v1",BinarySHA256:p.BinarySHA256}
 if e:=h.journal.publish(p.Key+".task-intent.json",i);e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 if e:=h.identities.Reserve(i,p.UID,p.UID);e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 cg,fd,e:=h.cgroups.Prepare(i,p.UID);if e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown};defer fd.Close()
 plan,e:=taskRootPlan(p,h.journal.root);if e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 // Separate writable scratch, not a writable host workspace or home.
 scratch:=filepath.Join(h.journal.root,p.Key+".scratch")
 if e=os.Mkdir(scratch,0700);e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 if e=os.Chown(scratch,int(p.UID),int(p.UID));e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 plan.Binds=append(plan.Binds,RootBind{Source:scratch,Target:scratch})
 root:=filepath.Join(h.journal.root,p.Key+".task-root")
 view,e:=provisionRootFS(root,plan);if e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 receipt:=ContainedTaskReceipt{i,p.ExecutionPin,cg,root,view}
 if e=h.journal.publish(p.Key+".task-receipt.json",receipt);e!=nil{return ContainedTaskReceipt{},ErrLaunchUnknown}
 ro:=[]string{p.Workspace};for _,b:=range p.Toolchain{ro=append(ro,b.Target)}
 token,e:=sandbox.Encode(sandbox.Policy{ReadOnly:ro,Writable:[]string{scratch},BindPort:65534});if e!=nil{return receipt,ErrLaunchUnknown}
 for path,pin:=range map[string]string{p.Binary:p.BinarySHA256,p.Launcher:p.LauncherSHA256}{if _,e=VerifyExecutable(filepath.Join(root,strings.TrimPrefix(path,"/")),pin);e!=nil{return receipt,ErrLaunchUnknown}}
 if e=h.check(ctx,p);e!=nil{return receipt,ErrLaunchUnknown}
 args:=append([]string{"--policy",token,p.Binary},p.Args...)
 cmd:=exec.Command(p.Launcher,args...)
 cmd.Dir=p.Cwd;cmd.Env=[]string{"HOME="+scratch,"TMPDIR="+scratch,"PATH="+p.ToolchainPath,"LANG=C.UTF-8"}
 capture:=&taskConsoleCapture{}
 cmd.Stdout=capture;cmd.Stderr=capture
 cmd.SysProcAttr=&syscall.SysProcAttr{Chroot:root,Cloneflags:syscall.CLONE_NEWNET|syscall.CLONE_NEWPID,Unshareflags:syscall.CLONE_NEWNS,Credential:&syscall.Credential{Uid:p.UID,Gid:p.UID,Groups:[]uint32{}},UseCgroupFD:true,CgroupFD:int(fd.Fd())}
 if e=cmd.Start();e!=nil{return receipt,ErrLaunchUnknown}
 go func(){
  e:=cmd.Wait()
  if e!=nil{var exit *exec.ExitError;if !errors.As(e,&exit){return}}
  code:=cmd.ProcessState.ExitCode();if code<0{return}
  h.mu.Lock();defer h.mu.Unlock()
  if h.cgroups.Empty(i,cg)!=nil{return}
  // Cancellation may already have classified the original leaf. Never
  // overwrite the authoritative first published outcome.
  _ = h.journal.publish(p.Key+".task-outcome.json",ContainedTaskOutcome{Receipt:receipt,ExitCode:code,Console:capture.snapshot()})
 }()
 return receipt,nil
}
func(h *ContainedTaskHost) receipt(key,pin string)(ContainedTaskReceipt,error){
 var r ContainedTaskReceipt;var i LaunchIntent
 if h==nil||!hexDigest(key)||!hexDigest(pin){return r,ErrBoundary}
 if e:=h.journal.read(key+".task-intent.json",&i);e!=nil{return r,e}
 if e:=h.journal.read(key+".task-receipt.json",&r);e!=nil||r.Intent!=i||i.Key!=key||r.ExecutionPin!=pin||r.Root!=filepath.Join(h.journal.root,key+".task-root"){return ContainedTaskReceipt{},ErrLaunchUnknown}
 return r,nil
}
func(h *ContainedTaskHost) Observe(ctx context.Context,key,pin string)(ContainedTaskOutcome,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return ContainedTaskOutcome{},ErrBoundary}
 h.mu.Lock();defer h.mu.Unlock()
 r,e:=h.receipt(key,pin);if e!=nil{return ContainedTaskOutcome{},e}
 var out ContainedTaskOutcome
 if e=h.journal.read(key+".task-outcome.json",&out);e!=nil{return ContainedTaskOutcome{},ErrLaunchUnknown}
 // MountView contains a slice; compare its exact rules, not pointer identity.
 if out.Receipt.Intent!=r.Intent||out.Receipt.ExecutionPin!=r.ExecutionPin||out.Receipt.Cgroup!=r.Cgroup||out.Receipt.Root!=r.Root||
 !sameView(out.Receipt.View,r.View)||out.ExitCode<0&&!out.Cancelled||out.Cancelled&&out.ExitCode!=-1||!validTaskConsole(out.Console)||h.cgroups.Empty(r.Intent,r.Cgroup)!=nil{return ContainedTaskOutcome{},ErrLaunchUnknown}
 return out,nil
}
// Cancel is an explicit trusted host operation, never invoked on a read
// or timeout. Kill only the recorded leaf, including descendants. Positive
// cancellation is separately classified; do not invent an exit code.
func(h *ContainedTaskHost) Cancel(ctx context.Context,key,pin string)(ContainedTaskOutcome,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return ContainedTaskOutcome{},ErrBoundary}
 h.mu.Lock();defer h.mu.Unlock()
 r,e:=h.receipt(key,pin);if e!=nil{return ContainedTaskOutcome{},e}
 var out ContainedTaskOutcome
 if e=h.journal.read(key+".task-outcome.json",&out);e==nil{return ContainedTaskOutcome{},ErrBoundary}else if !errors.Is(e,os.ErrNotExist){return ContainedTaskOutcome{},e}
 // Use bounded caller context for kernel confirmation.
 cleanup,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 if e=h.cgroups.Kill(cleanup,r.Intent,r.Cgroup);e!=nil{return ContainedTaskOutcome{},ErrLaunchUnknown}
 if e=h.cgroups.Empty(r.Intent,r.Cgroup);e!=nil{return ContainedTaskOutcome{},ErrLaunchUnknown}
 out=ContainedTaskOutcome{Receipt:r,ExitCode:-1,Cancelled:true}
 if e=h.journal.publish(key+".task-outcome.json",out);e!=nil{return ContainedTaskOutcome{},ErrLaunchUnknown}
 return out,nil
}

// TaskConsole captures a bounded combined stdout/stderr tail in memory.
// No untrusted subprocess writes directly to host journal files. A crash
// or cancellation can lose capture; a nil console means unavailable.
const TaskConsoleLimit=8192
type TaskConsole struct{
 Tail []byte
 Total uint64
}
type taskConsoleCapture struct{mu sync.Mutex;tail []byte;total uint64}
func(c *taskConsoleCapture)Write(p []byte)(int,error){
 c.mu.Lock();defer c.mu.Unlock()
 n:=len(p);if uint64(n)>^uint64(0)-c.total{c.total=^uint64(0)}else{c.total+=uint64(n)}
 if n>=TaskConsoleLimit{c.tail=append(c.tail[:0],p[n-TaskConsoleLimit:]...)}else{
  if excess:=len(c.tail)+n-TaskConsoleLimit;excess>0{copy(c.tail,c.tail[excess:]);c.tail=c.tail[:len(c.tail)-excess]}
  c.tail=append(c.tail,p...)
 }
 return n,nil
}
func(c *taskConsoleCapture)snapshot()*TaskConsole{
 c.mu.Lock();defer c.mu.Unlock()
 return &TaskConsole{Tail:append([]byte(nil),c.tail...),Total:c.total}
}
func validTaskConsole(c *TaskConsole)bool{
 if c==nil{return true};n:=c.Total;if n>TaskConsoleLimit{n=TaskConsoleLimit};return uint64(len(c.Tail))==n
}
// VerifyPlan provides read-only admission for owner review; no reservation
// or mount is created by this call.
func(h *ContainedTaskHost)VerifyPlan(ctx context.Context,p ContainedTaskPlan)error{return h.check(ctx,p)}
// TaskStatus reports running only from the exact populated cgroup, not
// from receipt existence. No process or task is started on observation.
func(h *ContainedTaskHost)TaskStatus(ctx context.Context,key,pin string)(ContainedTaskReceipt,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return ContainedTaskReceipt{},ErrBoundary}
 h.mu.Lock();defer h.mu.Unlock()
 r,e:=h.receipt(key,pin);if e!=nil{return r,e}
 var out ContainedTaskOutcome
 if e=h.journal.read(key+".task-outcome.json",&out);!errors.Is(e,os.ErrNotExist){return ContainedTaskReceipt{},ErrLaunchUnknown}
 f,e:=h.cgroups.open(r.Intent,r.Cgroup);if e!=nil{return ContainedTaskReceipt{},e};defer f.Close()
 populated,e:=cgroupPopulated(f);if e!=nil||!populated{return ContainedTaskReceipt{},ErrLaunchUnknown}
 return r,nil
}
// CleanupRoot is explicit host-only maintenance after durable terminal
// outcome and independent empty-cgroup verification. It never deletes
// scratch contents, journal, cgroup identity or reserved UID. Repeated
// calls after an interrupted unmount fail closed; do not guess mount state.
func(h *ContainedTaskHost)CleanupRoot(ctx context.Context,key,pin string)error{
 out,e:=h.Observe(ctx,key,pin);if e!=nil{return e}
 h.mu.Lock();defer h.mu.Unlock()
 if e=h.cgroups.Empty(out.Receipt.Intent,out.Receipt.Cgroup);e!=nil{return e}
 if e=unmountRootFS(out.Receipt.Root,out.Receipt.View);e!=nil{return e}
 return h.journal.publish(key+".task-unmounted.json",out.Receipt)
}
