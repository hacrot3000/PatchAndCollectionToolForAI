package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "strconv"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

// ExternalTaskLaunchPlan pins the actual existing TaskDeck workflow compiler
// output for an explicit owner review. It is private host data; Env and
// command parameters must never be serialized to the model by a generic
// result projection. It is not a grant or a launch receipt.
type ExternalTaskLaunchPlan struct {
 Ref agentengine.SessionRef
 OperationID,CatalogSHA256,ExecutionPin string
 Spec tasks.Execution
}
func externalMCPTaskID(raw []byte)(int,error){
 if len(raw)==0||len(raw)>1024{return 0,agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));token,e:=d.Token();if e!=nil||token!=json.Delim('{'){return 0,agentengine.ErrScope}
 token,e=d.Token();if e!=nil||token!="task_id"{return 0,agentengine.ErrScope}
 var id string;if d.Decode(&id)!=nil||d.More(){return 0,agentengine.ErrScope}
 token,e=d.Token();if e!=nil||token!=json.Delim('}'){return 0,agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return 0,agentengine.ErrScope}
 n,e:=strconv.ParseInt(id,10,31);if e!=nil||n<1||strconv.FormatInt(n,10)!=id{return 0,agentengine.ErrScope};return int(n),nil
}

// Resolve only the primary workspace catalog read through the same pinned
// file handle as list_tasks. Never reinterpret an attached-root ID, an
// AI-supplied command, editor context, environment override or secret.
// The initial plan deliberately supports only a single self-contained
// task; other workflow/approval policies need explicit native admission.
func externalTaskPlanFromCatalog(ref agentengine.SessionRef,op string,id int,raw []byte)(ExternalTaskLaunchPlan,error){
 var none ExternalTaskLaunchPlan
 if ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||ref.ConversationID==""||!validExternalEffectID(op)||id<1||len(raw)>externalMCPCatalogBytes{return none,agentengine.ErrScope}
 items,e:=tasks.Parse(raw,"tasks.json");if e!=nil{return none,agentengine.ErrScope}
 var selected tasks.Task;count:=0
 for _,item:=range items{if item.ID==id{selected=item;count++}}
 if count!=1||selected.Label==""||len(selected.Inputs)!=0||len(selected.SecretEnv)!=0||selected.Options["env"]!=nil||selected.Raw["taskdeckApproval"]!=nil{return none,agentengine.ErrScope}
 graph,e:=tasks.BuildWorkflowGraph(items,selected.Label)
 if e!=nil||len(graph.Nodes)!=1||graph.Nodes[0].ID!=id||len(graph.Nodes[0].DependsOn)!=0{return none,agentengine.ErrUnsupported}
 if node:=graph.Nodes[0];node.Policy.Retry!=0||node.Policy.TimeoutSeconds!=0||node.Policy.ContinueOnError||len(node.Policy.Outputs)!=0||node.Policy.Condition!=""&&node.Policy.Condition!="success"{return none,agentengine.ErrUnsupported}
 secrets,e:=taskWorkflowSecretRefs(items,selected.Label);if e!=nil||len(secrets)!=0{return none,agentengine.ErrScope}
 // No config/editor/env substitutions in this narrow initial task plan.
 // The existing compiler is still the source of command/argv/cwd semantics.
 definition,e:=json.Marshal(selected.Raw);if e!=nil{return none,e}
 for _,part:=range []string{"${env:","${config:","${input:","${file","${selectedText","${lineNumber","${command:","${output:"}{if bytes.Contains(definition,[]byte(part)){return none,agentengine.ErrUnsupported}}
 spec,e:=tasks.ResolveWorkflowExecutionWithContext(items,selected.Label,ref.Scope.WorkspaceRoot,nil,tasks.VariableContext{})
 if e!=nil||spec.TaskID!=id||spec.Command==""||len(spec.Preview)>8192||spec.TargetType!=""&&spec.TargetType!="local"||spec.TargetProfileID!=""||spec.ProtocolEvents||spec.ProtocolCommands{return none,agentengine.ErrScope}
 real,e:=filepath.EvalSymlinks(spec.Cwd);if e!=nil||real!=spec.Cwd||!pathWithin(ref.Scope.WorkspaceRoot,real){return none,agentengine.ErrScope}
 spec.SessionKind=tasks.SessionKindTask
 // Explicit overrides were rejected above. Do not retain or fingerprint
 // inherited TaskDeck secrets: the contained launcher uses its own fixed
 // minimal environment, disclosed in the owner review.
 spec.Env=nil
 envPolicy:="contained-task-minimal-v1"
 sum:=sha256.Sum256(raw)
 catalogPin:=hex.EncodeToString(sum[:])
 pin,e:=operation.Digest(struct{Ref agentengine.SessionRef;Operation,Catalog string;Spec tasks.Execution;EnvPolicy string;Target,Profile,Kind,Owner,Project,Root string;Events,Commands bool}{ref,op,catalogPin,spec,envPolicy,spec.TargetType,spec.TargetProfileID,spec.SessionKind,spec.OwnerUserID,spec.ProjectID,spec.WorkspaceRootID,spec.ProtocolEvents,spec.ProtocolCommands})
 if e!=nil{return none,e}
 return ExternalTaskLaunchPlan{Ref:ref,OperationID:op,CatalogSHA256:catalogPin,ExecutionPin:pin,Spec:spec},nil
}
func(b *ExternalMCPReadBackend) prepareTaskLaunch(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalTaskLaunchPlan,error){
 var none ExternalTaskLaunchPlan
 if req.Tool!="run_task"{return none,agentengine.ErrUnsupported}
 id,e:=externalMCPTaskID(req.Arguments);if e!=nil{return none,e}
 if e=b.validate(ctx,ref,req.Tool);e!=nil{return none,e}
 if e=b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,strconv.Itoa(id));e!=nil{return none,e}
 path:=filepath.Join(ref.Scope.WorkspaceRoot,".vscode","tasks.json")
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Size()>externalMCPCatalogBytes{return none,agentengine.ErrScope}
 pinned,e:=openProjectPinnedFile(ref.Scope.WorkspaceRoot,path);if e!=nil{return none,agentengine.ErrScope};defer pinned.close()
 raw,opened,e:=pinned.readCurrent(externalMCPCatalogBytes);if e!=nil||!os.SameFile(st,opened){return none,agentengine.ErrScope}
 plan,e:=externalTaskPlanFromCatalog(ref,req.OperationID,id,raw);if e!=nil{return none,e}
 if e=b.validate(ctx,ref,req.Tool);e!=nil{return none,e}
 if e=b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,strconv.Itoa(id));e!=nil{return none,e}
 return plan,nil
}

// Match the exact newly compiled plan against the reviewed plan before
// any future launch. This is necessary but NOT sufficient: an isolated
// Task session service and durable launch/settlement receipt are required.
func matchExternalTaskPlan(reviewed,current ExternalTaskLaunchPlan)error{
 if reviewed.Ref!=current.Ref||reviewed.OperationID!=current.OperationID||reviewed.CatalogSHA256!=current.CatalogSHA256||reviewed.ExecutionPin!=current.ExecutionPin||!validAttemptHex(current.ExecutionPin,32){return agentengine.ErrConflict}
 return nil
}
