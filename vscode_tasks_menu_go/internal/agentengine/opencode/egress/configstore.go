package egress

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// ConfigStore is server-owned storage, separate from all agent roots. Only
// the exact rendered config file (not the directory or receipt) may be
// mounted into a runtime. The parent must not be agent-readable/writable.
type ConfigStore struct{root string}
type PreparedConfig struct{Path,SHA256 string}
type configReceipt struct{Version int; Grant Grant; LaunchID, CatalogSHA256, Token string; Port uint16; ConfigSHA256 string}
func OpenConfigStore(root string)(*ConfigStore,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||root=="/"{return nil,ErrDenied}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,ErrDenied}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,ErrDenied}
 return &ConfigStore{root},nil
}
func hashBytes(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func digestJSON(v any)(string,error){b,e:=json.Marshal(v);if e!=nil{return "",e};return hashBytes(b),nil}
func(s *ConfigStore) paths(g Grant,launch string)(string,error){
 if s==nil||g.Scope.Validate()!=nil||g.RuntimeID==""||g.RuntimeGeneration==0||len(launch)!=32{return "",ErrDenied}
 b,e:=hex.DecodeString(launch);if e!=nil||len(b)!=16||hex.EncodeToString(b)!=launch{return "",ErrDenied}
 key,e:=digestJSON(struct{Grant Grant;Launch string}{g,launch});if e!=nil{return "",e};return filepath.Join(s.root,key),nil
}
func syncDir(path string)error{d,e:=os.Open(path);if e!=nil{return e};defer d.Close();return d.Sync()}
func publishFile(dir,name string,b []byte,mode os.FileMode)error{
 f,e:=os.CreateTemp(dir,".config-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(b);e!=nil{f.Close();return e};if e=f.Chmod(mode);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),filepath.Join(dir,name));e!=nil{return e};return syncDir(dir)
}
func configRead(path string,mode os.FileMode,limit int64)([]byte,error){
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=mode||st.Size()>limit{return nil,ErrDenied}
 f,e:=os.Open(path);if e!=nil{return nil,ErrDenied};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return nil,ErrDenied}
 raw,e:=io.ReadAll(io.LimitReader(f,limit+1));if e!=nil||int64(len(raw))>limit{return nil,ErrDenied};return raw,nil
}
// Provision reserves a launch exactly once. A crash leaving an incomplete
// directory is an unresolved provision, not permission to recreate a token.
// Only the successful config pathname/hash are returned, never the token.
func(s *ConfigStore) Provision(g Grant,launch string,m ManagedProvider,port uint16)(PreparedConfig,error){
 dir,e:=s.paths(g,launch);if e!=nil{return PreparedConfig{},e}
 token,e:=NewRuntimeToken();if e!=nil{return PreparedConfig{},e};raw,e:=m.ManagedJSON(g,port,token);if e!=nil{return PreparedConfig{},e}
 catalog,e:=digestJSON(m);if e!=nil{return PreparedConfig{},e}
 receipt:=configReceipt{1,g,launch,catalog,token,port,hashBytes(raw)}
 saved,e:=json.Marshal(receipt);if e!=nil||len(saved)>64<<10{return PreparedConfig{},ErrDenied}
 if e=os.Mkdir(dir,0700);e!=nil{if errors.Is(e,os.ErrExist){return s.Lookup(g,launch,m,port)};return PreparedConfig{},ErrDenied}
 if e=syncDir(s.root);e!=nil{return PreparedConfig{},ErrDenied}
 // Write both immutable files before declaring the provision ready. Receipt
 // mode is 0600; rendered file is 0444 for the distinct runtime UID.
 if e=publishFile(dir,"opencode.json",raw,0444);e!=nil{return PreparedConfig{},ErrDenied}
 if e=publishFile(dir,"receipt.json",saved,0600);e!=nil{return PreparedConfig{},ErrDenied}
 return PreparedConfig{filepath.Join(dir,"opencode.json"),receipt.ConfigSHA256},nil
}
func(s *ConfigStore) recover(g Grant,launch string,m ManagedProvider,port uint16)(PreparedConfig,string,error){
 dir,e:=s.paths(g,launch);if e!=nil{return PreparedConfig{},"",e}
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return PreparedConfig{},"",ErrDenied}
 real,e:=filepath.EvalSymlinks(dir);if e!=nil||real!=dir{return PreparedConfig{},"",ErrDenied}
 raw,e:=configRead(filepath.Join(dir,"receipt.json"),0600,64<<10);if e!=nil{return PreparedConfig{},"",e}
 var r configReceipt;catalog,e:=digestJSON(m)
 if e!=nil||json.Unmarshal(raw,&r)!=nil||r.Version!=1||r.Grant!=g||r.LaunchID!=launch||r.CatalogSHA256!=catalog||r.Port!=port{return PreparedConfig{},"",ErrDenied}
 expected,e:=m.ManagedJSON(g,port,r.Token);if e!=nil||hashBytes(expected)!=r.ConfigSHA256{return PreparedConfig{},"",ErrDenied}
 path:=filepath.Join(dir,"opencode.json");actual,e:=configRead(path,0444,256<<10)
 if e!=nil||hashBytes(actual)!=r.ConfigSHA256{return PreparedConfig{},"",ErrDenied}
 return PreparedConfig{path,r.ConfigSHA256},r.Token,nil
}
func(s *ConfigStore) Lookup(g Grant,launch string,m ManagedProvider,port uint16)(PreparedConfig,error){ref,_,e:=s.recover(g,launch,m,port);return ref,e}

// ListenPrepared starts the private gateway using the exact persisted config
// token. No new token or config may be generated by recovery. Pass a host
// lifecycle context, never the short-lived HTTP session creation context.
func(s *ConfigStore) ListenPrepared(ctx context.Context,ns netns.Ref,g Grant,launch string,m ManagedProvider,port uint16,policy Policy,credentials CredentialBroker)(*PrivateGateway,error){
 _,token,e:=s.recover(g,launch,m,port);if e!=nil{return nil,e}
 return m.ListenConfigured(ctx,ns,port,g,token,policy,credentials)
}
