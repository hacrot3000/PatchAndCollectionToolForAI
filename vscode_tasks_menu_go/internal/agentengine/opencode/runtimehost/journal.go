package runtimehost

import (
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/url"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// LaunchJournal stores launch reservations outside agent-readable storage. A
// pending reservation is an unknown launch outcome, not permission to spawn
// again. Recovery must locate and verify the original process or prove absence.
type LaunchJournal struct{ root string }
type LaunchIntent struct { Key, LaunchID, RuntimeID, Version, BinarySHA256 string; Generation uint64 }
type ProcessIdentity struct { PID int; StartMarker, Endpoint, Version, BinarySHA256 string; NativePID int; Unix v2.UnixEndpoint; Network netns.Ref; MountNS string }
type LaunchRecord struct { Intent LaunchIntent; Process *ProcessIdentity }

func NewLaunchJournal(root string)(*LaunchJournal,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,ErrBoundary}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,ErrBoundary}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,ErrBoundary}
 return &LaunchJournal{root},nil
}
func hexDigest(s string)bool{b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&s==strings.ToLower(s)}
func validIntent(i LaunchIntent)bool{return hexDigest(i.Key)&&len(i.LaunchID)==32&&hexDigest(i.BinarySHA256)&&i.RuntimeID!=""&&i.Generation>0&&i.Version!=""}
func validProcess(i LaunchIntent,p ProcessIdentity)bool{
 if !validIntent(i)||p.PID<=0||p.StartMarker==""||p.Version!=i.Version||p.BinarySHA256!=i.BinarySHA256{return false}
 if p.Unix!=(v2.UnixEndpoint{}){return p.Network==(netns.Ref{})&&p.Endpoint==""&&p.NativePID>0&&v2.ValidUnixEndpoint(p.Unix)}
 if p.NativePID!=0&&p.NativePID!=p.PID{return false}
 u,e:=url.Parse(p.Endpoint);if e!=nil||u.Scheme!="http"||u.User!=nil||u.Path!=""||u.Port()==""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""{return false};ip:=net.ParseIP(u.Hostname());if p.Network!=(netns.Ref{}){return p.Network.Valid()&&u.Hostname()=="127.0.0.1"};return ip!=nil&&ip.IsLoopback()
}
func (j *LaunchJournal) read(name string,dst interface{})error{
 p:=filepath.Join(j.root,name);st,e:=os.Lstat(p);if e!=nil{return e};if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>65536{return ErrBoundary}
 f,e:=os.Open(p);if e!=nil{return e};defer f.Close();now,e:=f.Stat();if e!=nil||!os.SameFile(st,now){return ErrBoundary};raw,e:=io.ReadAll(io.LimitReader(f,65537));if e!=nil{return e};if len(raw)>65536{return ErrBoundary};return json.Unmarshal(raw,dst)
}
func (j *LaunchJournal) publish(name string,value interface{})error{
 raw,e:=json.Marshal(value);if e!=nil{return e};if len(raw)>65536{return ErrBoundary}
 f,e:=os.CreateTemp(j.root,".launch-");if e!=nil{return e};defer os.Remove(f.Name());if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e};if e=os.Link(f.Name(),filepath.Join(j.root,name));e!=nil{return e};d,e:=os.Open(j.root);if e!=nil{return e};defer d.Close();return d.Sync()
}

// Reserve returns launch=true to precisely one caller across processes. The
// caller must not use launch=true unless it also holds live OS/policy admission.
// No retry or generation rollover is implicit after an unknown outcome.
func (j *LaunchJournal) Reserve(scope agentengine.Scope,admission agentengine.RuntimeAdmission,version,digest string)(LaunchIntent,bool,error){
 key,e:=RuntimeKey(scope);if e!=nil{return LaunchIntent{},false,e};if !admission.IsolationVerified||!admission.EgressVerified{return LaunchIntent{},false,ErrBoundary}
 nonce:=make([]byte,16);if _,e=rand.Read(nonce);e!=nil{return LaunchIntent{},false,e}
 i:=LaunchIntent{Key:key,LaunchID:hex.EncodeToString(nonce),RuntimeID:admission.RuntimeID,Generation:admission.Generation,Version:version,BinarySHA256:digest};if !validIntent(i){return LaunchIntent{},false,ErrBoundary}
 e=j.publish(key+".intent.json",i);if e==nil{return i,true,nil};if !errors.Is(e,os.ErrExist){return LaunchIntent{},false,e}
 var old LaunchIntent;if e=j.read(key+".intent.json",&old);e!=nil{return LaunchIntent{},false,e};if !validIntent(old){return LaunchIntent{},false,ErrBoundary};i.LaunchID=old.LaunchID;if i!=old{return LaunchIntent{},false,agentengine.ErrConflict};return old,false,nil
}

// RecordReady is called only after the supervisor independently verifies OS
// process identity, private authenticated transport and native paths. Metadata
// alone is not a live attestation. Existing process identity cannot be replaced.
func (j *LaunchJournal) RecordReady(i LaunchIntent,p ProcessIdentity)error{
 if !validProcess(i,p){return ErrBoundary};var old LaunchIntent;if e:=j.read(i.Key+".intent.json",&old);e!=nil{return e};if old!=i{return agentengine.ErrConflict}
 e:=j.publish(i.Key+".ready.json",p);if e==nil{return nil};if !errors.Is(e,os.ErrExist){return e};var prior ProcessIdentity;if e=j.read(i.Key+".ready.json",&prior);e!=nil{return e};if prior!=p{return agentengine.ErrConflict};return nil
}

// Lookup returns metadata for reconciliation; a nil Process is outcome_unknown,
// not a dead process. A nonnil Process still requires live identity verification.
func (j *LaunchJournal) Lookup(scope agentengine.Scope)(LaunchRecord,error){
 key,e:=RuntimeKey(scope);if e!=nil{return LaunchRecord{},e};var i LaunchIntent;if e=j.read(key+".intent.json",&i);e!=nil{return LaunchRecord{},e};if !validIntent(i)||i.Key!=key{return LaunchRecord{},ErrBoundary};var p ProcessIdentity;e=j.read(key+".ready.json",&p);if errors.Is(e,os.ErrNotExist){return LaunchRecord{Intent:i},nil};if e!=nil{return LaunchRecord{},e};if !validProcess(i,p){return LaunchRecord{},ErrBoundary};return LaunchRecord{Intent:i,Process:&p},nil
}
