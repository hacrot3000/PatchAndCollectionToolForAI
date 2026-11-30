package server

import (
 "archive/zip"
 "bytes"
 "encoding/json"
 "io"
 "os"
 "path"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

type uceTargetState struct {
 Kind string `json:"kind"`
 Size *int `json:"size,omitempty"`
 SHA256 string `json:"sha256,omitempty"`
}
type ucePostFile struct {
 Path string `json:"path"`
 Action string `json:"action"`
 Before uceTargetState `json:"before"`
 After uceTargetState `json:"after"`
}
type ucePostState struct {
 Version int `json:"version"`
 PackageSHA256 string `json:"package_sha256"`
 Scope string `json:"scope"`
 Files []ucePostFile `json:"files"`
}
type uceNativeResult struct {
 Format string `json:"format"`
 Version int `json:"format_version"`
 PatchFile string `json:"patch_file"`
 SHA256 string `json:"patch_sha256"`
 Status string `json:"status"`
 Stage string `json:"stage"`
 RC *int `json:"rc"`
 PostState *ucePostState `json:"uce_post_state"`
}
type ucePostOp struct {
 Kind string `json:"kind"`
 File string `json:"file"`
 SHA256 string `json:"sha256"`
 NewSHA256 string `json:"new_sha256"`
 Create bool `json:"create"`
 Content *string `json:"content"`
}
type ucePostPackage struct {
 Manifest struct {
  Project patchtool.ProjectIdentity `json:"project"`
  Patch struct{Version string `json:"version"`} `json:"patch"`
  Targets []string `json:"targets"`
 }
 Ops struct {
  Protocol string `json:"protocol"`
  Ops []ucePostOp `json:"ops"`
 }
}

func ucePostPath(p string)bool{
 if p==""||len(p)>512||p=="."||p==".."||path.Clean(p)!=p||strings.HasPrefix(p,"/")||strings.HasPrefix(p,"../")||strings.ContainsAny(p,"\\:\r\n\x00"){return false}
 for _,ch:=range p{if ch<32||ch==127{return false}}
 return true
}
func ucePostDigest(d string)bool{return len(d)==64&&strings.Trim(d,"0123456789abcdef")==""}
func ucePostMissing(v uceTargetState)bool{return v.Kind=="missing"&&v.Size==nil&&v.SHA256==""}
func ucePostExact(v uceTargetState,d string)bool{return v.Kind=="file"&&v.Size!=nil&&*v.Size>=0&&*v.Size<=8<<20&&ucePostDigest(d)&&v.SHA256==d}

// Read the exact native successful package, never live project source.
func(s *Server) readUCEPostPackage(call agentchat.ToolCallRecord,identity patchtool.ProjectIdentity)(*ucePostPackage,bool){
 name:=filepath.Base(call.QueuePath)
 if name=="."||name==""||call.QueuePath!="patchs/"+name||call.PackageSize<=0||call.PackageSize>2<<20||!ucePostDigest(call.PackageSHA256){return nil,false}
 dir:=s.Workspace
 for _,p:=range []string{"patchs","patched"}{
  dir=filepath.Join(dir,p)
  info,e:=os.Lstat(dir);if e!=nil||!info.IsDir()||info.Mode()&os.ModeSymlink!=0{return nil,false}
 }
 file:=filepath.Join(dir,name)
 info,e:=os.Lstat(file);if e!=nil||!info.Mode().IsRegular()||info.Size()!=call.PackageSize{return nil,false}
 f,e:=os.Open(file);if e!=nil{return nil,false};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(info,opened){return nil,false}
 raw,e:=io.ReadAll(io.LimitReader(f,call.PackageSize+1))
 if e!=nil||int64(len(raw))!=call.PackageSize||agentchat.ProviderPayloadDigest(raw)!=call.PackageSHA256{return nil,false}
 z,e:=zip.NewReader(bytes.NewReader(raw),int64(len(raw)))
 if e!=nil||len(z.File)!=2{return nil,false}
 var out ucePostPackage
 seen:=map[string]bool{}
 for _,member:=range z.File{
  if seen[member.Name]||member.UncompressedSize64>8<<20||!member.Mode().IsRegular(){return nil,false}
  seen[member.Name]=true
  var dst any
  switch member.Name{
  case "PATCH_TOOL_MANIFEST.json":dst=&out.Manifest
  case "PATCH_TOOL_OPS.json":dst=&out.Ops
  default:return nil,false
  }
  in,e:=member.Open();if e!=nil{return nil,false}
  body,e:=io.ReadAll(io.LimitReader(in,(8<<20)+1));ce:=in.Close()
  if e!=nil||ce!=nil||len(body)>8<<20||uint64(len(body))!=member.UncompressedSize64||json.Unmarshal(body,dst)!=nil{return nil,false}
 }
 if out.Manifest.Project!=identity||out.Manifest.Patch.Version!="uce-1"||out.Ops.Protocol!="uce-1"{return nil,false}
 return &out,true
}

// Validate trusted History data against the independently checked archive.
// This does not establish trust in arbitrary caller JSON or mint F refs.
func verifyUCEPostState(result uceNativeResult,call agentchat.ToolCallRecord,pkg *ucePostPackage)(*ucePostState,bool){
 p:=result.PostState
 if pkg==nil||p==nil||result.Format!="python-patch-tool-patch-result"||result.Version!=1||
  result.PatchFile!=filepath.Base(call.QueuePath)||result.SHA256!=call.PackageSHA256||!ucePostDigest(result.SHA256)||
  result.Status!="PASS"||result.Stage!="complete"||result.RC==nil||*result.RC!=0||
  p.Version!=1||p.PackageSHA256!=call.PackageSHA256||p.Scope!="declared_uce_targets"||
  len(p.Files)==0||len(p.Files)>64||len(p.Files)!=len(pkg.Manifest.Targets)||len(p.Files)!=len(pkg.Ops.Ops){return nil,false}
 targets:=map[string]bool{}
 for _,target:=range pkg.Manifest.Targets{if !ucePostPath(target)||targets[target]{return nil,false};targets[target]=true}
 rows:=map[string]ucePostFile{}
 for _,row:=range p.Files{
  if !targets[row.Path]||rows[row.Path].Path!=""{return nil,false}
  rows[row.Path]=row
 }
 seen:=map[string]bool{}
 for _,op:=range pkg.Ops.Ops{
  if !targets[op.File]||seen[op.File]{return nil,false};seen[op.File]=true
  row,ok:=rows[op.File];if !ok{return nil,false}
  switch op.Kind{
  case "uce_remove":
   if op.Create||row.Action!="delete"||!ucePostExact(row.Before,op.SHA256)||!ucePostMissing(row.After){return nil,false}
  case "uce_write":
   if op.Content==nil||agentchat.ProviderPayloadDigest([]byte(*op.Content))!=op.NewSHA256||
    !ucePostExact(row.After,op.NewSHA256)||*row.After.Size!=len(*op.Content){return nil,false}
   if op.Create{
    if row.Action!="create"||!ucePostMissing(row.Before)||(op.SHA256!=""&&op.SHA256!=agentchat.ProviderPayloadDigest(nil)){return nil,false}
   }else if row.Action!="modify"||!ucePostExact(row.Before,op.SHA256){return nil,false}
  default:return nil,false
  }
 }
 return p,true
}

// The complete proof remains local and is returned separately from the
// bounded provider-facing diagnostic. Only the uniquely matched History
// result may expose this pointer to callers.
func(s *Server) agentAttachUCEPostState(evidence map[string]any,result uceNativeResult,call agentchat.ToolCallRecord,identity patchtool.ProjectIdentity)*ucePostState{
 if result.PostState==nil{return nil}
 pkg,ok:=s.readUCEPostPackage(call,identity);if !ok{return nil}
 proof,ok:=verifyUCEPostState(result,call,pkg);if !ok{return nil}
 attachUCEPostStateSummary(evidence,proof)
 return proof
}

func attachUCEPostStateSummary(evidence map[string]any,proof *ucePostState){
 raw,err:=json.Marshal(proof);if err!=nil{return}
 evidence["uce_post_state_verified"]=true
 evidence["uce_post_state_sha256"]=agentchat.ProviderPayloadDigest(raw)
 evidence["uce_post_state_file_count"]=len(proof.Files)
 evidence["uce_post_state"]=proof
 b,err:=json.Marshal(evidence)
 if err!=nil||len(b)>agentPatchFeedbackLimit{
  delete(evidence,"uce_post_state")
  evidence["uce_post_state_local_only"]=true
 }
}

// Reuse the native History selector, including its ambiguity, project and
// approved archive gates. No new History reader or fallback to model JSON.
func(s *Server) agentReadUCEPostState(call agentchat.ToolCallRecord)(string,*ucePostState,bool){
 if call.RunID==""||call.Status!="done"{return "",nil,false}
 candidate:=call;candidate.Status="running"
 var proof *ucePostState
 status,raw,runID,found:=s.agentHistoryResultFromHistory(candidate,false,&proof)
 if !found||status!="done"||runID!=call.RunID||proof==nil{return "",nil,false}
 return raw,proof,true
}
