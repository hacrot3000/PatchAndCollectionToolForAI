package server

import (
 "context"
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
}
var _ agentengine.MCPExecutor=(*ExternalMCPReadBackend)(nil)

func(b *ExternalMCPReadBackend) validate(ctx context.Context,ref agentengine.SessionRef,tool string)error{
 if b==nil||b.Server==nil||b.Authz==nil||b.Policy==nil||b.Bindings==nil||ctx==nil||ctx.Err()!=nil{return agentengine.ErrDisabled}
 s:=b.Server;scope:=ref.Scope
 if s.Config.SharedServerEnabled||s.Config.Restricted!=nil||ref.Engine!=agentengine.OpenCodeEngine||ref.ConversationID==""||ref.Validate(scope,ref.Engine)!=nil||scope.OwnerID!="local"{return agentengine.ErrScope}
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
 // These four tools have no input fields; never accept a workspace, profile
 // path, alternate owner or arbitrary backend route from the caller.
 if !externalMCPOperationID.MatchString(req.OperationID)||strings.TrimSpace(string(req.Arguments))!="{}"{return rejected,agentengine.ErrScope}
 switch req.Tool{case "project_info","list_tasks","list_ssh_profiles","list_database_profiles":default:return rejected,agentengine.ErrUnsupported}
 if e:=b.validate(ctx,ref,req.Tool);e!=nil{return rejected,e}
 scope:=ref.Scope;s:=b.Server
 var value any
 switch req.Tool{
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
 if e:=b.validate(ctx,ref,req.Tool);e!=nil{return rejected,e};raw,e:=json.Marshal(value);if e!=nil||len(raw)>256<<10{return rejected,agentengine.ErrScope}
 return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Accepted,Result:raw},nil
}
