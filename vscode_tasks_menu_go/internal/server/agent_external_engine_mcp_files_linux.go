//go:build linux && (amd64 || arm64)

package server

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/sftpclient"
 "bletonfc/vscode_tasks_menu/internal/sshprofile"
)

// Independent administrator authority attests remote account confinement,
// path semantics (including symlink and overwrite behavior), immutable
// local SSH binaries/key/known-host files, and exclusive host policy.
// No workspace-controlled SSH configuration is loaded.
type ExternalStrictSFTPAuthority interface{
 VerifySFTP(context.Context,agentengine.SessionRef,string,string,sshprofile.Profile,StrictSFTPConfig)error
 VerifySFTPUploadSettlement(context.Context,agentengine.SessionRef,ExternalMCPFileBinding)error
}
type StrictSFTPConfig struct{
 Executable,ExecutableSHA256,LimitExecutable,LimitSHA256,KnownHosts,KnownHostsSHA256,KeySHA256,PrivateRoot string
}
type StrictSFTPService struct{Server *Server;Authority ExternalStrictSFTPAuthority;Config StrictSFTPConfig}
var _ ExternalMCPFileService=(*StrictSFTPService)(nil)
func strictSFTPFilePin(path,pin string)error{
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||!validAttemptHex(pin,32)||localRootOwnedPath(path,true)!=nil{return agentengine.ErrScope}
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Size()>4<<20{return agentengine.ErrScope}
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close()
 got,e:=f.Stat();if e!=nil||!os.SameFile(st,got){return agentengine.ErrScope}
 h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,(4<<20)+1));if e!=nil||n!=st.Size()||hex.EncodeToString(h.Sum(nil))!=pin{return agentengine.ErrScope};return nil
}
func(s *StrictSFTPService) resolve(ctx context.Context,ref agentengine.SessionRef,tool,id,remote string)(sshprofile.Profile,ExternalMCPFileTarget,error){
 var p sshprofile.Profile;var none ExternalMCPFileTarget
 if s==nil||s.Server==nil||s.Authority==nil||ctx==nil||ctx.Err()!=nil||!externalRemoteLiteral(remote){return p,none,agentengine.ErrDisabled}
 c:=s.Config
 if localRootOwnedPath(c.PrivateRoot,false)!=nil||localStartupOverlap(c.PrivateRoot,s.Server.Workspace){return p,none,agentengine.ErrScope}
 st,e:=os.Lstat(c.PrivateRoot);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return p,none,agentengine.ErrScope}
 store,e:=s.Server.sshProfileStore();if e!=nil{return p,none,e}
 p,e=store.Get(id);if e!=nil||p.ID!=id{return p,none,agentengine.ErrScope}
 if _,e=sftpclient.BuildStrictFileCommand(c.Executable,p,c.KnownHosts);e!=nil{return p,none,e}
 for file,pin:=range map[string]string{c.Executable:c.ExecutableSHA256,c.LimitExecutable:c.LimitSHA256}{
  if e=strictSFTPExecutablePin(file,pin);e!=nil{return p,none,e}
 }
 if strictSFTPFilePin(c.KnownHosts,c.KnownHostsSHA256)!=nil||strictSFTPFilePin(p.IdentityFile,c.KeySHA256)!=nil{return p,none,agentengine.ErrScope}
 if e=s.Authority.VerifySFTP(ctx,ref,tool,remote,p,c);e!=nil{return p,none,e}
 pin,e:=operation.Digest(struct{Profile sshprofile.Profile;Config StrictSFTPConfig;Tool,Remote string}{p,c,tool,remote})
 if e!=nil{return p,none,e}
 return p,ExternalMCPFileTarget{Label:"SFTP: "+p.Name+" ("+p.Username+"@"+p.Host+":"+strconv.Itoa(p.Port)+")",Pin:pin},nil
}
func(s *StrictSFTPService)ResolveFileTarget(ctx context.Context,ref agentengine.SessionRef,tool,id,remote string)(ExternalMCPFileTarget,error){
 _,t,e:=s.resolve(ctx,ref,tool,id,remote);return t,e
}
func(s *StrictSFTPService) run(ctx context.Context,ref agentengine.SessionRef,b ExternalMCPFileBinding,commands string)error{
 p,t,e:=s.resolve(ctx,ref,b.Tool,b.ProfileID,b.RemotePath);if e!=nil||t.Pin!=b.TargetPin{return agentengine.ErrScope}
 c:=s.Config;cmd,e:=sftpclient.BuildStrictFileCommand(c.Executable,p,c.KnownHosts);if e!=nil{return e}
 // Kernel RLIMIT_FSIZE is applied only to the SFTP child, so a growing
 // or dishonest remote file cannot fill the host staging disk. Reuse
 // the existing SFTP command runner and its bounded output handling.
 cmd.Args=append([]string{"--fsize="+strconv.Itoa(agentMaxAttachmentBytes)+":"+strconv.Itoa(agentMaxAttachmentBytes),"--",cmd.Executable},cmd.Args...)
 cmd.Executable=c.LimitExecutable
 deadline,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
 _,e=sftpclient.Run(deadline,cmd,commands+"quit\n",[]string{"HOME="+c.PrivateRoot,"PATH=/usr/bin:/bin","LANG=C","LC_ALL=C"},c.PrivateRoot,64<<10)
 if e!=nil{return operation.ErrUnknown}
 _,fresh,e:=s.resolve(ctx,ref,b.Tool,b.ProfileID,b.RemotePath);if e!=nil||fresh.Pin!=b.TargetPin{return operation.ErrUnknown};return nil
}
func(s *StrictSFTPService)download(ctx context.Context,ref agentengine.SessionRef,b ExternalMCPFileBinding)([]byte,error){
 if s==nil{return nil,agentengine.ErrDisabled}
 _,t,e:=s.resolve(ctx,ref,b.Tool,b.ProfileID,b.RemotePath);if e!=nil||t.Pin!=b.TargetPin{return nil,agentengine.ErrScope}
 dir,e:=os.MkdirTemp(s.Config.PrivateRoot,"sftp-read-");if e!=nil{return nil,e};defer os.RemoveAll(dir)
 local:=filepath.Join(dir,"content")
 command,e:=sftpclient.GetCommand(b.RemotePath,local);if e!=nil{return nil,e}
 if e=s.run(ctx,ref,b,command);e!=nil{return nil,e}
 fd,e:=syscall.Open(local,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0);if e!=nil{return nil,e}
 f:=os.NewFile(uintptr(fd),local);defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>agentMaxAttachmentBytes{return nil,agentengine.ErrScope}
 raw,e:=io.ReadAll(io.LimitReader(f,agentMaxAttachmentBytes+1));if e!=nil||int64(len(raw))!=st.Size()||len(raw)>agentMaxAttachmentBytes||!projectTextBytesValid(raw){return nil,agentengine.ErrScope}
 return raw,nil
}
func(s *StrictSFTPService)ReadFile(ctx context.Context,ref agentengine.SessionRef,b ExternalMCPFileBinding)([]byte,error){
 if b.Tool!="ssh_read_file"{return nil,agentengine.ErrScope};return s.download(ctx,ref,b)
}
func(s *StrictSFTPService)UploadFile(ctx context.Context,ref agentengine.SessionRef,b ExternalMCPFileBinding,raw []byte)(string,error){
 sum:=sha256.Sum256(raw)
 if s==nil||b.Tool!="ssh_transfer"||len(raw)>agentMaxAttachmentBytes||hex.EncodeToString(sum[:])!=b.SourceSHA256||!validExternalAttachmentID(b.SourceRef)||!projectTextBytesValid(raw){return "",agentengine.ErrScope}
 _,t,e:=s.resolve(ctx,ref,b.Tool,b.ProfileID,b.RemotePath);if e!=nil||t.Pin!=b.TargetPin{return "",agentengine.ErrScope}
 dir,e:=os.MkdirTemp(s.Config.PrivateRoot,"sftp-write-");if e!=nil{return "",e};defer os.RemoveAll(dir)
 local:=filepath.Join(dir,"content");if e=os.WriteFile(local,raw,0600);e!=nil{return "",e}
 command,e:=sftpclient.PutCommand(local,b.RemotePath);if e!=nil{return "",e}
 if e=s.run(ctx,ref,b,command);e!=nil{return "",operation.ErrUnknown}
 // No retry or overwrite on an ambiguous result. Read back once and
 // require a separate trusted verifier of remote settlement.
 data,e:=s.download(ctx,ref,b);if e!=nil||sha256.Sum256(data)!=sum{return "",operation.ErrUnknown}
 if e=s.Authority.VerifySFTPUploadSettlement(ctx,ref,b);e!=nil{return "",operation.ErrUnknown}
 return operation.Digest(struct{Binding ExternalMCPFileBinding;SHA string}{b,strings.ToLower(b.SourceSHA256)})
}

// Unlike private credential files, system executables may be mode 0755.
// Keep the entire parent chain root-owned, deny symlinks and privileged
// mode bits, and verify the exact binary digest before every dispatch.
func strictSFTPExecutablePin(file,pin string)error{
 if !filepath.IsAbs(file)||filepath.Clean(file)!=file||!validAttemptHex(pin,32)||localRootOwnedPath(filepath.Dir(file),false)!=nil{return agentengine.ErrScope}
 st,e:=os.Lstat(file);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0022!=0||st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)!=0{return agentengine.ErrScope}
 owner,ok:=st.Sys().(*syscall.Stat_t);if !ok||owner.Uid!=0{return agentengine.ErrScope}
 _,e=runtimehost.VerifyExecutable(file,pin);return e
}
