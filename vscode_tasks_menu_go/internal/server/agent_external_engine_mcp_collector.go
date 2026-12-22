package server

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "path/filepath"
 "regexp"
 "time"
 "fmt"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/session"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

// This specialized evidence collector reads only existing authenticated Task
// completion receipts. It neither executes a Task nor accepts a COLLECT
// request, arbitrary path, command, or browser-supplied success evidence.
const externalTaskReceiptCollector = "native_task_receipt"
var externalCollectorRunID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func externalCollectorArguments(raw []byte)(string,string,error){
 if len(raw)==0||len(raw)>1024{return "","",agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw))
 t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return "","",agentengine.ErrScope}
 values:=map[string]string{}
 for d.More(){
  t,e=d.Token();key,ok:=t.(string)
  if e!=nil||!ok||(key!="collector_id"&&key!="input_ref"){return "","",agentengine.ErrScope}
  if _,dup:=values[key];dup{return "","",agentengine.ErrScope}
  var v string;if e=d.Decode(&v);e!=nil{return "","",agentengine.ErrScope};values[key]=v
 }
 t,e=d.Token();if e!=nil||t!=json.Delim('}'){return "","",agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return "","",agentengine.ErrScope}
 run:=values["input_ref"]
 if values["collector_id"]!=externalTaskReceiptCollector||!externalCollectorRunID.MatchString(run){return "","",agentengine.ErrScope}
 return externalTaskReceiptCollector+":"+run,run,nil
}

type externalTaskReceiptEvidence struct{
 Collector string `json:"collector_id"`
 RunID string `json:"run_id"`
 TaskID int `json:"task_id"`
 CommandSHA256 string `json:"command_sha256"`
 StartedAt string `json:"started_at"`
 EndedAt string `json:"ended_at"`
 ExitCode int `json:"exit_code"`
 Status string `json:"status"`
 Source string `json:"source"`
}

func projectExternalTaskReceipt(ref agentengine.SessionRef,run string,m session.Metadata)(externalTaskReceiptEvidence,error){
 var none externalTaskReceiptEvidence
 // Keep the signed local receipt's own owner/project semantics. Do not
 // substitute the external engine catalog ID for the native project UUID.
 local:=m.OwnerUserID=="local"&&m.ProjectID==ref.Scope.NativeUUID
 legacy:=m.OwnerUserID==""&&m.ProjectID==""
 if ref.Scope.OwnerID!="local"||!(local||legacy)||m.ID!=run||!externalCollectorRunID.MatchString(run)||
 m.Kind!=tasks.SessionKindTask||m.TaskID<1||m.Status!="exited"||m.ExitCode==nil||*m.ExitCode!=0||
 m.TargetType!=""&&m.TargetType!="local"||m.TargetProfileID!=""||
 !validAttemptHex(m.CommandSHA256,32)||m.CommandPreview==""||
 !filepath.IsAbs(m.Cwd)||filepath.Clean(m.Cwd)!=m.Cwd{return none,agentengine.ErrScope}
 start,e:=time.Parse(time.RFC3339,m.StartedAt);end,e2:=time.Parse(time.RFC3339,m.EndedAt)
 if e!=nil||e2!=nil||end.Before(start){return none,agentengine.ErrScope}
 real,e:=filepath.EvalSymlinks(m.Cwd)
 if e!=nil||real!=m.Cwd||!pathWithin(ref.Scope.WorkspaceRoot,real){return none,agentengine.ErrScope}
 return externalTaskReceiptEvidence{
 Collector:externalTaskReceiptCollector,RunID:run,TaskID:m.TaskID,CommandSHA256:m.CommandSHA256,
 StartedAt:m.StartedAt,EndedAt:m.EndedAt,ExitCode:*m.ExitCode,Status:"exited",
 Source:"authenticated_native_task_receipt",
 },nil
}

type ExternalMCPCollector struct{
 Reads *ExternalMCPReadBackend
 Reviews *ExternalMCPReviewStore
}

func(x *ExternalMCPCollector)resolve(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(externalTaskReceiptEvidence,string,error){
 var none externalTaskReceiptEvidence
 if x==nil||x.Reads==nil||req.Tool!="collect_specialized"||!validExternalEffectID(req.OperationID){return none,"",agentengine.ErrScope}
 resource,run,e:=externalCollectorArguments(req.Arguments);if e!=nil{return none,"",e}
 if e=x.Reads.validate(ctx,ref,req.Tool);e!=nil{return none,"",e}
 if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,resource);e!=nil{return none,"",e}
 // No live-session/history fallback: only the existing MAC-authenticated
 // private receipt is evidence for this collector.
 m,e:=x.Reads.Server.verifiedNativeTaskRunReceipt(run,ref.Scope.NativeUUID,ref.Scope.OwnerID)
 if e!=nil{return none,"",agentengine.ErrScope}
 result,e:=projectExternalTaskReceipt(ref,run,m);if e!=nil{return none,"",e}
 raw,e:=json.Marshal(result);if e!=nil||inspectExternalJSON(ctx,raw)!=nil{return none,"",agentengine.ErrScope}
 if e=x.Reads.validate(ctx,ref,req.Tool);e!=nil{return none,"",e}
 if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,resource);e!=nil{return none,"",e}
 pin,e:=operation.Digest(struct{Resource string;Evidence externalTaskReceiptEvidence}{resource,result})
 return result,pin,e
}
func(x *ExternalMCPCollector)ReviewTarget(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPReviewTarget,error){
 result,pin,e:=x.resolve(ctx,ref,req);if e!=nil{return ExternalMCPReviewTarget{},e}
 return ExternalMCPReviewTarget{Label:fmt.Sprintf("Read signed Task %d completion receipt (%s) | command SHA-256 %s | exited 0; no command execution",result.TaskID,result.RunID,result.CommandSHA256),Fingerprint:pin},nil
}
func(x *ExternalMCPCollector)Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 if x==nil||x.Reviews==nil{return rejected,agentengine.ErrDisabled}
 result,pin,e:=x.resolve(ctx,ref,req);if e!=nil{return rejected,e}
 if x.Reviews.gate.authorizeEffect(ctx,ref)!=nil{return rejected,agentengine.ErrScope}
 g:=x.Reviews.gate;g.mu.Lock()
 review,e:=x.Reviews.consumedLocked(ctx,ref,req.OperationID,req.Tool,pin);g.mu.Unlock()
 if e!=nil||review.ExpiresAt<=time.Now().Unix(){return rejected,agentengine.ErrScope}
 raw,e:=json.Marshal(result);if e!=nil||inspectExternalJSON(ctx,raw)!=nil{return rejected,agentengine.ErrScope}
 if e=x.Reads.validate(ctx,ref,req.Tool);e!=nil{return rejected,e}
 resource,_,e:=externalCollectorArguments(req.Arguments);if e!=nil{return rejected,e}
 if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,resource);e!=nil{return rejected,e}
 return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Accepted,Result:raw},nil
}
