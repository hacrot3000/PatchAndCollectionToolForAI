package server

import (
 "context"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/session"
)

const privateEvidenceCallLimit=32
const privateEvidenceArchiveLimit=8

type privateEvidenceCount struct{
 Files int `json:"files"`
 Bytes int64 `json:"bytes"`
}
type privateEvidenceInventory struct{
 Categories map[string]privateEvidenceCount `json:"categories"`
 TotalBytes int64 `json:"total_bytes"`
 DuplicateRuntimeBytes int64 `json:"matching_runtime_copy_bytes"`
 Receipts int `json:"receipts_examined"`
 ArchiveParts int `json:"archive_parts_examined"`
 Unverified int `json:"unverified_receipts"`
 Truncated bool `json:"truncated"`
 Incomplete bool `json:"incomplete"`
}

// Logical bytes: distinct published paths, not physical allocation or
// reclaimable disk space. No owner-independent directory enumeration.
func(v *privateEvidenceInventory) add(category string,size int64){
 if size<0{return}
 n:=v.Categories[category];n.Files++;n.Bytes+=size
 v.Categories[category]=n;v.TotalBytes+=size
}
func(v *privateEvidenceInventory) addFile(category,path string,max int64)bool{
 st,e:=os.Lstat(path)
 if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()<1||st.Size()>max{v.Incomplete=true;return false}
 v.add(category,st.Size());return true
}

// privateDispatchMarkerMatchesReceipt reports whether an on-disk dispatch marker
// matches the journal-bound tool call. A marker never proves execution started.
func privateDispatchMarkerMatchesReceipt(path string, c agentchat.ToolCallRecord) bool {
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return false
	}
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() < 1 || st.Size() > 4096 {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) || opened.Size() != st.Size() {
		return false
	}
	raw, e := io.ReadAll(io.LimitReader(f, 4097))
	var marker struct {
		Version       int
		CallID        string
		PackageSHA256 string
		Revision      uint64
		At            time.Time
	}
	if e != nil || int64(len(raw)) != st.Size() || json.Unmarshal(raw, &marker) != nil || marker.Version != 1 ||
		marker.CallID != c.CallID || marker.PackageSHA256 != c.PackageSHA256 || marker.Revision == 0 || marker.At.IsZero() {
		return false
	}
	return true
}

// Count an exact, immutable dispatch marker only after matching its
// conversation receipt. A marker never proves execution started.
func (v *privateEvidenceInventory) dispatch(path string, c agentchat.ToolCallRecord) {
	if !privateDispatchMarkerMatchesReceipt(path, c) {
		if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() {
			v.Incomplete = true
		}
		return
	}
	st, _ := os.Lstat(path)
	v.add("dispatch_claim", st.Size())
}

// Read only under the exact conversation turn lease. ArchivedPatchHistory
// independently validates owner, project, segment and checksum. Counts
// remain bounded even if a conversation has years of execution history.
func(s *Server) agentPrivateEvidenceInventory(ctx context.Context,store *agentchat.Store,x agentchat.Session)privateEvidenceInventory{
 v:=privateEvidenceInventory{Categories:map[string]privateEvidenceCount{}}
 seen:=map[string]agentchat.ToolCallRecord{}
 nativeSeen:=map[string]bool{}
 visit:=func(c agentchat.ToolCallRecord)bool{
  if ctx.Err()!=nil{v.Incomplete=true;return false}
  name:=filepath.Base(c.QueuePath)
  if !agentPrivatePackageVaultName(name){return true}
  if !agentDownloadablePatchReceipt(c){v.Unverified++;v.Incomplete=true;return true}
  if old,ok:=seen[name];ok{
   if old.CallID!=c.CallID||old.PackageSHA256!=c.PackageSHA256||old.PackageSize!=c.PackageSize||old.PatchSessionID!=c.PatchSessionID{v.Incomplete=true;v.Unverified++}
   return true
  }
  if v.Receipts>=privateEvidenceCallLimit{v.Truncated=true;return false}
  v.Receipts++;seen[name]=c
  origin:=agentPrivateQueueOrigin{x.Owner,x.ID}
  vault,e:=s.agentPrivatePackagePath(origin,name,false)
  if e!=nil{v.Incomplete=true;v.Unverified++;return true}
  _,_,e=s.readAgentPrivatePackage(origin,c)
  vaultVerified:=e==nil
  if vaultVerified{v.add("original_package",c.PackageSize)}else{v.Incomplete=true;v.Unverified++}
  if agentPrivatePackageStagedName(name){v.dispatch(vault+".dispatch",c)}
  if c.PatchSessionID==""{return true}
  i,ok:=s.readSharedAgentPatchIntent(c.PatchSessionID)
  if !ok||!i.matches(x.Owner,x.ID,c){v.Incomplete=true;return true}
  if nativeSeen[i.NativeID]{v.Incomplete=true;return true}
  nativeSeen[i.NativeID]=true
  path,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false)
  if e!=nil||scope!=i.Scope{v.Incomplete=true;return true}
  v.addFile("selection_intent",path,16384)
  f,ok:=s.readSharedAgentPatchFinal(i)
  if !ok{if c.Status=="done"||c.Status=="error"{v.Incomplete=true};return true}
  if c.RunID!=""&&c.RunID!=f.RunID{v.Incomplete=true;return true}
  if (c.Status=="done"||c.Status=="error")&&c.Status!=f.Status{v.Incomplete=true;return true}
  v.addFile("final_receipt",path+".final.json",32768)
  if _,ok:=s.readSharedAgentHistory(i,f);ok{v.addFile("history_projection",path+".history.json",32768)}
  if _,ok:=s.readSharedAgentArtifacts(i,f);ok{v.addFile("artifact_projection",path+".artifacts.json",sharedAgentArtifactLimit)}
  // Legacy v1/v2 native copies live under shared patchs/. Do not scan or
  // attribute those files. v3 has its own deterministic scoped directory.
  if !agentPrivatePackageRuntimeName(name){return true}
  project,owner:=string(i.ProjectID),string(i.UserID)
  runtimeVerified:=false
  category:=""
  if f.Status=="done"{
   if session.VerifyPrivateNativeRuntimePackage(i.Workspace,project,owner,name,i.SHA256,i.Size,true)==nil{category="runtime_pass_archive";runtimeVerified=true}
  }else{
   switch session.PrivateNativeRetirementState(i.Workspace,project,owner,name,i.SHA256,i.Size){
   case "retained":category="runtime_failed_input";runtimeVerified=true
   case "retired":category="runtime_retired_archive";runtimeVerified=true
   }
  }
  if runtimeVerified{
   v.add(category,i.Size)
   if vaultVerified{v.DuplicateRuntimeBytes+=i.Size}
  }else{v.Incomplete=true}
  return true
 }
 visitCall:=func(c agentchat.ToolCallRecord)bool{
  if !visit(c){return false}
  for n:=len(c.Attempts)-1;n>=0;n--{
   if !visit(agentFailureAttempt(c,c.Attempts[n])){return false}
  }
  return true
 }
 for n:=len(x.ToolCalls)-1;n>=0;n--{if !visitCall(x.ToolCalls[n]){return v}}
 for part:=x.PatchArchiveParts;part>0;part--{
  if v.ArchiveParts>=privateEvidenceArchiveLimit{v.Truncated=true;break}
  if ctx.Err()!=nil{v.Incomplete=true;break}
  entries,e:=store.ArchivedPatchHistory(x.ID,x.Owner,part)
  if e!=nil{v.Incomplete=true;break}
  v.ArchiveParts++
  for n:=len(entries)-1;n>=0;n--{if !visitCall(entries[n].Call){return v}}
 }
 return v
}
