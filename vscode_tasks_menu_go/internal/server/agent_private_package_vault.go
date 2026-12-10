package server

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Version marker distinguishes new vault-backed receipts from legacy
// native copies. All names retain the existing private queue prefix.
const agentPrivatePackageVaultSuffix="_vault1.zip"
const agentPrivatePackageStagedSuffix="_vault2.zip"
const agentPrivatePackageRuntimeSuffix="_vault3.zip"

func agentPrivatePackageRuntimeName(name string)bool{
 return isAgentPrivateQueueName(name)&&strings.HasSuffix(name,agentPrivatePackageRuntimeSuffix)
}

func agentPrivatePackageStagedName(name string)bool{
 return agentPrivatePackageRuntimeName(name)||(isAgentPrivateQueueName(name)&&strings.HasSuffix(name,agentPrivatePackageStagedSuffix))
}
func agentPrivatePackageVaultName(name string)bool{
 return agentPrivatePackageStagedName(name)||(isAgentPrivateQueueName(name)&&strings.HasSuffix(name,agentPrivatePackageVaultSuffix))
}

func(s *Server) agentPrivatePackagePath(origin agentPrivateQueueOrigin,name string,create bool)(string,error){
 prefix,e:=s.agentPrivateQueueConversationPrefix(origin);if e!=nil{return "",e}
 nonce,ok:=strings.CutPrefix(name,prefix)
 if !ok||!agentPrivatePackageVaultName(name)||filepath.Base(name)!=name{return "",errors.New("private package owner mismatch")}
 if agentPrivatePackageRuntimeName(name){nonce=strings.TrimSuffix(nonce,agentPrivatePackageRuntimeSuffix)}else if agentPrivatePackageStagedName(name){nonce=strings.TrimSuffix(nonce,agentPrivatePackageStagedSuffix)}else{nonce=strings.TrimSuffix(nonce,agentPrivatePackageVaultSuffix)}
 decoded,e:=hex.DecodeString(nonce);if e!=nil||len(decoded)!=16||hex.EncodeToString(decoded)!=nonce{return "",errors.New("invalid private package name")}
 dir,e:=s.agentPrivatePackageDirectory(origin,create)
 if e!=nil{return "",e}
 return filepath.Join(dir,name),nil
}

// Directory identity is independent of a particular receipt, permitting
// cleanup of abandoned staging temporaries even before receipt publication.
func(s *Server) agentPrivatePackageDirectory(origin agentPrivateQueueOrigin,create bool)(string,error){
 if !s.Config.SharedServerEnabled||origin.sessionID==""{return "",errors.New("private package scope unavailable")}
 scope,e:=s.agentArtifactOwnerScope(origin.owner);if e!=nil{return "",e}
 private,e:=aiPrivatePath(s.agentOwnerWorkspace());if e!=nil{return "",e}
 raw,_:=json.Marshal([]string{"taskdeck-private-package-vault-v1",scope,origin.sessionID})
 digest:=sha256.Sum256(raw)
 base:=filepath.Dir(private)
 // Validate the canonical base against both execution and owner roots.
 // A custom XDG_CONFIG_HOME inside source must not turn private bytes
 // into ordinary project files.
 if create{if e=os.MkdirAll(base,0700);e!=nil{return "",e}}
 info,e:=os.Lstat(base);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "",errors.New("unsafe private package base")}
 base,e=filepath.EvalSymlinks(base);if e!=nil{return "",e}
 base,e=filepath.Abs(base);if e!=nil{return "",e}
 for _,workspace:=range []string{s.Workspace,s.agentOwnerWorkspace()}{
  root,e:=filepath.EvalSymlinks(workspace);if e!=nil{return "",e}
  root,e=filepath.Abs(root);if e!=nil{return "",e}
  rel,e:=filepath.Rel(root,base)
  if e!=nil||rel=="."||(rel!=".."&&!strings.HasPrefix(rel,".."+string(os.PathSeparator))){return "",errors.New("private package base inside project")}
 }
 dir:=filepath.Join(base,"agent-package-vault-"+hex.EncodeToString(digest[:]))
 if create{
  if e=os.MkdirAll(dir,0700);e!=nil{return "",e}
  // Ensure the newly created directory entry is itself durable.
  parent,e:=os.Open(base);if e!=nil{return "",e}
  e=parent.Sync();parent.Close();if e!=nil{return "",e}
 }
 info,e=os.Lstat(dir);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "",errors.New("unsafe private package vault")}
 return dir,nil
}

func(s *Server) storeAgentPrivatePackage(origin agentPrivateQueueOrigin,name string,data []byte)error{
 if len(data)==0||int64(len(data))>agentPackageDownloadMax{return errors.New("private package size out of bounds")}
 path,e:=s.agentPrivatePackagePath(origin,name,true);if e!=nil{return e}
 tmp,e:=os.CreateTemp(filepath.Dir(path),".package-");if e!=nil{return e}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return e}
 if e=tmp.Sync();e!=nil{tmp.Close();return e}
 if e=tmp.Close();e!=nil{return e}
 // A separate inode from the native queue/archives. No replace, no
 // cross-owner digest deduplication, no write through hardlink aliases.
 if e=os.Link(tmp.Name(),path);e!=nil{return e}
 dir,e:=os.Open(filepath.Dir(path));if e!=nil{return e}
 e=dir.Sync();dir.Close();return e
}

// Requires the canonical owner-scoped conversation receipt, not just a
// package name/digest. The vault may supply the initial one-shot native
// publication for v2 staged packages, never recovery or automatic requeue.
func(s *Server) readAgentPrivatePackage(origin agentPrivateQueueOrigin,c agentchat.ToolCallRecord)([]byte,string,error){
 if !agentDownloadablePatchReceipt(c){return nil,"",errors.New("invalid private package receipt")}
 name:=filepath.Base(c.QueuePath)
 path,e:=s.agentPrivatePackagePath(origin,name,false);if e!=nil{return nil,"",e}
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()!=c.PackageSize{return nil,"",errors.New("private package unavailable")}
 f,e:=os.Open(path);if e!=nil{return nil,"",e};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened)||opened.Size()!=c.PackageSize{return nil,"",errors.New("private package changed")}
 data,e:=io.ReadAll(io.LimitReader(f,c.PackageSize+1))
 if e!=nil||int64(len(data))!=c.PackageSize{return nil,"",errors.New("private package read failed")}
 digest:=sha256.Sum256(data)
 if hex.EncodeToString(digest[:])!=c.PackageSHA256{return nil,"",errors.New("private package digest mismatch")}
 return data,name,nil
}
