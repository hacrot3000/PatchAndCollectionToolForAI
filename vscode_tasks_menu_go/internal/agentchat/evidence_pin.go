package agentchat

import (
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "unicode/utf8"
)

const MaxEvidencePins=8
const MaxEvidencePinBytes=32<<10
const maxEvidencePinsFileBytes=2<<20

// Only explicitly selected historical text is duplicated, bounded and
// private. A pin never grants current coverage, execution or approval.
type EvidencePin struct{
 Digest string `json:"digest"`
 Alias string `json:"alias"`
 Text string `json:"text"`
}
type EvidencePinRef struct{
 Digest string `json:"j"`
 Bytes int `json:"n"`
}
type evidencePinsRecord struct{
 Version int `json:"version"`
 Binding string `json:"binding"`
 Pins []EvidencePin `json:"pins"`
 SHA256 string `json:"sha256"`
}
func(s *Store)evidencePinsPath(id string)string{return filepath.Join(s.dir,id+".evidence-pins.json")}
func evidencePinsDigest(rec evidencePinsRecord)string{
 rec.SHA256=""
 raw,_:=json.Marshal(rec)
 return BodyDigest(raw)
}
func(s *Store)readEvidencePinsLocked(x Session)([]EvidencePin,error){
 path:=s.evidencePinsPath(x.ID)
 fi,e:=os.Lstat(path)
 if os.IsNotExist(e){return nil,nil};if e!=nil{return nil,e}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>maxEvidencePinsFileBytes{return nil,ErrInvalidSession}
 raw,e:=os.ReadFile(path);if e!=nil{return nil,e}
 var rec evidencePinsRecord
 if len(raw)>maxEvidencePinsFileBytes||json.Unmarshal(raw,&rec)!=nil||rec.Version!=1||rec.Binding!=cacheEpochBinding(x)||rec.SHA256!=evidencePinsDigest(rec)||len(rec.Pins)>MaxEvidencePins{return nil,ErrInvalidSession}
 seen:=map[string]bool{}
 for _,p:=range rec.Pins{
  if !validGuardDigest(p.Digest)||!validGuardDigest(p.Alias)||seen[p.Digest]||len(p.Text)==0||len(p.Text)>MaxEvidencePinBytes||!utf8.ValidString(p.Text)||BodyDigest([]byte(p.Text))!=p.Digest{return nil,ErrInvalidSession}
  seen[p.Digest]=true
 }
 return rec.Pins,nil
}
func(s *Store)writeEvidencePinsLocked(x Session,pins []EvidencePin)error{
 rec:=evidencePinsRecord{Version:1,Binding:cacheEpochBinding(x),Pins:pins}
 rec.SHA256=evidencePinsDigest(rec)
 raw,e:=json.Marshal(rec);if e!=nil{return e};if len(raw)>maxEvidencePinsFileBytes{return ErrInvalidSession}
 tmp,e:=os.CreateTemp(s.dir,".agent-evidence-pins-*");if e!=nil{return e}
 defer os.Remove(tmp.Name());defer tmp.Close()
 if e=tmp.Chmod(0600);e!=nil{return e}
 if _,e=tmp.Write(raw);e!=nil{return e}
 if e=tmp.Sync();e!=nil{return e}
 if e=tmp.Close();e!=nil{return e}
 if e=os.Rename(tmp.Name(),s.evidencePinsPath(x.ID));e!=nil{return e}
 return s.syncDirectory()
}

// ChangeEvidencePin is called only by the admitted local read-only tool path.
// It does not modify Session or any native ledger. List/unpin are idempotent.
func(s *Store)ChangeEvidencePin(id,owner,workspace,project string,revision uint64,op,digest string)([]EvidencePinRef,error){
 if !validID(id)||(op!="pin"&&op!="unpin"&&op!="pins")||(op!="pins"&&!validGuardDigest(digest)){return nil,ErrInvalidSession}
 var refs []EvidencePinRef
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||x.Workspace!=workspace||x.ProjectID!=project||!s.matchesProject(x){return ErrNotFound}
  if x.Revision!=revision{return ErrStaleRevision}
  if x.Archived{return ErrInvalidSession}
  pins,e:=s.readEvidencePinsLocked(x);if e!=nil{return e}
  at:=-1
  for i,p:=range pins{if p.Digest==digest{at=i;break}}
  if op=="pin"&&at<0{
   if len(pins)>=MaxEvidencePins{return errors.New("pin capacity reached; unpin an unused reference first")}
   text,alias,ok:=s.lookupJournalEvidenceLocked(x,digest)
   if !ok{return errors.New("historical journal evidence unavailable")}
   if len(text)==0||len(text)>MaxEvidencePinBytes||!utf8.ValidString(text){return errors.New("pin requires exact text up to 32 KiB; use existing artifact recall for larger data")}
   pins=append(pins,EvidencePin{Digest:digest,Alias:alias,Text:text})
   if e=s.writeEvidencePinsLocked(x,pins);e!=nil{return e}
  }else if op=="unpin"&&at>=0{
   pins=append(pins[:at],pins[at+1:]...)
   if e=s.writeEvidencePinsLocked(x,pins);e!=nil{return e}
  }
  refs=make([]EvidencePinRef,0,len(pins))
  for _,p:=range pins{refs=append(refs,EvidencePinRef{Digest:"J"+p.Digest,Bytes:len(p.Text)})}
  return nil
 })
 return refs,err
}

// Only digest metadata leaves the private registry for context selection.
// Map primary -> equivalent canonical/compact digest.
func(s *Store)ReadEvidencePinDigests(id,owner string,revision uint64)(map[string]string,error){
 if !validID(id){return nil,ErrNotFound}
 var result map[string]string
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.Revision!=revision{return ErrStaleRevision}
  pins,e:=s.readEvidencePinsLocked(x);if e!=nil{return e}
  if len(pins)>0{result=map[string]string{}}
  for _,p:=range pins{result[p.Digest]=p.Alias}
  return nil
 })
 return result,err
}

// EvidencePinPresent uses the same eligible historical representations as
// journal recall; a mere textual mention of a digest is not the evidence.
func EvidencePinPresent(history []HistoryItem,digest,alias string)bool{
 if _,ok:=journalRecallMatch(history,digest);ok{return true}
 if alias!=digest{_,ok:=journalRecallMatch(history,alias);return ok}
 return false
}
