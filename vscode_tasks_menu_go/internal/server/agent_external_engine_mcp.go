package server

import (
 "context"
 "bytes"
 "io"
 "unicode/utf8"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/tasks"
 "bletonfc/vscode_tasks_menu/internal/session"
)

const externalMCPCatalogLimit=512
const externalMCPCatalogBytes=2<<20
var externalMCPOperationID=regexp.MustCompile(`^tdmcp_[0-9a-f]{64}$`)

// ExternalCatalogPolicy is a trusted host authorization port. The policy must
// check live workspace/lease, runtime and credential generations, the actual
// caller session, project membership and the requested resource. A blank
// resource denotes authorization for the catalog itself. This backend is
// deliberately restricted to the local primary workspace until shared-mode
// policy and OS isolation are verified.
type ExternalCatalogPolicy interface {
 AuthorizeCatalog(context.Context,agentengine.SessionRef,string,string)error
}

type ExternalMCPReadBackend struct {
 Server *Server
 Authz agentengine.Authz
 Policy ExternalCatalogPolicy
 Bindings *agentengine.BindingStore
 DatabaseReads ExternalDatabaseReadPolicy
 AttachmentReads ExternalMCPAttachmentReader
}
var _ agentengine.MCPExecutor=(*ExternalMCPReadBackend)(nil)

func(b *ExternalMCPReadBackend) validate(ctx context.Context,ref agentengine.SessionRef,tool string)error{
 if b==nil||b.Server==nil||b.Authz==nil||b.Policy==nil||b.Bindings==nil||ctx==nil||ctx.Err()!=nil{return agentengine.ErrDisabled}
 s:=b.Server;scope:=ref.Scope
 if s.Config.SharedServerEnabled||s.Config.RemoteAccessEnabled||s.Config.Restricted!=nil||ref.Engine!=agentengine.OpenCodeEngine||ref.ConversationID==""||ref.Validate(scope,ref.Engine)!=nil||scope.OwnerID!="local"{return agentengine.ErrScope}
 root,e:=filepath.EvalSymlinks(s.agentOwnerWorkspace());if e!=nil||!filepath.IsAbs(root)||root!=scope.WorkspaceRoot{return agentengine.ErrScope}
 current,e:=filepath.EvalSymlinks(s.Workspace);if e!=nil||current!=root{return agentengine.ErrScope}
 identity,e:=patchtool.ReadProjectIdentity(root);if e!=nil||identity.ID!=scope.NativeUUID{return agentengine.ErrScope}
 project,e:=s.agentProviderProjectScope();if e!=nil||project!=scope.ProjectID{return agentengine.ErrScope}
 binding,e:=b.Bindings.Get(scope,ref.ConversationID);if e!=nil||binding.Ref!=ref{return agentengine.ErrScope}
 if e=b.Authz.Authorize(ctx,scope,agentengine.ActionMCP,ref.ConversationID);e!=nil{return e}
 return b.Policy.AuthorizeCatalog(ctx,ref,tool,"")
}
type externalCatalogItem struct{ID string `json:"id"`;Name string `json:"name"`;ReadOnly *bool `json:"read_only,omitempty"`}

func(b *ExternalMCPReadBackend) Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 if !externalMCPOperationID.MatchString(req.OperationID){return rejected,agentengine.ErrScope}
 var resource string
 var query string
 switch req.Tool{
 case "project_info","list_tasks","list_ssh_profiles","list_database_profiles":
  if strings.TrimSpace(string(req.Arguments))!="{}"{return rejected,agentengine.ErrScope}
 case "task_status","task_logs":
  var e error;resource,e=externalMCPTaskResource(req.Arguments);if e!=nil{return rejected,e}
 case "list_attachments":
  if strings.TrimSpace(string(req.Arguments))!="{}"||b.AttachmentReads==nil{return rejected,agentengine.ErrUnsupported}
 case "read_attachment":
  var e error;resource,e=externalMCPAttachmentID(req.Arguments);if e!=nil{return rejected,e}
  if b.AttachmentReads==nil{return rejected,agentengine.ErrUnsupported}
 case "database_query":
  var e error;resource,query,e=externalMCPDatabaseArguments(req.Arguments);if e!=nil{return rejected,e}
  if b.DatabaseReads==nil{return rejected,agentengine.ErrUnsupported}
 default:return rejected,agentengine.ErrUnsupported
 }
 if e:=b.validate(ctx,ref,req.Tool);e!=nil{return rejected,e}
 scope:=ref.Scope;s:=b.Server
 var value any
 switch req.Tool{
 case "list_attachments","read_attachment":
  result,e:=b.attachmentObservation(ctx,ref,req.Tool,resource);if e!=nil{return rejected,e};value=result
 case "database_query":
  // Unlike local metadata observation, the database service may be reached
  // before a transport error. Its typed receipt preserves that uncertainty.
  return b.executeDatabaseRead(ctx,ref,req,resource,query)
 case "task_status","task_logs":
  if e:=b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,resource);e!=nil{return rejected,e}
  result,e:=b.taskObservation(ctx,ref,req.Tool,resource);if e!=nil{return rejected,e};value=result
 case "project_info":
  identity,e:=patchtool.ReadProjectIdentity(scope.WorkspaceRoot);if e!=nil||identity.ID!=scope.NativeUUID||len(identity.Key)>256{return rejected,agentengine.ErrScope}
  value=map[string]string{"name":identity.Key,"engine":string(ref.Engine)}
 case "list_tasks":
  path:=filepath.Join(scope.WorkspaceRoot,".vscode","tasks.json")
  // Do not follow a workspace-controlled symlink. The host policy must also
  // protect the granted workspace root and exclude unsafe mounts/hardlinks.
  info,e:=os.Lstat(path);if errors.Is(e,os.ErrNotExist){value=map[string]any{"items":[]externalCatalogItem{},"truncated":false};break};if e!=nil||!info.Mode().IsRegular()||info.Size()>externalMCPCatalogBytes{return rejected,agentengine.ErrScope}
  pinned,e:=openProjectPinnedFile(scope.WorkspaceRoot,path);if e!=nil{return rejected,agentengine.ErrScope};raw,opened,e:=pinned.readCurrent(externalMCPCatalogBytes);pinned.close();if e!=nil||!os.SameFile(info,opened){return rejected,agentengine.ErrScope}
  catalog,e:=tasks.Parse(raw,"tasks.json");if e!=nil{return rejected,agentengine.ErrScope}
  items:=make([]externalCatalogItem,0);truncated:=false
  for _,item:=range catalog{if e=ctx.Err();e!=nil{return rejected,e};id:=strconv.Itoa(item.ID);if b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,id)!=nil{continue};if len(items)>=externalMCPCatalogLimit{truncated=true;break};if len(item.Label)>256{truncated=true;continue};items=append(items,externalCatalogItem{ID:id,Name:item.Label})}
  value=map[string]any{"items":items,"truncated":truncated}
 case "list_ssh_profiles":
  store,e:=s.sshProfileStore();if e!=nil{return rejected,agentengine.ErrScope};catalog,e:=store.Load();if e!=nil{return rejected,agentengine.ErrScope};items:=make([]externalCatalogItem,0);truncated:=false
  for _,item:=range catalog{if e=ctx.Err();e!=nil{return rejected,e};if b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,item.ID)!=nil{continue};if len(items)>=externalMCPCatalogLimit{truncated=true;break};if len(item.ID)>128||len(item.Name)>256{truncated=true;continue};items=append(items,externalCatalogItem{ID:item.ID,Name:item.Name})}
  value=map[string]any{"items":items,"truncated":truncated}
 case "list_database_profiles":
  store,e:=s.databaseProfileStore();if e!=nil{return rejected,agentengine.ErrScope};catalog,e:=store.Load();if e!=nil{return rejected,agentengine.ErrScope};items:=make([]externalCatalogItem,0);truncated:=false
  for _,item:=range catalog{if e=ctx.Err();e!=nil{return rejected,e};if b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,item.ID)!=nil{continue};if len(items)>=externalMCPCatalogLimit{truncated=true;break};if len(item.ID)>128||len(item.Name)>256{truncated=true;continue};ro:=item.ReadOnly;items=append(items,externalCatalogItem{ID:item.ID,Name:item.Name,ReadOnly:&ro})}
  value=map[string]any{"items":items,"truncated":truncated}
 }
 // Recheck the live grant before returning any result. The MCP bridge applies
 // its own redaction policy and rechecks receipt authorization on replay.
 if e:=b.validate(ctx,ref,req.Tool);e!=nil{return rejected,e}
 if resource!=""{if e:=b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,resource);e!=nil{return rejected,e}}
 raw,e:=json.Marshal(value);if e!=nil||len(raw)>256<<10{return rejected,agentengine.ErrScope}
 return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Accepted,Result:raw},nil
}

// The bridge already rejects unknown and duplicate keys. Revalidate the
// typed host boundary as well; never accept alternate scopes, paths or a
// free-form command as an observation argument.
func externalMCPTaskResource(raw []byte)(string,error){
 if len(raw)==0||len(raw)>1024{return "",agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));token,e:=d.Token();if e!=nil||token!=json.Delim('{')||!d.More(){return "",agentengine.ErrScope}
 key,e:=d.Token();if e!=nil||key!="run_id"{return "",agentengine.ErrScope}
 var id string;if e=d.Decode(&id);e!=nil||d.More(){return "",agentengine.ErrScope}
 end,e:=d.Token();if e!=nil||end!=json.Delim('}'){return "",agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return "",agentengine.ErrScope}
 if id==""||len(id)>256||strings.TrimSpace(id)!=id||strings.ContainsAny(id,"/\\\x00\r\n"){return "",agentengine.ErrScope}
 return id,nil
}
func externalTaskMetadataAllowed(ref agentengine.SessionRef,id string,m session.Metadata)bool{
 if m.ID!=id||m.Kind!=tasks.SessionKindTask||m.TaskID<1||m.OwnerUserID!=""||
  m.ProjectID!=""&&m.ProjectID!=ref.Scope.ProjectID||m.TargetType!=""&&m.TargetType!="local"||
  m.TargetProfileID!=""||!filepath.IsAbs(m.Cwd)||filepath.Clean(m.Cwd)!=m.Cwd{return false}
 real,e:=filepath.EvalSymlinks(m.Cwd);if e!=nil||real!=m.Cwd||!pathWithin(ref.Scope.WorkspaceRoot,real){return false}
 switch m.Status{case "running","exited","stopped":return true;default:return false}
}
type externalTaskObservation struct{
 ID string `json:"run_id"`
 TaskID int `json:"task_id"`
 Status string `json:"status"`
 ExitCode *int `json:"exit_code,omitempty"`
 Output *externalTaskOutput `json:"output,omitempty"`
}
type externalTaskOutput struct{
 Offset int64 `json:"offset"`
 Next int64 `json:"next"`
 Total int64 `json:"total"`
 Text string `json:"text"`
 Partial bool `json:"partial"`
}
func(b *ExternalMCPReadBackend) taskObservation(ctx context.Context,ref agentengine.SessionRef,tool,id string)(externalTaskObservation,error){
 var none externalTaskObservation
 s:=b.Server
 var m session.Metadata;var ok bool
 if s.Sessions!=nil{m,ok=s.Sessions.Metadata(id)}
 if !ok&&tool=="task_status"{
  // Existing private signed completion receipt, not user-writable Task
  // History or browser-submitted console text.
  var e error;m,e=s.verifiedNativeTaskRunReceipt(id,ref.Scope.NativeUUID,ref.Scope.OwnerID);ok=e==nil
 }
 if !ok||!externalTaskMetadataAllowed(ref,id,m){return none,agentengine.ErrScope}
 out:=externalTaskObservation{ID:id,TaskID:m.TaskID,Status:m.Status,ExitCode:m.ExitCode}
 if tool=="task_logs"{
  reader,ok:=s.Sessions.(session.OutputWindowReader);if !ok{return none,agentengine.ErrUnsupported}
  if m.OutputBytes<0||m.RetainedBytes<0||m.RetainedBytes>m.OutputBytes{return none,agentengine.ErrScope}
  offset:=m.OutputBytes-m.RetainedBytes
  if m.OutputBytes-offset>2048{offset=m.OutputBytes-2048}
  window,e:=reader.ReadOutputWindow(id,offset,2048);if e!=nil{return none,agentengine.ErrScope}
  if window.Offset!=offset||window.Next!=offset+int64(len(window.Data))||window.Total<window.Next||
   window.Total<m.OutputBytes||len(window.Data)>2048||!utf8.Valid(window.Data){return none,agentengine.ErrScope}
  latest,ok:=s.Sessions.Metadata(id)
  if !ok||!externalTaskMetadataAllowed(ref,id,latest)||latest.TaskID!=m.TaskID||
   latest.CommandSHA256!=m.CommandSHA256||latest.StartedAt!=m.StartedAt||latest.Cwd!=m.Cwd||
   latest.OutputBytes<window.Total{return none,agentengine.ErrScope}
  out.Status=latest.Status;out.ExitCode=latest.ExitCode
  out.Output=&externalTaskOutput{Offset:window.Offset,Next:window.Next,Total:window.Total,Text:string(window.Data),Partial:window.Offset!=0||window.Next!=window.Total}
 }
 // Do not expose command, host paths, profile details or unsanitized logs.
 // Reject-only keeps the native output evidence honest.
 raw,e:=json.Marshal(out);if e!=nil||inspectExternalJSON(ctx,raw)!=nil{return none,agentengine.ErrScope}
 return out,nil
}
