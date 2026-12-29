//go:build linux && (amd64 || arm64)

package server

import (
 "bytes"
 "encoding/json"
 "io"
 "net"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/config"
)

const localExternalDeployRoot="/etc/taskdeck/opencode"

// A root-owned opt-in is selected by the canonical workspace, not by a
// browser, project INI, or inherited environment. Keep the manifest across
// service restarts until the original runtime and reservations are drained.
// Removing it while an active runtime exists is not a supported rollback.
type localExternalDeployment struct{
 Version int
 WorkspaceRoot,ProfilePath,ProfileSHA256,PrivateRoot,IdentityRoot,CgroupRoot string
 UIDFirst,UIDLast uint32
 Limits runtimehost.CgroupLimits
 InactivitySeconds int64 `json:",omitempty"`
 DrainOnly bool `json:",omitempty"`
}
func localExternalDeploymentPath(root,workspace string)string{
 return filepath.Join(root,localProfileDigest([]byte(workspace))+".json")
}
func decodeLocalExternalDeployment(raw []byte,workspace string)(localExternalDeployment,error){
 var d localExternalDeployment
 if len(raw)==0||len(raw)>128<<10{return d,agentengine.ErrScope}
 decoder:=json.NewDecoder(bytes.NewReader(raw));decoder.DisallowUnknownFields();var extra any
 if decoder.Decode(&d)!=nil||decoder.Decode(&extra)!=io.EOF||d.Version!=1||
  d.WorkspaceRoot!=workspace||!filepath.IsAbs(workspace)||filepath.Clean(workspace)!=workspace||
  !validAttemptHex(d.ProfileSHA256,32)||d.UIDFirst<10000||d.UIDLast<d.UIDFirst||
  d.Limits.MemoryBytes<64<<20||d.Limits.PIDs<16||d.Limits.CPUQuota<1000{return localExternalDeployment{},agentengine.ErrScope}
 if _,e:=externalInactivityDuration(d.InactivitySeconds);e!=nil{return localExternalDeployment{},e}
 for _,path:=range []string{d.ProfilePath,d.PrivateRoot,d.IdentityRoot,d.CgroupRoot}{
  if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"||localStartupOverlap(path,workspace){return localExternalDeployment{},agentengine.ErrScope}
 }
 if localStartupOverlap(d.PrivateRoot,d.IdentityRoot)||!strings.HasPrefix(d.CgroupRoot,"/sys/fs/cgroup/"){return localExternalDeployment{},agentengine.ErrScope}
 return d,nil
}
func localExternalListenerPolicy(cfg config.Config)bool{
 ip:=net.ParseIP(strings.Trim(cfg.Bind,"[]"))
 return !cfg.SharedServerEnabled&&!cfg.RemoteAccessEnabled&&cfg.Restricted==nil&&cfg.TLS()&&cfg.AuthEnabled&&
  cfg.Username!=""&&cfg.Password!=""&&cfg.Password!="change-me"&&
  (strings.EqualFold(cfg.Bind,"localhost")||ip!=nil&&ip.IsLoopback())
}

// LoadLocalExternalStartup is called before foreground server initialization.
// Missing deployment directory/manifest preserves the Native path. A
// present but unreadable, untrusted, invalid or unsupported deployment is
// fatal, never a fallback to Native admission with a live external runtime.
func LoadLocalExternalStartup(workspace string,cfg config.Config)(ExternalAgentStartup,error){
 if _,e:=os.Lstat(localExternalDeployRoot);os.IsNotExist(e){return nil,nil}else if e!=nil{return nil,agentengine.ErrScope}
 if localRootOwnedPath(localExternalDeployRoot,false)!=nil{return nil,agentengine.ErrScope}
 root,e:=filepath.EvalSymlinks(workspace);if e!=nil||!filepath.IsAbs(root){return nil,agentengine.ErrScope}
 path:=localExternalDeploymentPath(localExternalDeployRoot,root)
 st,e:=os.Lstat(path);if os.IsNotExist(e){return nil,nil}
 if e!=nil||os.Geteuid()!=0||!localExternalListenerPolicy(cfg)||localRootOwnedPath(path,true)!=nil||st.Size()<=0||st.Size()>128<<10{return nil,agentengine.ErrDisabled}
 f,e:=os.Open(path);if e!=nil{return nil,agentengine.ErrScope};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return nil,agentengine.ErrScope}
 raw,e:=io.ReadAll(io.LimitReader(f,(128<<10)+1));if e!=nil{return nil,agentengine.ErrScope}
 d,e:=decodeLocalExternalDeployment(raw,root);if e!=nil{return nil,e}
 p,e:=readLocalExternalProfile(d.ProfilePath,d.ProfileSHA256);if e!=nil||p.WorkspaceRoot!=root{return nil,agentengine.ErrScope}
 dialect,e:=openPinnedExternalDialect(p,d.ProfileSHA256);if e!=nil{return nil,e}
 if e=dialect.terminalEvidence();e!=nil{return nil,e}
 return &LocalExternalStartup{ProfilePath:d.ProfilePath,ProfileSHA256:d.ProfileSHA256,PrivateRoot:d.PrivateRoot,IdentityRoot:d.IdentityRoot,CgroupRoot:d.CgroupRoot,UIDFirst:d.UIDFirst,UIDLast:d.UIDLast,Limits:d.Limits,InactivitySeconds:d.InactivitySeconds,DrainOnly:d.DrainOnly,Dialect:dialect},nil
}
