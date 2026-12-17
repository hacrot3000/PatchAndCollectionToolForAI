package agentengine

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
)

var enginePreferenceID=regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
type PreferenceStore struct{root string}
type preferenceRecord struct {
 Version int
 ProjectID, NativeUUID, OwnerID string
 Engine EngineID
}
func OpenPreferences(root string)(*PreferenceStore,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,ErrScope}
 canonical,e:=filepath.EvalSymlinks(root);if e!=nil||canonical!=root{return nil,ErrScope}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,ErrScope}
 return &PreferenceStore{root:root},nil
}
func(s *PreferenceStore) path(scope Scope)(string,error){
 if s==nil||scope.Validate()!=nil{return "",ErrScope}
 // Preferences deliberately survive workspace/runtime and credential changes;
 // they are not authority to use any previously bound session.
 raw,e:=json.Marshal([]string{scope.ProjectID,scope.NativeUUID,scope.OwnerID});if e!=nil{return "",e}
 hash:=sha256.Sum256(raw);return filepath.Join(s.root,hex.EncodeToString(hash[:])+".json"),nil
}
func(s *PreferenceStore) Get(scope Scope)(EngineID,error){
 path,e:=s.path(scope);if e!=nil{return "",e}
 st,e:=os.Lstat(path);if errors.Is(e,os.ErrNotExist){return NativeEngine,nil}
 if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>16384{return "",ErrScope}
 f,e:=os.Open(path);if e!=nil{return "",e};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return "",ErrScope}
 raw,e:=io.ReadAll(io.LimitReader(f,16385));if e!=nil||len(raw)>16384{return "",ErrScope}
 var r preferenceRecord;if json.Unmarshal(raw,&r)!=nil||r.Version!=1||r.ProjectID!=scope.ProjectID||r.NativeUUID!=scope.NativeUUID||r.OwnerID!=scope.OwnerID||!enginePreferenceID.MatchString(string(r.Engine)){return "",ErrScope}
 return r.Engine,nil
}
// Set is an explicit preference change for future conversations only. Atomic
// replacement provides last-committed-write semantics, never modifies a
// conversation binding, and stores no runtime or credential identifiers.
func(s *PreferenceStore) Set(scope Scope,engine EngineID)error{
 path,e:=s.path(scope);if e!=nil{return e};if !enginePreferenceID.MatchString(string(engine)){return ErrUnknownEngine}
 raw,e:=json.Marshal(preferenceRecord{Version:1,ProjectID:scope.ProjectID,NativeUUID:scope.NativeUUID,OwnerID:scope.OwnerID,Engine:engine});if e!=nil||len(raw)>16384{return ErrScope}
 f,e:=os.CreateTemp(s.root,".preference-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),path);e!=nil{return e};d,e:=os.Open(s.root);if e!=nil{return e};defer d.Close();return d.Sync()
}
