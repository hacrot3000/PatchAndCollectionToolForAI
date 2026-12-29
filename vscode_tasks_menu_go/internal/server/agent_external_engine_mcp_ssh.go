package server

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// ExternalSSHReviewPolicy is the trusted owner-review store boundary. Begin
// must consume an authenticated, one-shot approval and durably commit the
// existing commandrequest Ledger.Begin transition for this exact native
// session, primary run, operation, script and profile. No approval may be
// created by the MCP request itself. Check must validate that same consumed
// approval and the live target/credential grant immediately before dispatch.
// Finish must durably record the real CER receipt. A true settled result
// requires independent evidence of no outstanding remote work; SSH exit
// alone is not proof of detached process completion. Result authorization
// is separate from command authorization, matching Native CER semantics.
type ExternalSSHReviewPolicy interface{
 BeginApprovedSSH(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding)(commandrequest.Entry,error)
 CheckApprovedSSH(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding,commandrequest.Entry)error
 FinishApprovedSSH(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding,commandrequest.Entry,commandrequest.ExecutionReceipt)(bool,error)
 AuthorizeSSHResult(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding)error
}
type ExternalSSHReviewBinding struct{
 OperationID,ApprovalDigest string
 Scope commandrequest.Scope
 Block commandrequest.Block
}

// ExternalMCPExecutionBackend composes the read backend with the existing
// CER SSH executor, not another shell or terminal service. Missing trusted
// approval store disables execution. The bridge's durable effect admission
// must surround the entire call; this backend must not be exposed as HTTP.
type ExternalMCPExecutionBackend struct{
 Reads *ExternalMCPReadBackend
 SSH ExternalSSHReviewPolicy
 Tasks *ExternalMCPTaskExecutor
 Files *ExternalMCPFileExecutor
 DatabaseWrites *ExternalMCPDatabaseExecutor
 Collector *ExternalMCPCollector
}
var _ agentengine.MCPExecutor=(*ExternalMCPExecutionBackend)(nil)

func externalMCPSSHArguments(raw []byte)(string,string,error){
 if len(raw)==0||len(raw)>96<<10{return "","",agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));token,e:=d.Token();if e!=nil||token!=json.Delim('{'){return "","",agentengine.ErrScope}
 values:=map[string]string{}
 for d.More(){
  token,e:=d.Token();key,ok:=token.(string);if e!=nil||!ok||(key!="profile_id"&&key!="command"){return "","",agentengine.ErrScope}
  if _,ok=values[key];ok{return "","",agentengine.ErrScope}
  var v string;if e=d.Decode(&v);e!=nil||v==""{return "","",agentengine.ErrScope};values[key]=v
 }
 token,e=d.Token();if e!=nil||token!=json.Delim('}'){return "","",agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return "","",agentengine.ErrScope}
 id,script:=values["profile_id"],values["command"]
 if id==""||len(id)>128||strings.TrimSpace(id)!=id||script==""||len(script)>16384||strings.ContainsRune(script,0){return "","",agentengine.ErrScope}
 return id,script,nil
}
func externalSSHBlock(op,id,script string)(commandrequest.Block,error){
 if !validExternalEffectID(op)||len(script)>16384{return commandrequest.Block{},agentengine.ErrScope}
 // MCP v1 has a command field only. Use fixed, displayed defaults and bind
 // them to the exact CER review digest. Never interpolate into SSH argv.
 block:=commandrequest.Block{ID:op,Title:"OpenCode SSH command",Target:commandrequest.Target{Type:"ssh",ProfileID:id},Shell:"sh",Script:script,StopOnError:true,TimeoutSeconds:30,Capture:commandrequest.Capture{Mode:"tail",Lines:100}}
 if e:=block.Validate();e!=nil{return commandrequest.Block{},agentengine.ErrScope}
 return block,nil
}
func(b *ExternalMCPExecutionBackend) resolveSSH(ctx context.Context,ref agentengine.SessionRef,op string,block commandrequest.Block)(ExternalSSHReviewBinding,error){
 var none ExternalSSHReviewBinding
 if b==nil||b.Reads==nil||ctx==nil||ctx.Err()!=nil||block.Target.Type!="ssh"||block.ID!=op||!validExternalEffectID(op){return none,agentengine.ErrDisabled}
 if e:=b.Reads.validate(ctx,ref,"ssh_execute");e!=nil{return none,e}
 if e:=b.Reads.Policy.AuthorizeCatalog(ctx,ref,"ssh_execute",block.Target.ProfileID);e!=nil{return none,e}
 root:=ref.Scope.WorkspaceRoot
 generation,e:=commandRequestWorkspaceGeneration(root,ref.Scope.NativeUUID);if e!=nil{return none,agentengine.ErrScope}
 base:=commandrequest.Scope{Owner:ref.Scope.OwnerID,ProjectID:ref.Scope.NativeUUID,Workspace:root,Generation:generation,SessionID:ref.ConversationID,CallID:op}
 target:=b.Reads.Server.commandRequestResolve(base,block)
 if !target.Available||target.Profile.ID!=block.Target.ProfileID||target.Scope.SharedProjectID!=""{return none,agentengine.ErrScope}
 digest,e:=commandrequest.ApprovalDigest(target.Scope,block);if e!=nil{return none,e}
 return ExternalSSHReviewBinding{OperationID:op,ApprovalDigest:digest,Scope:target.Scope,Block:block},nil
}
func validateExternalSSHEntry(binding ExternalSSHReviewBinding,e commandrequest.Entry)error{
 digest,err:=commandrequest.ApprovalDigest(binding.Scope,binding.Block)
 if err!=nil||digest!=binding.ApprovalDigest||e.Scope!=binding.Scope||e.Block!=binding.Block||
  e.Original!=binding.Block||e.Status!=commandrequest.Running||e.ApprovalDigest!=digest||
  e.StartedAt.IsZero()||!e.EndedAt.IsZero()||e.ExitCode!=nil{return agentengine.ErrScope}
 return nil
}
func(b *ExternalMCPExecutionBackend) Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 if b==nil||b.Reads==nil{return rejected,agentengine.ErrDisabled}
 if req.Tool=="collect_specialized"{if b.Collector==nil{return rejected,agentengine.ErrUnsupported};return b.Collector.Execute(ctx,ref,req)}
 if req.Tool=="database_execute"{if b.DatabaseWrites==nil{return rejected,agentengine.ErrUnsupported};return b.DatabaseWrites.Execute(ctx,ref,req)}
 if req.Tool=="ssh_read_file"||req.Tool=="ssh_transfer"{if b.Files==nil{return rejected,agentengine.ErrUnsupported};return b.Files.Execute(ctx,ref,req)}
 if req.Tool=="run_task"{if b.Tasks==nil{return rejected,agentengine.ErrUnsupported};return b.Tasks.Execute(ctx,ref,req)}
 if req.Tool!="ssh_execute"{return b.Reads.Execute(ctx,ref,req)}
 if b.SSH==nil{return rejected,agentengine.ErrUnsupported}
 id,script,e:=externalMCPSSHArguments(req.Arguments);if e!=nil{return rejected,e}
 block,e:=externalSSHBlock(req.OperationID,id,script);if e!=nil{return rejected,e}
 binding,e:=b.resolveSSH(ctx,ref,req.OperationID,block);if e!=nil{return rejected,e}
 // No new Native conversation, no direct execution of an unreviewed block.
 // The policy must return the already committed existing CER running entry.
 entry,e:=b.SSH.BeginApprovedSSH(ctx,ref,binding);if e!=nil{return rejected,e}
 unknown:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Unknown}
 if e=validateExternalSSHEntry(binding,entry);e!=nil{return unknown,operation.ErrUnknown}
 live:=func()(commandrequest.Scope,error){
  fresh,e:=b.resolveSSH(ctx,ref,req.OperationID,block)
  if e!=nil||fresh!=binding{return commandrequest.Scope{},agentengine.ErrScope}
  if e=b.SSH.CheckApprovedSSH(ctx,ref,binding,entry);e!=nil{return commandrequest.Scope{},e}
  // Existing commandRequestRunApproved re-resolves the saved profile and
  // uses the existing askpass secret broker and strict host-key policy.
  // Return base scope without target label; resolver will restore it.
  return fresh.Scope,nil
 }
 if _,e=live();e!=nil{
  receipt:=commandrequest.ExecutionReceipt{Status:commandrequest.NotStarted,EndedAt:time.Now().UTC(),Diagnostic:"prelaunch_refused"}
  receipt.Console,_=receipt.Archive.Project(block.Capture)
  settled,finishErr:=b.SSH.FinishApprovedSSH(ctx,ref,binding,entry,receipt)
  if finishErr!=nil||!settled{return unknown,operation.ErrUnknown}
  return rejected,agentengine.ErrScope
 }
 receipt:=b.Reads.Server.commandRequestRunApproved(ctx,entry,live)
 // Record all outcomes including unknown; remote exit 255/cancel cannot
 // authorize another command or primary lease release.
 settled,e:=b.SSH.FinishApprovedSSH(ctx,ref,binding,entry,receipt)
 if e!=nil||!settled{return unknown,operation.ErrUnknown}
 if receipt.Status==commandrequest.NotStarted&&receipt.ExitCode==nil{return rejected,nil}
 if e=b.Reads.validate(ctx,ref,"ssh_execute");e!=nil{return unknown,operation.ErrUnknown}
 if e=b.SSH.AuthorizeSSHResult(ctx,ref,binding);e!=nil{return unknown,operation.ErrUnknown}
 return externalSSHResult(ctx,req.OperationID,block,receipt.Status,receipt.ExitCode,&receipt.Archive,&receipt.Console)
}

// Use the same bounded, inspected projection for live execution and trusted
// recovery of its already committed CER receipt. No private archive or scope
// metadata is returned.
func externalSSHResult(ctx context.Context,id string,block commandrequest.Block,status commandrequest.Status,exit *int,archive *commandrequest.ConsoleArchive,console *commandrequest.ConsoleResult)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if ctx==nil||ctx.Err()!=nil||archive==nil||console==nil||exit==nil||
  !(status==commandrequest.Success&&*exit==0||status==commandrequest.Failed&&*exit!=0){return unknown,operation.ErrUnknown}
 if e:=archive.Validate();e!=nil{return unknown,operation.ErrUnknown}
 projection,e:=archive.Project(block.Capture);if e!=nil||projection!=*console{return unknown,operation.ErrUnknown}
 result:=struct{Status commandrequest.Status `json:"status"`;ExitCode int `json:"exit_code"`;Console commandrequest.ConsoleResult `json:"capture"`}{status,*exit,projection}
 raw,e:=json.Marshal(result);if e!=nil||len(raw)>256<<10||inspectExternalJSON(ctx,raw)!=nil{return unknown,operation.ErrUnknown}
 return agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Accepted,Result:raw},nil
}
