package server

import (
 "archive/zip"
 "bytes"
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

 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// External AI has no session-scoped F/H handles. Group exact edits by path
// and observed digest. Paste only queues; native OPS owns preflight, execution
// and rollback. Never manufacture evidence from current workspace bytes.
type compactOPSFile struct {
 Path string `json:"path"`
 SHA256 string `json:"sha256,omitempty"`
 Create *string `json:"create,omitempty"`
 Edits []struct {
  Old *string `json:"old"`
  New *string `json:"new"`
 } `json:"edits,omitempty"`
}
type compactOPSPredecessor struct {
 PatchID string `json:"patch_id,omitempty"`
 PatchFile string `json:"patch_file,omitempty"`
 Action string `json:"action"`
 Reason string `json:"reason"`
}
func compactOPSPath(p string)bool{
 if p==""||p=="."||len(p)>1024||strings.ContainsAny(p,"\\:")||path.IsAbs(p)||path.Clean(p)!=p{return false}
 for _,part:=range strings.Split(p,"/"){if part==""||part=="."||part==".."{return false}}
 for _,c:=range p{if unicode.IsControl(c){return false}}
 return true
}
func pastedCompactOPSPackage(input string,identity patchtool.ProjectIdentity,name string)([]byte,error){
 if len(input)==0||len(input)>maxPatchPasteBytes||!utf8.ValidString(input){return nil,fmt.Errorf("PATCH OPS must be valid UTF-8 within 8 MiB")}
 dec:=json.NewDecoder(strings.NewReader(unwrapPasteFence(input)))
 dec.DisallowUnknownFields()
 var req struct{
  Project patchtool.ProjectIdentity `json:"project"`
  Files []compactOPSFile `json:"files"`
  Previous *compactOPSPredecessor `json:"previous_failure,omitempty"`
 }
 if err:=dec.Decode(&req);err!=nil{return nil,fmt.Errorf("PATCH OPS requires one JSON object: %w",err)}
 var extra any
 if dec.Decode(&extra)!=io.EOF{return nil,fmt.Errorf("PATCH OPS requires exactly one JSON object")}
 if identity.Key==""||identity.ID==""||req.Project!=identity{return nil,fmt.Errorf("PATCH OPS project.key and project.id must match current AI Pack")}
 if len(req.Files)==0||len(req.Files)>128{return nil,fmt.Errorf("PATCH OPS requires 1..128 file entries")}
 targets:=[]string{}
 checks:=[]map[string]any{}
 ops:=[]map[string]any{}
 seen:=map[string]bool{}
 for _,f:=range req.Files{
  key:=strings.ToLower(f.Path)
  if !compactOPSPath(f.Path)||seen[key]{return nil,fmt.Errorf("PATCH OPS requires distinct canonical project-relative paths")}
  seen[key]=true
  targets=append(targets,f.Path)
  if f.Create!=nil{
   if f.SHA256!=""||len(f.Edits)!=0||strings.ContainsRune(*f.Create,0){return nil,fmt.Errorf("new file requires create text only, no sha256 or edits")}
   sum:=sha256.Sum256([]byte(*f.Create))
   checks=append(checks,map[string]any{"path":f.Path,"exists":false})
   ops=append(ops,map[string]any{"kind":"uce_write","file":f.Path,"create":true,"sha256":"","new_sha256":hex.EncodeToString(sum[:]),"content":*f.Create})
  }else{
   digest,err:=hex.DecodeString(f.SHA256)
   if err!=nil||len(digest)!=32||len(f.Edits)==0{return nil,fmt.Errorf("existing file requires observed SHA256 and nonempty edits; COLLECT missing evidence")}
   checks=append(checks,map[string]any{"path":f.Path,"exists":true,"sha256":strings.ToLower(f.SHA256)})
   for _,e:=range f.Edits{
    if e.Old==nil||*e.Old==""||e.New==nil||*e.Old==*e.New||strings.ContainsRune(*e.Old,0)||strings.ContainsRune(*e.New,0){return nil,fmt.Errorf("edit requires nonempty exact old text and distinct new text (empty new deletes span)")}
    ops=append(ops,map[string]any{"kind":"replace","file":f.Path,"old":*e.Old,"new":*e.New,"mode":"exact"})
   }
  }
  if len(ops)>512{return nil,fmt.Errorf("PATCH OPS operation limit 512 exceeded; split proposal")}
 }
 manifest:=map[string]any{
  "schema_version":1,"project":identity,
  "patch":map[string]any{"id":fmt.Sprintf("compact-ops-%s-%d",name,time.Now().UTC().UnixNano()),"summary":"Data-only exact source edits; review before execution"},
  "compatibility":map[string]any{"min_tool_version":"6.20.2"},
  "targets":targets,"preflight":map[string]any{"files":checks},
  "recovery":map[string]any{"rollback":map[string]any{"targets":targets,"on":[]string{"payload_failure"},"max_total_bytes":1<<26}},
 }
 if p:=req.Previous;p!=nil{
  switch p.Action{case "delete","retry_before","run_after","block":default:return nil,fmt.Errorf("invalid previous_failure.action")}
  if (p.PatchID=="")== (p.PatchFile=="")||strings.TrimSpace(p.Reason)==""||len(p.Reason)>1000{return nil,fmt.Errorf("previous_failure requires exactly one patch_id or patch_file and reason")}
  manifest["batch"]=map[string]any{"previous_failure":p}
 }
 m,err:=json.Marshal(manifest);if err!=nil{return nil,err}
 o,err:=json.Marshal(map[string]any{"ops":ops});if err!=nil{return nil,err}
 var buf bytes.Buffer
 zw:=zip.NewWriter(&buf)
 for _,entry:=range []struct{name string;data []byte}{{"PATCH_TOOL_MANIFEST.json",m},{"PATCH_TOOL_OPS.json",o}}{
  w,err:=zw.Create(entry.name);if err!=nil{return nil,err}
  if _,err=w.Write(entry.data);err!=nil{return nil,err}
 }
 if err:=zw.Close();err!=nil{return nil,err}
 return buf.Bytes(),nil
}
