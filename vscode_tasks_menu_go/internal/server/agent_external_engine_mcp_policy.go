package server

import (
 "context"
 "encoding/json"
 "strings"
 "strconv"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// ExternalMCPCapabilityGrant is provided by trusted host policy, never by
// a native prompt, tool argument or browser request. Every permitted tool
// has an explicit entry. For resource-bearing tools every resource ID must
// be listed exactly; an empty list is not an all-resources grant.
type ExternalMCPCapabilityGrant struct{
 Scope agentengine.Scope
 RuntimeID string
 RuntimeGeneration uint64
 Tools map[string][]string
}
type ExternalMCPGrantSource interface{
 CurrentMCPGrant(context.Context,agentengine.SessionRef)(ExternalMCPCapabilityGrant,error)
}
type ExternalMCPPolicy struct{
 Gate *ExternalRunGate
 Bindings *agentengine.BindingStore
 Source ExternalMCPGrantSource
 GrantPin string
 SSHSettlement bool
 AttachmentReads bool
 TaskExecution bool
 FileReads,FileTransfers bool
 DatabaseWrites bool
 TaskReceipts bool
}
var _ mcpbridge.Policy=(*ExternalMCPPolicy)(nil)
var _ ExternalCatalogPolicy=(*ExternalMCPPolicy)(nil)

func externalMCPImplementedTool(name string,ssh bool)bool{
 switch name{
 case "project_info","list_tasks","list_ssh_profiles","list_database_profiles","task_status","task_logs","database_query","list_attachments","read_attachment","run_task","ssh_read_file","ssh_transfer","database_execute","collect_specialized":return true
 case "ssh_execute":return ssh
 default:return false
 }
}
func externalMCPGrantPin(g ExternalMCPCapabilityGrant,ssh bool)(string,error){
 if g.Scope.Validate()!=nil||g.Scope.OwnerID!="local"||g.RuntimeID==""||g.RuntimeGeneration==0||len(g.Tools)==0||len(g.Tools)>16{return "",agentengine.ErrScope}
 for name,ids:=range g.Tools{
  if !externalMCPImplementedTool(name,ssh)||len(ids)>512{return "",agentengine.ErrScope}
  if name=="project_info"{if len(ids)!=0{return "",agentengine.ErrScope}}else if len(ids)==0{return "",agentengine.ErrScope}
  seen:=map[string]bool{}
  for _,id:=range ids{
   if id==""||len(id)>256||strings.TrimSpace(id)!=id||strings.ContainsAny(id,"*?[]/\\\x00\r\n")||seen[id]{return "",agentengine.ErrScope}
   if (name=="list_attachments"||name=="read_attachment")&&!validExternalAttachmentID(id){return "",agentengine.ErrScope}
   if name=="collect_specialized"{prefix:=externalTaskReceiptCollector+":";if !strings.HasPrefix(id,prefix)||!externalCollectorRunID.MatchString(strings.TrimPrefix(id,prefix)){return "",agentengine.ErrScope}}
   if name=="run_task"{raw,_:=json.Marshal(map[string]string{"task_id":id});if _,e:=externalMCPTaskID(raw);e!=nil{return "",e}}
   seen[id]=true
  }
 }
 return operation.Digest(g)
}
func externalMCPResourceAllowed(g ExternalMCPCapabilityGrant,tool,resource string)bool{
 ids,ok:=g.Tools[tool];if !ok{return false}
 if resource==""{return true}
 for _,id:=range ids{if id==resource{return true}}
 return false
}
func(p *ExternalMCPPolicy) grant(ctx context.Context,ref agentengine.SessionRef,requireCaller bool)(ExternalMCPCapabilityGrant,string,error){
 var none ExternalMCPCapabilityGrant
 if p==nil||p.Gate==nil||p.Bindings==nil||p.Source==nil||ctx==nil||ctx.Err()!=nil||!validAttemptHex(p.GrantPin,32)||ref.Engine!=agentengine.OpenCodeEngine||ref.Validate(ref.Scope,ref.Engine)!=nil{return none,"",agentengine.ErrScope}
 if e:=p.Gate.auth.Authorize(ctx,ref.Scope,agentengine.ActionMCP,ref.ConversationID);e!=nil{return none,"",e}
 binding,e:=p.Bindings.Get(ref.Scope,ref.ConversationID);if e!=nil||binding.Ref!=ref{return none,"",agentengine.ErrScope}
 proof,present:=mcpbridge.VerifiedCallerFromContext(ctx)
 if requireCaller&&!present{return none,"",agentengine.ErrScope}
 g,e:=p.Source.CurrentMCPGrant(ctx,ref);if e!=nil{return none,"",e}
 pin,e:=externalMCPGrantPin(g,p.SSHSettlement)
 if e!=nil||pin!=p.GrantPin||g.Scope!=ref.Scope||g.RuntimeID!=ref.RuntimeID||g.RuntimeGeneration!=ref.RuntimeGeneration{return none,"",agentengine.ErrScope}
 for _,tool:=range []string{"list_attachments","read_attachment"}{if _,ok:=g.Tools[tool];ok&&!p.AttachmentReads{return none,"",agentengine.ErrDisabled}}
 if _,ok:=g.Tools["collect_specialized"];ok&&!p.TaskReceipts{return none,"",agentengine.ErrDisabled}
 if _,ok:=g.Tools["database_execute"];ok&&!p.DatabaseWrites{return none,"",agentengine.ErrDisabled}
 if _,ok:=g.Tools["run_task"];ok&&!p.TaskExecution{return none,"",agentengine.ErrDisabled}
 if _,ok:=g.Tools["ssh_read_file"];ok&&!p.FileReads{return none,"",agentengine.ErrDisabled}
 if _,ok:=g.Tools["ssh_transfer"];ok&&!p.FileTransfers{return none,"",agentengine.ErrDisabled}
 gate:=p.Gate;gate.mu.Lock();defer gate.mu.Unlock()
 if gate.closed||gate.poisoned{return none,"",operation.ErrStorage}
 if present{
  if proof.Ref!=ref||gate.verifyMCPCallerLocked(proof)!=nil{return none,"",agentengine.ErrScope}
  return g,proof.RunKey,nil
 }
 // Only internal resolver calls (including the authenticated browser
 // review controller) may take this path. All model-facing Policy methods
 // require the verified proof installed by the private listener.
 key:=""
 for id,record:=range gate.records{
  if record.Ref!=ref||record.Settled{continue}
  hold:=gate.holds[id]
  if key!=""||hold==nil||hold.settling||hold.inflight||record.Receipt.Certainty!=agentengine.Accepted{return none,"",agentengine.ErrScope}
  key=id
 }
 if key==""{return none,"",agentengine.ErrScope}
 return g,key,nil
}
func(p *ExternalMCPPolicy)Allowed(ctx context.Context,ref agentengine.SessionRef,tool string)bool{
 g,_,e:=p.grant(ctx,ref,true);return e==nil&&(tool=="operation_status"||externalMCPResourceAllowed(g,tool,""))
}
func(p *ExternalMCPPolicy)AuthorizeCatalog(ctx context.Context,ref agentengine.SessionRef,tool,resource string)error{
 g,_,e:=p.grant(ctx,ref,false);if e!=nil{return e}
 if !externalMCPResourceAllowed(g,tool,resource){return agentengine.ErrScope};return nil
}
func externalMCPPolicyResource(req agentengine.MCPRequest)(string,error){
 if !validExternalEffectID(req.OperationID){return "",agentengine.ErrScope}
 switch req.Tool{
 case "project_info","list_tasks","list_ssh_profiles","list_database_profiles","list_attachments":
  if strings.TrimSpace(string(req.Arguments))!="{}"{return "",agentengine.ErrScope};return "",nil
 case "task_status","task_logs":return externalMCPTaskResource(req.Arguments)
 case "read_attachment":return externalMCPAttachmentID(req.Arguments)
 case "run_task":id,e:=externalMCPTaskID(req.Arguments);if e!=nil{return "",e};return strconv.Itoa(id),nil
 case "collect_specialized":id,_,e:=externalCollectorArguments(req.Arguments);return id,e
 case "database_query":id,_,e:=externalMCPDatabaseArguments(req.Arguments);return id,e
 case "database_execute":write,e:=parseExternalDBMutation(req.Arguments);return write.ProfileID,e
 case "ssh_execute":id,_,e:=externalMCPSSHArguments(req.Arguments);return id,e
 case "ssh_read_file","ssh_transfer":args,e:=parseExternalMCPFileArgs(req.Tool,req.Arguments);return args.ProfileID,e
 default:return "",agentengine.ErrUnsupported
 }
}
func(p *ExternalMCPPolicy)Authorize(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)error{
 g,_,e:=p.grant(ctx,ref,true);if e!=nil{return e}
 id,e:=externalMCPPolicyResource(req);if e!=nil{return e}
 if !externalMCPResourceAllowed(g,req.Tool,id)||inspectExternalJSON(ctx,req.Arguments)!=nil{return agentengine.ErrScope};return nil
}
func(p *ExternalMCPPolicy)AuthorizeReceipt(ctx context.Context,ref agentengine.SessionRef,tool,id string)error{
 g,key,e:=p.grant(ctx,ref,true);if e!=nil{return e}
 if !externalMCPResourceAllowed(g,tool,"")||id==""||len(id)>128{return agentengine.ErrScope}
 // Same derivation as the MCP bridge; receipt lookup is restricted to
 // the signed current primary reservation and unchanged grant pin.
 digest,e:=operation.Digest(struct{Ref agentengine.SessionRef;ID string}{ref,id});if e!=nil{return e}
 gate:=p.Gate;gate.mu.Lock();defer gate.mu.Unlock()
 proof,ok:=mcpbridge.VerifiedCallerFromContext(ctx);if !ok||gate.verifyMCPCallerLocked(proof)!=nil{return agentengine.ErrScope}
 effect,ok:=gate.effects["tdmcp_"+digest]
 if !ok||effect.RunKey!=key||effect.Tool!=tool{return agentengine.ErrScope}
 return nil
}
func(p *ExternalMCPPolicy)ProjectResult(ctx context.Context,ref agentengine.SessionRef,tool string,raw []byte)([]byte,error){
 if !p.Allowed(ctx,ref,tool)||len(raw)==0||len(raw)>256<<10||!json.Valid(raw)||inspectExternalJSON(ctx,raw)!=nil{return nil,agentengine.ErrScope}
 return append([]byte(nil),raw...),nil
}

func(p *ExternalMCPPolicy) AttachmentIDs(ctx context.Context,ref agentengine.SessionRef)([]string,error){
 g,_,e:=p.grant(ctx,ref,true);if e!=nil{return nil,e}
 ids,ok:=g.Tools["list_attachments"];if !ok||!p.AttachmentReads{return nil,agentengine.ErrScope}
 return append([]string(nil),ids...),nil
}
