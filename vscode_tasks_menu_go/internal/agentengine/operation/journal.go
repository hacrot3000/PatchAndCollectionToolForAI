// Package operation records external side-effect admission without storing agent context.
package operation

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

var ErrUnknown = errors.New("external operation outcome unknown; reconciliation required")
var ErrBusy = errors.New("external operation already in flight")
var ErrStorage = errors.New("external operation journal unavailable")

const maxRecords = 4096
const maxBytes = 8 << 20

type Record struct { ID, Kind, Digest string; Receipt agentengine.SubmitReceipt }
type state struct { Version int; Scope agentengine.Scope; Resource string; Records []Record }
type Journal struct { root string }

func Open(root string)(*Journal,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,ErrStorage}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,ErrStorage};st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,ErrStorage};return &Journal{root},nil
}
func Digest(value any)(string,error){raw,e:=json.Marshal(value);if e!=nil{return "",e};sum:=sha256.Sum256(raw);return hex.EncodeToString(sum[:]),nil}
func key(scope agentengine.Scope,resource string)(string,error){return Digest([]string{scope.ProjectID,scope.NativeUUID,scope.OwnerID,resource})}
func validRecord(r Record)bool{
 b,e:=hex.DecodeString(r.Digest);if e!=nil||len(b)!=32||r.ID==""||len(r.ID)>256||r.Kind==""||len(r.Kind)>64||len(r.Receipt.ExternalMessageID)>256||len(r.Receipt.Correlation)>256{return false}
 switch r.Receipt.Certainty{case agentengine.Unknown:return r.Receipt.ExternalMessageID=="";case agentengine.Accepted:return true;case agentengine.NotAccepted:return r.Receipt.ExternalMessageID=="";default:return false}
}
func(j *Journal) read(path string,scope agentengine.Scope,resource string)(state,error){
 st,e:=os.Lstat(path);if errors.Is(e,os.ErrNotExist){return state{Version:1,Scope:scope,Resource:resource},nil};if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxBytes{return state{},ErrStorage}
 f,e:=os.Open(path);if e!=nil{return state{},ErrStorage};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return state{},ErrStorage};raw,e:=io.ReadAll(io.LimitReader(f,maxBytes+1));if e!=nil||len(raw)>maxBytes{return state{},ErrStorage};var s state;if json.Unmarshal(raw,&s)!=nil||s.Version!=1||len(s.Records)>maxRecords{return state{},ErrStorage};if s.Scope!=scope||s.Resource!=resource{return state{},agentengine.ErrScope};seen:=map[string]bool{};for i,r:=range s.Records{if !validRecord(r)||seen[r.ID]||(r.Receipt.Certainty==agentengine.Unknown&&i!=len(s.Records)-1){return state{},ErrStorage};seen[r.ID]=true};return s,nil
}
func(j *Journal) write(path string,s state)error{
 raw,e:=json.Marshal(s);if e!=nil||len(raw)>maxBytes{return ErrStorage};f,e:=os.CreateTemp(j.root,".intent-");if e!=nil{return ErrStorage};defer os.Remove(f.Name());if _,e=f.Write(raw);e!=nil{f.Close();return ErrStorage};if e=f.Sync();e!=nil{f.Close();return ErrStorage};if e=f.Close();e!=nil{return ErrStorage};if e=os.Rename(f.Name(),path);e!=nil{return ErrStorage};d,e:=os.Open(j.root);if e!=nil{return ErrStorage};defer d.Close();if e=d.Sync();e!=nil{return ErrStorage};return nil
}
// Do serializes admissions across processes and fsyncs an unknown intent before
// dispatch. A duplicate operation with the same digest returns its durable
// receipt, not another invocation. A crash or ambiguous result blocks later
// operations for this resource. Recovery requires separate authoritative proof.
// The callback must return a classified receipt; it may not expose raw secrets
// in receipt fields. No prompt text or arguments are stored by the journal.
func(j *Journal) Do(ctx context.Context,scope agentengine.Scope,resource,id,kind,digest string,dispatch func()(agentengine.SubmitReceipt,error))(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};notAccepted:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted}
 candidate:=Record{id,kind,digest,unknown};if j==nil||scope.Validate()!=nil||resource==""||len(resource)>256||!validRecord(candidate)||dispatch==nil{return notAccepted,agentengine.ErrScope};if e:=ctx.Err();e!=nil{return notAccepted,e};k,e:=key(scope,resource);if e!=nil{return notAccepted,e};unlock,e:=lock(filepath.Join(j.root,k+".lock"));if e!=nil{return notAccepted,e};defer unlock()
 path:=filepath.Join(j.root,k+".json");s,e:=j.read(path,scope,resource);if e!=nil{return notAccepted,e};for _,r:=range s.Records{if r.ID==id{if r.Kind!=kind||r.Digest!=digest{return notAccepted,agentengine.ErrConflict};if r.Receipt.Certainty==agentengine.Unknown{return r.Receipt,ErrUnknown};return r.Receipt,nil}}
 if len(s.Records)>0&&s.Records[len(s.Records)-1].Receipt.Certainty==agentengine.Unknown{return notAccepted,ErrUnknown};if len(s.Records)>=maxRecords{return notAccepted,ErrStorage};s.Records=append(s.Records,candidate);if e=j.write(path,s);e!=nil{return unknown,e}
 if e=ctx.Err();e!=nil{s.Records[len(s.Records)-1].Receipt=notAccepted;if x:=j.write(path,s);x!=nil{return unknown,x};return notAccepted,e}
 receipt,dispatchErr:=dispatch();candidate.Receipt=receipt;if !validRecord(candidate){return unknown,ErrUnknown};if receipt.Certainty==agentengine.Unknown{return unknown,ErrUnknown}
 s.Records[len(s.Records)-1]=candidate;if e=j.write(path,s);e!=nil{return unknown,e};return receipt,dispatchErr
}

// Pending returns the unresolved operation metadata, if any. It does not
// assert whether the upstream accepted it and does not expose original input.
func(j *Journal) Pending(scope agentengine.Scope,resource string)(Record,bool,error){
 if j==nil||scope.Validate()!=nil||resource==""||len(resource)>256{return Record{},false,agentengine.ErrScope};k,e:=key(scope,resource);if e!=nil{return Record{},false,e};unlock,e:=lock(filepath.Join(j.root,k+".lock"));if e!=nil{return Record{},false,e};defer unlock();s,e:=j.read(filepath.Join(j.root,k+".json"),scope,resource);if e!=nil{return Record{},false,e};if len(s.Records)==0{return Record{},false,nil};last:=s.Records[len(s.Records)-1];return last,last.Receipt.Certainty==agentengine.Unknown,nil
}

// ReconcileAccepted resolves an ambiguous intent only from positive,
// authoritative native evidence. The proof callback MUST be read-only.
// Absence, a timeout or a partial listing can never authorize a replay.
// This deliberately has no generic 'not accepted' escape hatch.
func(j *Journal) ReconcileAccepted(ctx context.Context,scope agentengine.Scope,resource,id,kind string,proof func()(agentengine.SubmitReceipt,error))(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};if j==nil||scope.Validate()!=nil||resource==""||len(resource)>256||id==""||kind==""||proof==nil{return unknown,agentengine.ErrScope};if e:=ctx.Err();e!=nil{return unknown,e};k,e:=key(scope,resource);if e!=nil{return unknown,e};unlock,e:=lock(filepath.Join(j.root,k+".lock"));if e!=nil{return unknown,e};defer unlock();path:=filepath.Join(j.root,k+".json");s,e:=j.read(path,scope,resource);if e!=nil{return unknown,e}
 for i,r:=range s.Records{if r.ID!=id{continue};if r.Kind!=kind{return unknown,agentengine.ErrConflict};if r.Receipt.Certainty==agentengine.Accepted{return r.Receipt,nil};if r.Receipt.Certainty!=agentengine.Unknown{return r.Receipt,agentengine.ErrConflict};receipt,e:=proof();if e!=nil{return unknown,e};r.Receipt=receipt;if receipt.Certainty!=agentengine.Accepted||!validRecord(r){return unknown,ErrUnknown};s.Records[i]=r;if e=j.write(path,s);e!=nil{return unknown,e};return receipt,nil};return unknown,agentengine.ErrScope
}

// Lookup reads one exact operation without dispatch. Missing is not proof of
// upstream rejection; callers must reconcile only with authoritative evidence.
func(j *Journal) Lookup(scope agentengine.Scope,resource,id string)(Record,error){
 if j==nil||scope.Validate()!=nil||resource==""||len(resource)>256||id==""||len(id)>256{return Record{},agentengine.ErrScope}
 k,e:=key(scope,resource);if e!=nil{return Record{},e};unlock,e:=lock(filepath.Join(j.root,k+".lock"));if e!=nil{return Record{},e};defer unlock()
 s,e:=j.read(filepath.Join(j.root,k+".json"),scope,resource);if e!=nil{return Record{},e};for _,r:=range s.Records{if r.ID==id{return r,nil}};return Record{},os.ErrNotExist
}

// LookupDigest locates an exact durable intent for host recovery when only
// the backend request digest survived. No args or original input are stored.
// Ambiguous matches, even with identical receipts, are rejected.
func(j *Journal) LookupDigest(scope agentengine.Scope,resource,kind,digest string)(Record,error){
 candidate:=Record{ID:"lookup",Kind:kind,Digest:digest,Receipt:agentengine.SubmitReceipt{Certainty:agentengine.Unknown}}
 if j==nil||scope.Validate()!=nil||resource==""||len(resource)>256||!validRecord(candidate){return Record{},agentengine.ErrScope}
 k,e:=key(scope,resource);if e!=nil{return Record{},e};unlock,e:=lock(filepath.Join(j.root,k+".lock"));if e!=nil{return Record{},e};defer unlock()
 s,e:=j.read(filepath.Join(j.root,k+".json"),scope,resource);if e!=nil{return Record{},e}
 var match Record
 for _,record:=range s.Records{if record.Kind==kind&&record.Digest==digest{if match.ID!=""{return Record{},agentengine.ErrConflict};match=record}}
 if match.ID==""{return Record{},os.ErrNotExist};return match,nil
}
