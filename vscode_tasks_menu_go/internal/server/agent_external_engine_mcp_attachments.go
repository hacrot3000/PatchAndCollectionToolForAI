package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type ExternalMCPAttachment struct{
 ID string `json:"id"`
 Name string `json:"name"`
 MediaType string `json:"media_type"`
 Size int64 `json:"size"`
 SHA256 string `json:"sha256"`
 Text string `json:"text,omitempty"`
}
type ExternalMCPAttachmentReader interface{
 ReadMCPAttachment(context.Context,agentengine.SessionRef,string)(ExternalMCPAttachment,error)
}
type externalMCPAttachmentGrant interface{
 AttachmentIDs(context.Context,agentengine.SessionRef)([]string,error)
}
func validExternalAttachmentID(id string)bool{
 return strings.HasPrefix(id,"att_")&&validAttemptHex(strings.TrimPrefix(id,"att_"),32)
}
func externalMCPAttachmentID(raw []byte)(string,error){
 if len(raw)==0||len(raw)>1024{return "",agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return "",agentengine.ErrScope}
 t,e=d.Token();if e!=nil||t!="attachment_id"{return "",agentengine.ErrScope}
 var id string;if d.Decode(&id)!=nil||!validExternalAttachmentID(id)||d.More(){return "",agentengine.ErrScope}
 t,e=d.Token();if e!=nil||t!=json.Delim('}'){return "",agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return "",agentengine.ErrScope};return id,nil
}
func validateMCPAttachment(ctx context.Context,id string,item ExternalMCPAttachment)error{
 if !validExternalAttachmentID(id)||item.ID!=id||item.Name==""||len(item.Name)>120||strings.ContainsAny(item.Name,"/\\\x00\r\n")||!utf8.ValidString(item.Text)||
 strings.ContainsRune(item.Text,0)||item.Size!=int64(len(item.Text))||item.Size>agentMaxAttachmentBytes||
 (item.MediaType!="text/plain"&&item.MediaType!="application/json")||item.MediaType=="application/json"&&!json.Valid([]byte(item.Text)){return agentengine.ErrScope}
 sum:=sha256.Sum256([]byte(item.Text));if hex.EncodeToString(sum[:])!=item.SHA256{return agentengine.ErrScope}
 raw,e:=json.Marshal(item);if e!=nil||inspectExternalJSON(ctx,raw)!=nil{return agentengine.ErrScope};return nil
}
func(b *ExternalMCPReadBackend) attachmentObservation(ctx context.Context,ref agentengine.SessionRef,tool,id string)(any,error){
 if b==nil||b.AttachmentReads==nil||b.Policy==nil{return nil,agentengine.ErrUnsupported}
 read:=func(id string)(ExternalMCPAttachment,error){
  var none ExternalMCPAttachment
  if !validExternalAttachmentID(id)||b.Policy.AuthorizeCatalog(ctx,ref,tool,id)!=nil{return none,agentengine.ErrScope}
  item,e:=b.AttachmentReads.ReadMCPAttachment(ctx,ref,id);if e!=nil{return none,e}
  if e=validateMCPAttachment(ctx,id,item);e!=nil{return none,e}
  if e=b.Policy.AuthorizeCatalog(ctx,ref,tool,id);e!=nil{return none,e}
  return item,nil
 }
 if tool=="read_attachment"{return read(id)}
 if tool!="list_attachments"{return nil,agentengine.ErrUnsupported}
 grant,ok:=b.Policy.(externalMCPAttachmentGrant);if !ok{return nil,agentengine.ErrUnsupported}
 ids,e:=grant.AttachmentIDs(ctx,ref);if e!=nil||len(ids)>512{return nil,agentengine.ErrScope}
 // Enumerate only explicit grant IDs, not workspace paths or foreign
 // attachment directories. Do not reveal stale/missing/foreign metadata.
 items:=[]ExternalMCPAttachment{}
 for _,id:=range ids{
  if e=ctx.Err();e!=nil{return nil,e}
  item,e:=read(id);if e!=nil{return nil,e};item.Text=""
  items=append(items,item)
 }
 return map[string]any{"items":items,"truncated":false},nil
}
