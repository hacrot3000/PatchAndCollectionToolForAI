//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "bufio"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
)

// MountRule describes the exact allowed mount topology, not merely a list
// of allowed path prefixes. Rules are supplied by trusted host provisioning.
// Device and Root distinguish bind mounts of different source subtrees.
// The root filesystem itself must be a dedicated curated read-only mount;
// writable workspace/state are separate mounts. The provisioner must also
// verify backing inode ownership, source contents, and absence of hardlinks
// to host secrets. A mount table alone cannot establish those properties.
type MountRule struct {
 Path, Device, Root, Filesystem string
 ReadOnly bool
}
type MountView struct { Namespace string; Rules []MountRule }

type mountEntry struct { rule MountRule; private bool; nosuid,nodev bool }

func mountUnescape(s string)(string,error){
 var b strings.Builder
 for i:=0;i<len(s);i++{
  if s[i]!='\\'{b.WriteByte(s[i]);continue}
  if i+3>=len(s){return "",ErrBoundary}
  switch s[i+1:i+4]{case "040":b.WriteByte(' ');case "011":b.WriteByte('\t');case "012":b.WriteByte('\n');case "134":b.WriteByte('\\');default:return "",ErrBoundary};i+=3
 };return b.String(),nil
}
func mountPath(s string)bool{return filepath.IsAbs(s)&&filepath.Clean(s)==s&&!strings.ContainsAny(s,"\x00\r\n\t")}
func mountDevice(s string)bool{p:=strings.Split(s,":");if len(p)!=2{return false};for _,x:=range p{if x==""{return false};v,e:=strconv.ParseUint(x,10,32);if e!=nil||strconv.FormatUint(v,10)!=x{return false}};return true}
func parseMounts(r io.Reader)(map[string]mountEntry,error){
 scanner:=bufio.NewScanner(io.LimitReader(r,4<<20));scanner.Buffer(make([]byte,4096),65536)
 out:=map[string]mountEntry{};ids:=map[string]bool{}
 for scanner.Scan(){
  if len(out)>=2048{return nil,ErrBoundary}
  halves:=strings.Split(scanner.Text()," - ");if len(halves)!=2{return nil,ErrBoundary}
  f,g:=strings.Fields(halves[0]),strings.Fields(halves[1]);if len(f)<6||len(g)!=3||ids[f[0]]||!mountDevice(f[2]){return nil,ErrBoundary};ids[f[0]]=true
  root,e:=mountUnescape(f[3]);if e!=nil||!mountPath(root){return nil,ErrBoundary}
  path,e:=mountUnescape(f[4]);if e!=nil||!mountPath(path){return nil,ErrBoundary}
  if _,exists:=out[path];exists{return nil,ErrBoundary}
  options:=map[string]bool{};for _,v:=range strings.Split(f[5],","){options[v]=true}
  if options["ro"]==options["rw"]{return nil,ErrBoundary}
  private:=true;for _,v:=range f[6:]{if strings.HasPrefix(v,"shared:")||strings.HasPrefix(v,"master:")||strings.HasPrefix(v,"propagate_from:"){private=false}}
  out[path]=mountEntry{MountRule{path,f[2],root,g[0],options["ro"]},private,options["nosuid"],options["nodev"]}
 }
 if scanner.Err()!=nil||len(out)==0{return nil,ErrBoundary};return out,nil
}
func(v MountView) Validate()error{
 if !strings.HasPrefix(v.Namespace,"mnt:[")||!strings.HasSuffix(v.Namespace,"]")||len(v.Rules)==0||len(v.Rules)>2048{return ErrBoundary}
 n,e:=strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(v.Namespace,"mnt:["),"]"),10,64);if e!=nil||n==0||v.Namespace!=fmt.Sprintf("mnt:[%d]",n){return ErrBoundary}
 seen:=map[string]bool{};root:=false
 for _,r:=range v.Rules{
  if !mountPath(r.Path)||!mountPath(r.Root)||!mountDevice(r.Device)||r.Filesystem==""||strings.ContainsAny(r.Filesystem," \t\r\n")||seen[r.Path]{return ErrBoundary};seen[r.Path]=true
  if r.Path=="/"{root=r.ReadOnly}
  // Never allow writable proc/sysfs/cgroup, or host device mounts. A curated
  // minimal /dev may be a read-only tmpfs with specific device bind mounts;
  // this initial verifier deliberately does not admit device submounts.
  if r.Path=="/proc"||within("/proc",r.Path)||r.Path=="/sys"||within("/sys",r.Path)||r.Path=="/run"||within("/run",r.Path){return ErrBoundary}
  if r.Path=="/dev"||within("/dev",r.Path){return ErrBoundary}
 }
 if !root{return ErrBoundary};return nil
}
func(v MountView) check(r io.Reader)error{
 if e:=v.Validate();e!=nil{return e};actual,e:=parseMounts(r);if e!=nil||len(actual)!=len(v.Rules){return ErrBoundary}
 for _,rule:=range v.Rules{entry,ok:=actual[rule.Path];if !ok||entry.rule!=rule||!entry.private||!entry.nosuid||!entry.nodev{return ErrBoundary}}
 return nil
}
// InspectMountView reads the pinned process mount table from the host. The
// process identity must already be protected by pidfd. It additionally
// checks that the process remains in the same namespace during observation.
func InspectMountView(pid int,ev ProcessEvidence,v MountView)error{
 if pid<=0||ev.MountNS!=v.Namespace||v.Validate()!=nil{return ErrBoundary}
 own,e:=os.Readlink("/proc/thread-self/ns/mnt");if e!=nil||own==v.Namespace{return ErrBoundary}
 root:=filepath.Join("/proc",strconv.Itoa(pid))
 before,e:=os.Readlink(filepath.Join(root,"ns/mnt"));if e!=nil||before!=v.Namespace{return ErrBoundary}
 f,e:=os.Open(filepath.Join(root,"mountinfo"));if e!=nil{return ErrBoundary};defer f.Close()
 if e=v.check(f);e!=nil{return e}
 after,e:=os.Readlink(filepath.Join(root,"ns/mnt"));if e!=nil||after!=before{return ErrBoundary};return nil
}
