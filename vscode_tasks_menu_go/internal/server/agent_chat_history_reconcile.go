package server

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// The native runner moves successful packages from patchs/ to patchs/patched/.
// Dispatch MUST validate the queue copy, but completion may validate either
// exact location. A ZIP alone never proves that a patch passed.
func (s *Server) agentVerifyFinalPackage(record agentchat.ToolCallRecord) error {
 name := filepath.Base(record.QueuePath)
 if s.Config.SharedServerEnabled&&agentPrivatePackageRuntimeName(name){return errors.New("private runtime requires owner-bound final evidence")}
 if record.QueuePath != "patchs/"+name || name == "." || name == "" ||
    record.PackageSize <= 0 || record.PackageSize > 2<<20 || len(record.PackageSHA256) != 64 {
  return errors.New("invalid approved package receipt")
 }
 receipt := patchUploadResult{Name:name,QueuePath:record.QueuePath,Size:record.PackageSize,SHA256:record.PackageSHA256}
 if s.agentVerifyQueuedPackage(receipt) == nil { return nil }
 // A failed input can have been retired before a consented feedback send
 // failed to build. Preserve the existing explicit reapply workflow while
 // never treating the ignore archive as PASS or as a dispatchable queue file.
 if record.Status=="error" && !s.Config.SharedServerEnabled {
  if digest,e:=hex.DecodeString(record.PackageSHA256);e==nil&&len(digest)==32{
   ignore:=filepath.Join(s.Workspace,"patchs","ignore")
   queueInfo,qe:=os.Lstat(filepath.Join(s.Workspace,"patchs"))
   info,ie:=os.Lstat(ignore)
   if qe==nil&&queueInfo.IsDir()&&queueInfo.Mode()&os.ModeSymlink==0&&ie==nil&&info.IsDir()&&info.Mode()&os.ModeSymlink==0{
    archive:=filepath.Join(ignore,"agent-failed-"+record.PackageSHA256+".zip")
    if fi,e:=os.Lstat(archive);e==nil&&fi.Mode().IsRegular()&&fi.Size()==record.PackageSize{
     if data,e:=os.ReadFile(archive);e==nil&&int64(len(data))==record.PackageSize{
      h:=sha256.Sum256(data);if hex.EncodeToString(h[:])==record.PackageSHA256{return nil}
     }
    }
   }
  }
 }
 root := s.Workspace
 for _, dir := range []string{"patchs","patched"} {
  root = filepath.Join(root,dir)
  fi,err:=os.Lstat(root)
  if err!=nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink!=0 { return errors.New("missing or unsafe native Patch archive") }
 }
 path:=filepath.Join(root,name)
 fi,err:=os.Lstat(path)
 if err!=nil || !fi.Mode().IsRegular() || fi.Mode()&os.ModeSymlink!=0 || fi.Size()!=record.PackageSize {
  return errors.New("approved Patch archive missing or changed")
 }
 data,err:=os.ReadFile(path)
 if err!=nil || int64(len(data))!=record.PackageSize { return errors.New("could not read archived Patch") }
 digest:=sha256.Sum256(data)
 if hex.EncodeToString(digest[:])!=record.PackageSHA256 { return errors.New("archived Patch SHA-256 mismatch") }
 return nil
}

// Adopt a finished, project-bound native History record when the original
// terminal's in-memory ProtocolState has expired. Require exactly one matching
// selected/executed package AND the approved immutable ZIP bytes. This is a
// read-only recovery path; never start or repeat any Patch action.
func (s *Server) agentFinalResultFromHistory(call agentchat.ToolCallRecord) (string,string,string,bool) {
 return s.agentHistoryResultFromHistory(call,false)
}

// agentLatestResultFromHistory is only used for an explicit user choice.
func (s *Server) agentLatestResultFromHistory(call agentchat.ToolCallRecord) (string,string,string,bool) {
 return s.agentHistoryResultFromHistory(call,true)
}

// A native session refused selection before executing. The user may later
// select the exact queued ZIP in the native Patch panel. This explicit,
 // narrow case can be recovered from one matching completed History run,
// but it must never be confused with an Agent-selected execution.
func agentManualPatchAfterRefusedSelection(call agentchat.ToolCallRecord) bool {
    return call.Status=="unknown" && call.SelectedIndex==0 &&
        call.PromptID=="" && call.RunID=="" && call.PatchSessionID!="" &&
        call.ApprovalExpiresAt!=nil &&
        strings.Contains(call.Result, "Workspace changed after the native session started; selection refused.")
}

// A crash, canceled handler or lost journal update can leave DISPATCHING
// before the prompt/index receipt is stored. The exact approved package may
// subsequently complete in the native UI. Do not infer an Agent selection or
// replay it. A unique timestamped native History result can establish outcome.
func agentPatchSelectionUnconfirmed(call agentchat.ToolCallRecord) bool {
 return (call.Status=="dispatching"||call.Status=="unknown") &&
  call.Name=="taskdeck_submit_patch" && call.PatchSessionID!="" &&
  call.NativeStartedAt!=nil && !call.NativeStartedAt.IsZero() &&
  call.ApprovalExpiresAt!=nil && call.SelectedIndex==0 &&
  call.PromptID=="" && call.RunID=="" &&
  !call.FeedbackSent && call.FeedbackStatus==""
}

// Bound total work rather than rejecting ordinary long-running projects at
// 500 history files. If the bound is exhausted, fail closed, never adopt a
// partial scan as a unique result.
const agentHistoryReconcileMaxEntries = 20000
const agentHistoryReconcileMaxBytes int64 = 256 << 20

func (s *Server) agentHistoryResultFromHistory(call agentchat.ToolCallRecord,latest bool, fullProof ...**ucePostState) (string,string,string,bool) {
 if s.Config.SharedServerEnabled{return "","","",false} // Raw native History lacks tenant provenance.
 if len(fullProof)>1{return "","","",false}
 if len(fullProof)==1&&fullProof[0]!=nil{*fullProof[0]=nil}
 if call.Status!="running" && call.Status!="unknown" && call.Status!="dispatching" {
  return "","","",false
 }
 packageVerified:=s.agentVerifyFinalPackage(call)==nil
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace)
 if err!=nil { return "","","",false }
 path:=s.Workspace
 for _,part:=range []string{"artifacts","patch_tool","history"} {
  path=filepath.Join(path,part)
  fi,err:=os.Lstat(path)
  if err!=nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink!=0 { return "","","",false }
 }
 entries,err:=os.ReadDir(path)
 if err!=nil || len(entries)>agentHistoryReconcileMaxEntries { return "","","",false }
 name:=filepath.Base(call.QueuePath)
 manualRecovery:=agentManualPatchAfterRefusedSelection(call)
 unconfirmedSelection:=!manualRecovery&&agentPatchSelectionUnconfirmed(call)
 unselectedRecovery:=manualRecovery||unconfirmedSelection
 var scannedBytes int64
 type row struct {
  Name string `json:"name"`
  Kind string `json:"kind"`
  Status string `json:"status"`
  RC *int `json:"rc"`
  FailureReason string `json:"failure_reason"`
  DiagnosisKind string `json:"diagnosis_kind"`
  Diagnosis struct {Kind string `json:"kind"`;Message string `json:"message"`} `json:"diagnosis"`
  OutputTail string `json:"output_tail"`
  IgnorePath string `json:"ignore_path"`
  PatchResult uceNativeResult `json:"patch_result"`
 }
 type match struct{status,result,run string; finished time.Time; proof *ucePostState}
 matches:=make([]match,0,2)
 for _,entry:=range entries {
  if entry.IsDir() || entry.Type()&os.ModeSymlink!=0 || !strings.HasSuffix(entry.Name(),".json") { continue }
  fi,err:=entry.Info()
  if err!=nil || !fi.Mode().IsRegular() || fi.Size()==0 || fi.Size()>1<<20 { continue }
  // Account for every candidate read; never assert uniqueness after
  // exceeding the bound. Legacy History filenames remain supported.
  if fi.Size()>agentHistoryReconcileMaxBytes-scannedBytes{return "","","",false}
  scannedBytes+=fi.Size()
  raw,err:=os.ReadFile(filepath.Join(path,entry.Name()))
  if err!=nil { continue }
  var report struct {
   Format string `json:"format"`
   FormatVersion int `json:"format_version"`
   RunID string `json:"run_id"`
   FinishedAt string `json:"finished_at"`
   ProjectIdentity patchtool.ProjectIdentity `json:"project_identity"`
   Selected []string `json:"selected"`
   ExecutionOrder []string `json:"execution_order"`
   Results []row `json:"results"`
   LocalHistorySkipped []struct {Name string `json:"name"`;SHA256 string `json:"sha256"`;IgnorePath string `json:"ignore_path"`} `json:"local_history_skipped"`
  }
  if json.Unmarshal(raw,&report)!=nil || report.Format!="python-patch-tool-last-run" ||
    report.FormatVersion!=2 || report.RunID=="" || len(report.RunID)>128 ||
    report.ProjectIdentity!=identity || len(report.Results)==0 || len(report.Results)>256 ||
    len(report.Selected)>256 || len(report.ExecutionOrder)>256 { continue }
  if call.RunID!="" && call.RunID!=report.RunID {continue}
  finished,stampErr:=time.Parse(time.RFC3339Nano,report.FinishedAt)
  if call.NativeStartedAt!=nil {
   if stampErr!=nil && call.RunID=="" {continue}
   if stampErr==nil && finished.Before(call.NativeStartedAt.Add(-5*time.Second)){continue}
  }
  if manualRecovery {
   // An unselected Agent call may only adopt a real subsequent manual
   // execution with a trustworthy timestamp, not a stale prior run.
   if stampErr!=nil || finished.Before(call.ApprovalExpiresAt.Add(-agentApprovalTTL-5*time.Second)){
    continue
   }
  }
  selected,executed:=0,0
  for _,n:=range report.Selected { if n==name { selected++ } }
  for _,n:=range report.ExecutionOrder { if n==name { executed++ } }
  if selected!=1 || executed>1 || (unselectedRecovery && executed!=1) {continue}
  count:=0
  var accepted match
  for _,item:=range report.Results {
   if item.Name!=name || strings.ToUpper(item.Kind)!="PATCH" { continue }
   status:=strings.ToUpper(item.Status)
   if status=="SKIPPED_DUPLICATE_LOCAL" {
    // Exact selected package, native non-execution row and immutable
    // ignore archive. An older PASS with the same hash is not this result.
    if unselectedRecovery||executed!=0||call.SelectedIndex<1||item.RC==nil||*item.RC!=0||stampErr!=nil||call.NativeStartedAt==nil{continue}
    skips:=0
    for _,d:=range report.LocalHistorySkipped{
     if d.Name==name&&d.SHA256==call.PackageSHA256&&d.IgnorePath==item.IgnorePath{skips++}
    }
    if skips!=1||!s.agentVerifyDuplicateIgnore(call,item.IgnorePath){continue}
    count++
    if count!=1{break}
    evidence:=map[string]any{"status":"SKIPPED_DUPLICATE_LOCAL","name":name,"run_id":report.RunID,
     "source":"native_patch_history","diagnosis_kind":"duplicate_local_history","patch_executed":false,
     "project_unchanged":true,"mutation_state":"UNCHANGED","automatic_retry":false,
     "failure_reason":"Native duplicate filtering skipped this invocation. No new command or test executed. Do not reuse the earlier PASS as fresh evidence. If still required, propose a new separately approved command-only invocation."}
    b,fit:=agentBoundPatchFeedback(evidence);if !fit{return "","","",false}
    accepted=match{status:"error",result:string(b),run:report.RunID,finished:finished}
    continue
   }
   if !packageVerified {continue}
   if item.PatchResult.SHA256!=""&&item.PatchResult.SHA256!=call.PackageSHA256{continue}
   if executed==0 && status!="PREFLIGHT_FAIL" {continue}
   if call.SelectedIndex<1 && status!="PREFLIGHT_FAIL" && !unselectedRecovery {continue}
   if manualRecovery && (status!="PASS" || item.RC==nil || *item.RC!=0) {continue}
   if unconfirmedSelection && (item.RC==nil || (status=="PASS" && *item.RC!=0) ||
     (status!="PASS" && *item.RC==0)) {continue}
   if status!="PASS" && status!="FAIL" && status!="INCOMPLETE" && status!="PREFLIGHT_FAIL" { continue }
   if executed==0 && (item.RC==nil || *item.RC!=2) {continue}
   count++
   if count!=1{break}
   diag:=item.DiagnosisKind
   if diag=="" {diag=item.Diagnosis.Kind}
   reason:=item.FailureReason
   if reason=="" {reason=item.Diagnosis.Message}
   evidence:=map[string]any{
    "status":status,"name":name,"run_id":report.RunID,
    "source":"native_patch_history","item_index":call.SelectedIndex,
    "diagnosis_kind":scrubAIContext(diag,128),
    "failure_reason":scrubAIContext(reason,400),
    "stdout_tail":agentPatchLogExcerpt(item.OutputTail,1400),
     "test_verification":"Patch PASS / rc=0 does not establish that nested tests passed; inspect stdout_tail for exit codes and warnings.",
    "project_unchanged":status=="PREFLIGHT_FAIL",
    "mutation_state":"UNKNOWN",
    "failure_evidence":"native_history_excerpt",
    "automatic_retry":false,
   }
   if manualRecovery {
    evidence["source"]="native_patch_history_manual"
    evidence["manual_execution"]=true
    evidence["agent_auto_selection_refused"]=true
    evidence["receipt_verified"]="approved_package_sha256_and_project_identity"
    evidence["automatic_retry"]=false
   }
   if unconfirmedSelection {
    evidence["source"]="native_patch_history_unconfirmed_selection"
    evidence["agent_selection_unconfirmed"]=true
    evidence["receipt_verified"]="approved_package_sha256_and_project_identity"
   }
   if item.RC!=nil { evidence["rc"]=*item.RC }
   var proof *ucePostState
   if status=="PASS" && executed==1 && item.RC!=nil && *item.RC==0 {
    proof=s.agentAttachUCEPostState(evidence,item.PatchResult,call,identity)
   }
   if status=="PREFLIGHT_FAIL" { evidence["mutation_state"]="UNCHANGED" }
   b,fit:=agentBoundPatchFeedback(evidence)
   if !fit { return "","","",false }
   accepted=match{status:"error",result:string(b),run:report.RunID,finished:finished,proof:proof}
   if status=="PASS" {accepted.status="done"}
  }
  if count==1{matches=append(matches,accepted)}
 }
 if len(matches)==0{return "","","",false}
 if len(matches)==1{a:=matches[0];if len(fullProof)==1&&fullProof[0]!=nil{*fullProof[0]=a.proof};return a.status,a.result,a.run,true}
 if !latest||unselectedRecovery{return "","","",false}
 // Missing/equal timestamps remain ambiguous: never infer chronology from
 // directory ordering or filename and never execute a package here.
 newest:=-1
 for i,a:=range matches {
  if a.finished.IsZero(){return "","","",false}
  if newest<0 || a.finished.After(matches[newest].finished){newest=i}
 }
 for i,a:=range matches {
  if i!=newest && a.finished.Equal(matches[newest].finished){return "","","",false}
 }
 a:=matches[newest]
 if len(fullProof)==1&&fullProof[0]!=nil{*fullProof[0]=a.proof}
 return a.status,a.result,a.run,true
}


// Only native-generated ignore names are accepted; History must separately
// establish the exact selected non-executed duplicate.
func (s *Server) agentVerifyDuplicateIgnore(call agentchat.ToolCallRecord,rel string)bool{
 name:=filepath.Base(call.QueuePath)
 base:=filepath.Base(rel)
 if name=="."||name==""||call.QueuePath!="patchs/"+name||rel!="patchs/ignore/"+base||
  !strings.HasSuffix(base,"-"+name)||call.PackageSize<=0||call.PackageSize>2<<20||len(call.PackageSHA256)!=64{return false}
 prefix:=strings.TrimSuffix(base,"-"+name)
 if len(prefix)<10{return false}
 if _,e:=time.Parse("2006-01-02",prefix[:10]);e!=nil{return false}
 if len(prefix)>10{
  if prefix[10]!='-'||len(prefix)==11{return false}
  for _,r:=range prefix[11:]{if r<'0'||r>'9'{return false}}
 }
 root:=s.Workspace
 for _,dir:=range []string{"patchs","ignore"}{
  root=filepath.Join(root,dir);fi,e:=os.Lstat(root)
  if e!=nil||!fi.IsDir()||fi.Mode()&os.ModeSymlink!=0{return false}
 }
 p:=filepath.Join(root,base)
 fi,e:=os.Lstat(p);if e!=nil||!fi.Mode().IsRegular()||fi.Size()!=call.PackageSize{return false}
 raw,e:=os.ReadFile(p);if e!=nil||int64(len(raw))!=call.PackageSize{return false}
 sum:=sha256.Sum256(raw);return hex.EncodeToString(sum[:])==call.PackageSHA256
}

func agentDuplicateSkipResult(raw string)bool{
 var v struct{Status string `json:"status"`}
 return json.Unmarshal([]byte(raw),&v)==nil&&v.Status=="SKIPPED_DUPLICATE_LOCAL"
}
