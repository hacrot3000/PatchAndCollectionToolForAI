// Package runtimehost manages the private runtime namespace. It is not an OS sandbox.
package runtimehost

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

var ErrBoundary = errors.New("opencode private runtime boundary unavailable")

type Layout struct { Key, Root, Home, Config, Data, Cache, State, Temp, Logs, Workspace string }

func RuntimeKey(scope agentengine.Scope)(string,error){
 if scope.Validate()!=nil || !filepath.IsAbs(scope.WorkspaceRoot) || filepath.Clean(scope.WorkspaceRoot)!=scope.WorkspaceRoot{return "",agentengine.ErrScope}
 raw,e:=json.Marshal(scope);if e!=nil{return "",e};sum:=sha256.Sum256(raw);return hex.EncodeToString(sum[:]),nil
}

func privateDir(path string)error{
 if e:=os.Mkdir(path,0700);e!=nil&&!errors.Is(e,os.ErrExist){return e}
 st,e:=os.Lstat(path);if e!=nil{return e};if !st.IsDir()||st.Mode().Perm()&0077!=0{return ErrBoundary};return nil
}

func within(root,path string)bool{rel,e:=filepath.Rel(root,path);return e==nil&&(rel=="."||rel!=".."&&!strings.HasPrefix(rel,".."+string(filepath.Separator)))}

// PrepareLayout requires an existing server-owned parent. No project-controlled
// path may be used as runtime storage. The private directories are necessary
// for isolation, but the launcher must separately enforce an OS boundary.
func PrepareLayout(parent string,scope agentengine.Scope)(Layout,error){
 key,e:=RuntimeKey(scope);if e!=nil{return Layout{},e}
 if !filepath.IsAbs(parent)||filepath.Clean(parent)!=parent{return Layout{},ErrBoundary}
 actual,e:=filepath.EvalSymlinks(parent);if e!=nil||actual!=parent{return Layout{},ErrBoundary}
 workspace,e:=filepath.EvalSymlinks(scope.WorkspaceRoot);if e!=nil||workspace!=scope.WorkspaceRoot{return Layout{},ErrBoundary}
 if within(parent,workspace)||within(workspace,parent){return Layout{},ErrBoundary}
 st,e:=os.Lstat(parent);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return Layout{},ErrBoundary}
 root:=filepath.Join(parent,key);if e=privateDir(root);e!=nil{return Layout{},e}
 l:=Layout{Key:key,Root:root,Workspace:workspace,Home:filepath.Join(root,"home"),Config:filepath.Join(root,"config"),Data:filepath.Join(root,"data"),Cache:filepath.Join(root,"cache"),State:filepath.Join(root,"state"),Temp:filepath.Join(root,"tmp"),Logs:filepath.Join(root,"logs")}
 for _,p:=range []string{l.Home,l.Config,l.Data,l.Cache,l.State,l.Temp,l.Logs}{if e=privateDir(p);e!=nil{return Layout{},e}}
 return l,nil
}

// Environment constructs an allowlisted baseline, never inheriting the TaskDeck
// process environment. Native path controls still need a verified binary probe.
func (l Layout) Environment(toolchainPath string)([]string,error){
 if toolchainPath==""||strings.ContainsAny(toolchainPath,"\x00\r\n"){return nil,ErrBoundary}
 for _,p:=range filepath.SplitList(toolchainPath){if !filepath.IsAbs(p)||filepath.Clean(p)!=p{return nil,ErrBoundary}}
 return []string{"HOME="+l.Home,"XDG_CONFIG_HOME="+l.Config,"XDG_DATA_HOME="+l.Data,"XDG_CACHE_HOME="+l.Cache,"XDG_STATE_HOME="+l.State,"TMPDIR="+l.Temp,"PATH="+toolchainPath,"LANG=C.UTF-8"},nil
}

// VerifyExecutable verifies a host-admin supplied absolute path and an optional
// SHA-256 pin. It does not execute the binary or attest its reported version.
// The supervisor must prevent replacement between verification and launch.
func VerifyExecutable(path,pin string)(string,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return "",ErrBoundary}
 actual,e:=filepath.EvalSymlinks(path);if e!=nil||actual!=path{return "",ErrBoundary}
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0111==0||st.Mode().Perm()&0022!=0{return "",ErrBoundary}
 f,e:=os.Open(path);if e!=nil{return "",e};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return "",ErrBoundary}
 h:=sha256.New();if _,e=io.Copy(h,f);e!=nil{return "",e};digest:=hex.EncodeToString(h.Sum(nil));if pin!=""&&!strings.EqualFold(pin,digest){return "",ErrBoundary};return digest,nil
}
