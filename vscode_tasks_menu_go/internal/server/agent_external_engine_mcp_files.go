package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "path"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
type externalMCPFileArgs struct{ProfileID,Path,SourceRef string}
func externalRemoteLiteral(p string)bool{
 if !path.IsAbs(p)||path.Clean(p)!=p||p=="/"||len(p)>4096||strings.TrimSpace(p)!=p||strings.ContainsAny(p,"*?[]\\"){return false}
 for _,c:=range p{if unicode.IsControl(c){return false}}
 return true
}
func parseExternalMCPFileArgs(tool string,raw []byte)(externalMCPFileArgs,error){
 var none externalMCPFileArgs
 if len(raw)>16384{return none,agentengine.ErrScope}
 fields:=map[string]bool{"profile_id":true}
 switch tool{case "ssh_read_file":fields["path"]=true;case "ssh_transfer":fields["destination"]=true;fields["source_ref"]=true;default:return none,agentengine.ErrUnsupported}
 d:=json.NewDecoder(bytes.NewReader(raw));t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return none,agentengine.ErrScope}
 values:=map[string]string{}
 for d.More(){
  t,e=d.Token();k,ok:=t.(string);if e!=nil||!ok||!fields[k]{return none,agentengine.ErrScope}
  if _,ok=values[k];ok{return none,agentengine.ErrScope}
  var v string;if d.Decode(&v)!=nil||v==""{return none,agentengine.ErrScope};values[k]=v
 }
 t,e=d.Token();if e!=nil||t!=json.Delim('}')||len(values)!=len(fields){return none,agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return none,agentengine.ErrScope}
 id:=values["profile_id"];if len(id)>128||strings.TrimSpace(id)!=id||strings.ContainsAny(id,"/\\*?[]\x00\r\n"){return none,agentengine.ErrScope}
 result:=externalMCPFileArgs{ProfileID:id,Path:values["path"]}
 if tool=="ssh_transfer"{result.Path=values["destination"];result.SourceRef=values["source_ref"];if !validExternalAttachmentID(result.SourceRef){return none,agentengine.ErrScope}}
 if !externalRemoteLiteral(result.Path){return none,agentengine.ErrScope};return result,nil
}
// The trusted file service resolves exact profile/credential and remote
// account policy. It must verify bounded download staging and remote
// restrictions (including path resolution and symlink/overwrite semantics).
// A positive upload result requires authoritative remote settlement, not
// merely an acknowledged SFTP write or a matching readback.
type ExternalMCPFileService interface{
 ResolveFileTarget(context.Context,agentengine.SessionRef,string,string,string)(ExternalMCPFileTarget,error)
 ReadFile(context.Context,agentengine.SessionRef,ExternalMCPFileBinding)([]byte,error)
 UploadFile(context.Context,agentengine.SessionRef,ExternalMCPFileBinding,[]byte)(string,error)
}
type ExternalMCPFileTarget struct{Label,Pin string}
type ExternalMCPFileBinding struct{
 OperationID,Tool,ProfileID,RemotePath,TargetPin,SourceRef,SourceSHA256 string
}
type ExternalMCPFileExecutor struct{
 Reads *ExternalMCPReadBackend
 Reviews *ExternalMCPReviewStore
 Service ExternalMCPFileService
 Transfers bool
}
func(x *ExternalMCPFileExecutor)resolve(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPFileBinding,ExternalMCPFileTarget,[]byte,error){
 var none ExternalMCPFileBinding;var target ExternalMCPFileTarget
 if x==nil||x.Reads==nil||x.Service==nil||!validExternalEffectID(req.OperationID){return none,target,nil,agentengine.ErrDisabled}
 args,e:=parseExternalMCPFileArgs(req.Tool,req.Arguments);if e!=nil{return none,target,nil,e}
 if e=x.Reads.validate(ctx,ref,req.Tool);e!=nil{return none,target,nil,e}
 if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,args.ProfileID);e!=nil{return none,target,nil,e}
 target,e=x.Service.ResolveFileTarget(ctx,ref,req.Tool,args.ProfileID,args.Path)
 if e!=nil||target.Label==""||len(target.Label)>512||!validAttemptHex(target.Pin,32){return none,target,nil,agentengine.ErrScope}
 binding:=ExternalMCPFileBinding{OperationID:req.OperationID,Tool:req.Tool,ProfileID:args.ProfileID,RemotePath:args.Path,TargetPin:target.Pin,SourceRef:args.SourceRef}
 var raw []byte
 if req.Tool=="ssh_transfer"{
  if !x.Transfers||x.Reads.AttachmentReads==nil{return none,target,nil,agentengine.ErrUnsupported}
  if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,"read_attachment",args.SourceRef);e!=nil{return none,target,nil,e}
  item,e:=x.Reads.AttachmentReads.ReadMCPAttachment(ctx,ref,args.SourceRef)
  if e!=nil||validateMCPAttachment(ctx,args.SourceRef,item)!=nil{return none,target,nil,agentengine.ErrScope}
  binding.SourceSHA256=item.SHA256;raw=[]byte(item.Text)
 }
 return binding,target,raw,nil
}
func(x *ExternalMCPFileExecutor)ReviewTarget(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPReviewTarget,error){
 binding,target,_,e:=x.resolve(ctx,ref,req);if e!=nil{return ExternalMCPReviewTarget{},e}
 pin,e:=operation.Digest(binding);if e!=nil{return ExternalMCPReviewTarget{},e}
 label:=fmt.Sprintf("%s | %s | max %d bytes",target.Label,binding.RemotePath,agentMaxAttachmentBytes)
 if binding.Tool=="ssh_transfer"{label+=fmt.Sprintf(" | upload immutable attachment %s | SHA-256 %s | may overwrite existing remote file",binding.SourceRef,binding.SourceSHA256)}
 if len(label)>1024{return ExternalMCPReviewTarget{},agentengine.ErrUnsupported}
 return ExternalMCPReviewTarget{Label:label,Fingerprint:pin},nil
}
func(x *ExternalMCPFileExecutor)authorize(ctx context.Context,ref agentengine.SessionRef,b ExternalMCPFileBinding)error{
 if x.Reviews==nil||x.Reviews.gate.authorizeEffect(ctx,ref)!=nil{return agentengine.ErrScope}
 pin,e:=operation.Digest(b);if e!=nil{return e}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,ref,b.OperationID,b.Tool,pin);if e!=nil{return e}
 if r.ExpiresAt<=time.Now().Unix(){return agentengine.ErrScope};return nil
}
func(x *ExternalMCPFileExecutor)Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 unknown:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Unknown}
 binding,_,raw,e:=x.resolve(ctx,ref,req);if e!=nil{return rejected,e}
 if e=x.authorize(ctx,ref,binding);e!=nil{return rejected,e}
 var result any
 if binding.Tool=="ssh_read_file"{
  data,e:=x.Service.ReadFile(ctx,ref,binding);if e!=nil{return unknown,operation.ErrUnknown}
  if len(data)>agentMaxAttachmentBytes||!utf8.Valid(data)||strings.ContainsRune(string(data),0){return unknown,operation.ErrUnknown}
  sum:=sha256.Sum256(data)
  result=map[string]any{"path":binding.RemotePath,"size":len(data),"sha256":hex.EncodeToString(sum[:]),"text":string(data)}
 }else{
  proof,e:=x.Service.UploadFile(ctx,ref,binding,raw);if e!=nil||!validAttemptHex(proof,32){return unknown,operation.ErrUnknown}
  // The trusted service has completed its independent remote settlement
  // check. Persist only this bound evidence before result publication.
  if e=x.recordTransferSettlement(ctx,ref,req,binding,raw,proof);e!=nil{return unknown,operation.ErrUnknown}
  result=externalTransferProjection(binding,len(raw))
 }
 fresh,_,_,e:=x.resolve(ctx,ref,req)
 if e!=nil||fresh!=binding||x.authorize(ctx,ref,binding)!=nil{return unknown,operation.ErrUnknown}
 return externalMCPFileResult(ctx,req.OperationID,result)
}
func externalMCPFileResult(ctx context.Context,id string,result any)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if ctx==nil||ctx.Err()!=nil{return unknown,operation.ErrUnknown}
 encoded,e:=json.Marshal(result)
 if e!=nil||len(encoded)>256<<10||inspectExternalJSON(ctx,encoded)!=nil{return unknown,operation.ErrUnknown}
 return agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Accepted,Result:encoded},nil
}
