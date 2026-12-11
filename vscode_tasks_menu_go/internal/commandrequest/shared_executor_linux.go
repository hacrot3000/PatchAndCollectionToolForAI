//go:build linux

package commandrequest

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
 "syscall"
 "time"

 "bletonfc/vscode_tasks_menu/internal/sshprofile"
)

// This is a separate trusted supervisor, never the TaskDeck HTTP daemon.
// Provision each principal an exclusive UID/GID and private home. Root is
// used only for peer authentication, immutable intent storage and dropping
// credentials before exec. No arbitrary root command execution is exposed.
type SharedSSHProfile struct{
 ID string `json:"id"`
 Name string `json:"name"`
 Host string `json:"host"`
 Port int `json:"port"`
 Username string `json:"username"`
 IdentityFile string `json:"identity_file"`
 KnownHostsFile string `json:"known_hosts_file"`
}
type SharedAccount struct{
 Binding SharedBinding `json:"binding"`
 UID uint32 `json:"uid"`
 GID uint32 `json:"gid"`
 Home string `json:"home"`
 SSH []SharedSSHProfile `json:"ssh"`
}
type SharedExecutorConfig struct{
 ClientUID uint32 `json:"client_uid"`
 ClientGID uint32 `json:"client_gid"`
 Socket string `json:"socket"`
 StateDir string `json:"state_dir"`
 Accounts []SharedAccount `json:"accounts"`
}

func hashShared(v any)string{p,_:=json.Marshal(v);h:=sha256.Sum256(p);return hex.EncodeToString(h[:])}
func cleanAbsolute(p string)bool{return filepath.IsAbs(p)&&filepath.Clean(p)==p&&p!="/"&&validText(p,4096)}
func(c SharedExecutorConfig) Validate()error{
 if c.ClientUID==0||c.ClientGID==0||!cleanAbsolute(c.Socket)||len(c.Socket)>107||!cleanAbsolute(c.StateDir)||len(c.Accounts)==0||len(c.Accounts)>256{return errors.New("invalid shared supervisor configuration")}
 owners:=map[SharedBinding]bool{}
 uidOwner:=map[uint32]string{};gidOwner:=map[uint32]string{};ownerUID:=map[string]uint32{};ownerGID:=map[string]uint32{};homes:=map[string]string{};ownerHome:=map[string]string{}
 for _,a:=range c.Accounts{
  if a.Binding.Validate()!=nil||owners[a.Binding]||a.UID<1000||a.GID<1000||a.UID==^uint32(0)||a.GID==^uint32(0)||a.UID==c.ClientUID||a.GID==c.ClientGID||!cleanAbsolute(a.Home)||len(a.SSH)>32{return errors.New("invalid shared workload account")}
  key:=a.Binding.SharedProjectID+"\x00"+a.Binding.Owner
  if old,ok:=uidOwner[a.UID];ok&&old!=key{return errors.New("workload UID shared across principals")}
  if old,ok:=gidOwner[a.GID];ok&&old!=key{return errors.New("workload GID shared across principals")}
  if old,ok:=ownerUID[key];ok&&old!=a.UID{return errors.New("inconsistent principal UID")}
  if old,ok:=ownerGID[key];ok&&old!=a.GID{return errors.New("inconsistent principal GID")}
  if old,ok:=homes[a.Home];ok&&old!=key{return errors.New("shared workload home")}
  if old,ok:=ownerHome[key];ok&&old!=a.Home{return errors.New("inconsistent principal home")}
  owners[a.Binding]=true;uidOwner[a.UID]=key;gidOwner[a.GID]=key;ownerUID[key]=a.UID;ownerGID[key]=a.GID;homes[a.Home]=key;ownerHome[key]=a.Home
  if pathWithin(a.Binding.Workspace,c.Socket)||pathWithin(a.Binding.Workspace,c.StateDir)||pathWithin(a.Home,c.Socket)||pathWithin(a.Home,c.StateDir){return errors.New("supervisor state must be outside workload paths")}
  profiles:=map[string]bool{}
  for _,p:=range a.SSH{
   if profiles[p.ID]||!cleanAbsolute(p.IdentityFile)||!cleanAbsolute(p.KnownHostsFile)||!identifier.MatchString(p.ID)||!validText(p.Name,128){return errors.New("invalid shared SSH profile")}
   if _,err:=sshprofile.Normalize(p.profile());err!=nil{return errors.New("invalid shared SSH endpoint")}
   profiles[p.ID]=true
  }
 }
 for _,a:=range c.Accounts{for _,z:=range c.Accounts{
  if pathWithin(a.Home,z.Binding.Workspace)||pathWithin(z.Binding.Workspace,a.Home){return errors.New("workload home must not overlap any execution workspace")}
 }}
 return nil
}
func(p SharedSSHProfile)profile()sshprofile.Profile{return sshprofile.Profile{ID:p.ID,Name:p.Name,Host:p.Host,Port:p.Port,Username:p.Username,AuthMethod:sshprofile.AuthPrivateKey,IdentityFile:p.IdentityFile}}
func pathWithin(root,p string)bool{rel,err:=filepath.Rel(root,p);return err==nil&&rel!=".."&&!strings.HasPrefix(rel,"../")}
func statIdentity(st os.FileInfo)(*syscall.Stat_t,error){v,ok:=st.Sys().(*syscall.Stat_t);if !ok{return nil,errors.New("missing filesystem identity")};return v,nil}

// All trusted paths must traverse root-owned nonwritable directories. In
// particular, a workload cannot replace the socket, config, key or journal.
func trustedParents(path string)error{
 if !cleanAbsolute(path){return errors.New("invalid trusted path")}
 for p:=filepath.Dir(path);;p=filepath.Dir(p){
  st,err:=os.Lstat(p);if err!=nil||!st.IsDir()||st.Mode().Perm()&0022!=0{return errors.New("untrusted parent directory")}
  id,err:=statIdentity(st);if err!=nil||id.Uid!=0{return errors.New("untrusted parent owner")}
  if p=="/"{break}
 }
 return nil
}
func trustedRegular(path string,gid uint32,key bool)(os.FileInfo,error){
 if err:=trustedParents(path);err!=nil{return nil,err}
 st,err:=os.Lstat(path);if err!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0022!=0{return nil,errors.New("untrusted supervisor file")}
 id,err:=statIdentity(st);if err!=nil||id.Uid!=0{return nil,errors.New("supervisor file must be root owned")}
 if key&&(id.Gid!=gid||st.Mode().Perm()!=0440){return nil,errors.New("SSH identity must be root owned, principal group readable only")}
 return st,nil
}
func LoadSharedExecutorConfig(path string)(SharedExecutorConfig,error){
 var c SharedExecutorConfig
 st,err:=trustedRegular(path,0,false);if err!=nil||st.Mode().Perm()&0077!=0||st.Size()>1<<20{return c,errors.New("private root-owned supervisor config required")}
 f,err:=os.Open(path);if err!=nil{return c,err};defer f.Close()
 d:=json.NewDecoder(io.LimitReader(f,1<<20));d.DisallowUnknownFields()
 var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF{return c,errors.New("invalid supervisor config")}
 return c,c.Validate()
}
func sharedFileRevision(st os.FileInfo)[]any{
 id,_:=statIdentity(st)
 return []any{id.Dev,id.Ino,st.Size(),st.ModTime().UnixNano(),st.Mode().Perm(),id.Uid,id.Gid}
}
func(c SharedExecutorConfig) resolve(b SharedBinding)(SharedAccount,SharedResolution,error){
 var empty SharedAccount;var r SharedResolution
 if b.Validate()!=nil{return empty,r,errors.New("invalid binding")}
 for _,a:=range c.Accounts{
  if a.Binding!=b{continue}
  if err:=trustedParents(b.Workspace);err!=nil{return empty,r,err}
  root,err:=filepath.EvalSymlinks(b.Workspace);if err!=nil||root!=b.Workspace{return empty,r,errors.New("workspace changed")}
  st,err:=os.Stat(root);if err!=nil||!st.IsDir(){return empty,r,errors.New("workspace unavailable")}
  id,err:=statIdentity(st);if err!=nil{return empty,r,err}
  if err=trustedParents(a.Home);err!=nil{return empty,r,err}
  home,err:=os.Lstat(a.Home);if err!=nil||!home.IsDir()||home.Mode().Perm()!=0700{return empty,r,errors.New("private workload home required")}
  hid,err:=statIdentity(home);if err!=nil||hid.Uid!=a.UID||hid.Gid!=a.GID{return empty,r,errors.New("workload home owner mismatch")}
  host,err:=os.Hostname();if err!=nil||host==""{return empty,r,errors.New("executor hostname unavailable")}
  generation:=hashShared([]any{"shared-cer-v1",a.Binding,a.UID,a.GID,a.Home,host,id.Dev,id.Ino,hid.Dev,hid.Ino})
  r=SharedResolution{Version:SharedProtocolVersion,Binding:b,Generation:generation,Local:SharedTarget{Target:Target{Type:"local"},Label:fmt.Sprintf("Isolated local: %s (uid %d) / %s",host,a.UID,b.Workspace),Revision:generation}}
  for _,p:=range a.SSH{
   key,err:=trustedRegular(p.IdentityFile,a.GID,true);if err!=nil{continue}
   known,err:=trustedRegular(p.KnownHostsFile,0,false);if err!=nil{continue}
   n,err:=sshprofile.Normalize(p.profile());if err!=nil{continue}
   r.SSH=append(r.SSH,SharedTarget{Target:Target{Type:"ssh",ProfileID:p.ID},Label:fmt.Sprintf("Isolated SSH: %s (%s@%s:%d)",p.Name,n.Username,n.Host,n.Port),Name:p.Name,Revision:hashShared([]any{generation,p,sharedFileRevision(key),sharedFileRevision(known)})})
  }
  return a,r,r.Validate(b)
 }
 return empty,r,errors.New("principal not provisioned")
}
func noNewPrivileges()bool{
 raw,err:=os.ReadFile("/proc/self/status");if err!=nil{return false}
 nnp,ambient:=false,false
 for _,l:=range strings.Split(string(raw),"\n"){
  if strings.HasPrefix(l,"NoNewPrivs:"){nnp=strings.TrimSpace(strings.TrimPrefix(l,"NoNewPrivs:"))=="1"}
  if strings.HasPrefix(l,"CapAmb:"){v,err:=strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(l,"CapAmb:")),16,64);ambient=err==nil&&v==0}
 }
 // Linux securebits NO_SETUID_FIXUP or KEEP_CAPS can invalidate normal
 // capability dropping on setuid. Do not run under such a supervisor.
 const prGetSecurebits=27
 bits,_,errno:=syscall.Syscall6(syscall.SYS_PRCTL,prGetSecurebits,0,0,0,0,0)
 return nnp&&ambient&&errno==0&&bits&((1<<2)|(1<<4))==0
}

// Root supervisor never hands its environment, agent socket or credentials
// to a child. No supplementary groups; NNP is inherited from the service.
func runSharedApproved(ctx context.Context,a SharedAccount,r SharedResolution,e SharedExecution)(ExecutionReceipt,error){
 if os.Geteuid()!=0||!noNewPrivileges()||a.UID==0||a.GID==0||e.Validate(r)!=nil{return ExecutionReceipt{},errors.New("shared execution refused")}
 shell,args,err:=shellArgsForBlock(e.Block);if err!=nil{return ExecutionReceipt{},err}
 executable:=shell
 remote:=e.Block.Target.Type=="ssh"
 if remote{
  found:=false
  for _,p:=range a.SSH{
   if p.ID!=e.Block.Target.ProfileID{continue}
   n,err:=sshprofile.Normalize(p.profile());if err!=nil{return ExecutionReceipt{},err}
   executable="/usr/bin/ssh"
   args=[]string{"-F","/dev/null","-o","StrictHostKeyChecking=yes","-o","UserKnownHostsFile="+p.KnownHostsFile,"-o","GlobalKnownHostsFile=/dev/null","-o","IdentitiesOnly=yes","-o","IdentityAgent=none","-o","BatchMode=yes","-o","ClearAllForwardings=yes","-o","ForwardAgent=no","-o","ControlMaster=no","-o","ControlPath=none","-o","PermitLocalCommand=no","-o","RequestTTY=no","-o","ConnectTimeout=15","-i",p.IdentityFile,"-p",strconv.Itoa(n.Port),"--",n.Username+"@"+n.Host,shell+" "+strings.Join(args," ")}
   found=true;break
  }
  if !found{return ExecutionReceipt{},errors.New("profile not provisioned")}
 }
 return runProcess(ctx,e.Block,remote,func(ctx context.Context)*exec.Cmd{
  cmd:=exec.CommandContext(ctx,executable,args...)
  cmd.Dir=a.Binding.Workspace
  cmd.Env=[]string{"PATH=/usr/local/bin:/usr/bin:/bin","LANG=C.UTF-8","HOME="+a.Home}
  cmd.SysProcAttr=&syscall.SysProcAttr{Credential:&syscall.Credential{Uid:a.UID,Gid:a.GID,Groups:[]uint32{}},Pdeathsig:syscall.SIGKILL}
  return cmd
 }),nil
}

type sharedSupervisor struct{
 config SharedExecutorConfig
 mu sync.Mutex
 active map[string]bool
 consoles map[SharedExecution]*Console
}
// A one-shot intent is persisted in the trusted supervisor before launching.
// No timeout, disconnect, crash or repeat HTTP request may replay an intent.
func(s *sharedSupervisor) reserve(e SharedExecution)error{
 s.mu.Lock();defer s.mu.Unlock()
 entries,err:=os.ReadDir(s.config.StateDir);if err!=nil{return err}
 if len(entries)>=10000{return errors.New("supervisor intent quota exhausted")}
 // Stable logical call/block identity, not script, attempt or snapshot.
 // A provider retry or edit cannot dispatch the same block again.
 key:=hashShared([]string{e.Scope.SharedProjectID,e.Scope.Owner,e.Scope.ProjectID,e.Scope.SessionID,e.Scope.RunID,e.Scope.CallID,e.Block.ID})
 f,err:=os.OpenFile(filepath.Join(s.config.StateDir,key+".intent"),os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if err!=nil{return err}
 _,err=f.WriteString(e.ApprovalDigest+"\n")
 if err==nil{err=f.Sync()}
 closeErr:=f.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
 d,err:=os.Open(s.config.StateDir);if err!=nil{return err};defer d.Close()
 return d.Sync()
}
func(s *sharedSupervisor) claim(b SharedBinding)bool{
 s.mu.Lock();defer s.mu.Unlock()
 key:=b.SharedProjectID+"\x00"+b.Owner
 if s.active[key]||len(s.active)>=5{return false};s.active[key]=true;return true
}
func(s *sharedSupervisor) release(b SharedBinding){s.mu.Lock();delete(s.active,b.SharedProjectID+"\x00"+b.Owner);s.mu.Unlock()}
func decodeSharedRequest(w http.ResponseWriter,r *http.Request,dst any)bool{
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,256<<10));d.DisallowUnknownFields()
 var extra any
 return d.Decode(dst)==nil&&d.Decode(&extra)==io.EOF
}
func(s *sharedSupervisor) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Type","application/json")
 if r.Method!=http.MethodPost{http.Error(w,"method refused",405);return}
 switch r.URL.Path{
 case "/v1/resolve":
  var b SharedBinding
  if !decodeSharedRequest(w,r,&b){http.Error(w,"invalid binding",400);return}
  _,v,err:=s.config.resolve(b);if err!=nil{http.Error(w,"binding unavailable",403);return}
  _=json.NewEncoder(w).Encode(v)
 case "/v1/live-tail":
  var e SharedExecution
  if !decodeSharedRequest(w,r,&e){http.Error(w,"invalid live console request",400);return}
  s.mu.Lock();console:=s.consoles[e];s.mu.Unlock()
  if console==nil{http.Error(w,"live console unavailable",404);return}
  _=json.NewEncoder(w).Encode(console.LiveTail())
 case "/v1/execute":
  var e SharedExecution
  if !decodeSharedRequest(w,r,&e){http.Error(w,"invalid execution",400);return}
  a,v,err:=s.config.resolve(e.Binding());if err!=nil||e.Validate(v)!=nil{http.Error(w,"approval refused",403);return}
  if !s.claim(a.Binding){http.Error(w,"executor busy",409);return};defer s.release(a.Binding)
  if err=s.reserve(e);err!=nil{http.Error(w,"intent refused or already admitted",409);return}
  a,v,err=s.config.resolve(e.Binding());if err!=nil||e.Validate(v)!=nil{http.Error(w,"binding changed after intent",409);return}
  console:=&Console{}
  s.mu.Lock();if s.consoles==nil{s.consoles=make(map[SharedExecution]*Console)};s.consoles[e]=console;s.mu.Unlock()
  defer func(){s.mu.Lock();delete(s.consoles,e);s.mu.Unlock()}()
  receipt,err:=runSharedApproved(WithLiveConsole(r.Context(),console),a,v,e);if err!=nil{http.Error(w,"execution refused",409);return}
  _=json.NewEncoder(w).Encode(receipt)
 default:http.NotFound(w,r)
 }
}
func sharedPeer(conn *net.UnixConn,uid uint32)bool{
 raw,err:=conn.SyscallConn();if err!=nil{return false}
 var cred *syscall.Ucred;var e error
 if raw.Control(func(fd uintptr){cred,e=syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)})!=nil{return false}
 return e==nil&&cred!=nil&&cred.Uid==uid
}
type sharedListener struct{*net.UnixListener;uid uint32}
func(l sharedListener)Accept()(net.Conn,error){
 for{
  c,err:=l.AcceptUnix();if err!=nil{return nil,err}
  if sharedPeer(c,l.uid){return c,nil};c.Close()
 }
}

// ServeSharedExecutor is called by a dedicated executable started by a
// trusted systemd unit (NoNewPrivileges=yes). It refuses root client UID,
// nonprivate state, unsafe socket parents and existing socket paths.
func ServeSharedExecutor(ctx context.Context,c SharedExecutorConfig)error{
 if c.Validate()!=nil||os.Geteuid()!=0||!noNewPrivileges(){return errors.New("trusted supervisor requires root and NoNewPrivileges")}
 if err:=trustedParents(c.Socket);err!=nil{return err}
 if err:=trustedParents(c.StateDir);err!=nil{return err}
 st,err:=os.Lstat(c.StateDir);if err!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return errors.New("private supervisor state directory required")}
 id,err:=statIdentity(st);if err!=nil||id.Uid!=0{return errors.New("supervisor state must be root owned")}
 l,err:=net.ListenUnix("unix",&net.UnixAddr{Name:c.Socket,Net:"unix"});if err!=nil{return err};defer l.Close()
 if err=os.Chown(c.Socket,0,int(c.ClientGID));err!=nil{return err}
 if err=os.Chmod(c.Socket,0660);err!=nil{return err}
 server:=&http.Server{Handler:&sharedSupervisor{config:c,active:map[string]bool{}},ReadHeaderTimeout:3*time.Second,ReadTimeout:5*time.Second,WriteTimeout:time.Duration(MaxTimeoutSeconds+15)*time.Second,IdleTimeout:5*time.Second,MaxHeaderBytes:8192,BaseContext:func(net.Listener)context.Context{return ctx}}
 go func(){<-ctx.Done();_ = server.Close()}()
 err=server.Serve(sharedListener{l,c.ClientUID})
 if errors.Is(err,http.ErrServerClosed){return nil};return err
}
