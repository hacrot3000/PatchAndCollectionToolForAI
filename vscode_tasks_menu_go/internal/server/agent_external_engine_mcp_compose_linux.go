//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "crypto/ed25519"
 "os"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// ExternalMCPComposition is an explicit trusted host composition, not a
// project setting or browser API. It does not modify managed OpenCode
// configuration or activate any listener. The production launch boundary
// must independently attest the native signer and provision its audience.
type ExternalMCPComposition struct{
 Server *Server
 Gate *ExternalRunGate
 Bindings *agentengine.BindingStore
 Supervisor *runtimehost.Supervisor
 Dialect opencode.DialectAdmission
 Grants ExternalMCPGrantSource
 GrantPin string
 PrivateRoot string
 SSHSettlement ExternalSSHSettlementVerifier
 AttachmentReads ExternalMCPAttachmentReader
 TaskService ExternalContainedTaskService
 FileService ExternalMCPFileService
 FileTransfers bool
 DatabaseWrites bool
 TaskReceipts bool
 Reconciler mcpbridge.Reconciler
}
type ExternalMCPHost struct{
 Bridge mcpbridge.Bridge
 Reviews *ExternalMCPReviewStore
 Caller *ExternalMCPCallerAdmission
}
func ComposeExternalMCP(c ExternalMCPComposition)(*ExternalMCPHost,error){
 if c.Server==nil||c.Gate==nil||c.Bindings==nil||c.Supervisor==nil||c.Dialect==nil||c.Grants==nil||!validAttemptHex(c.GrantPin,32)||
 c.Server.Config.SharedServerEnabled||c.Server.Config.RemoteAccessEnabled||c.Server.Config.Restricted!=nil||os.Geteuid()!=0||
 localRootOwnedPath(c.PrivateRoot,false)!=nil||localStartupOverlap(c.PrivateRoot,c.Server.Workspace){return nil,agentengine.ErrDisabled}
 st,e:=os.Lstat(c.PrivateRoot);if e!=nil||st.Mode().Perm()!=0700{return nil,agentengine.ErrScope}
 dirs:=map[string]string{}
 for _,name:=range []string{"mcp-operations","mcp-results","mcp-reviews"}{
  path,e:=localStartupDir(c.PrivateRoot,name);if e!=nil{return nil,e};dirs[name]=path
 }
 journal,e:=operation.Open(dirs["mcp-operations"]);if e!=nil{return nil,e}
 receipts,e:=mcpbridge.OpenReceipts(dirs["mcp-results"]);if e!=nil{return nil,e}
 policy:=&ExternalMCPPolicy{Gate:c.Gate,Bindings:c.Bindings,Source:c.Grants,GrantPin:c.GrantPin,SSHSettlement:c.SSHSettlement!=nil,AttachmentReads:c.AttachmentReads!=nil,TaskExecution:c.TaskService!=nil,FileReads:c.FileService!=nil,FileTransfers:c.FileService!=nil&&c.FileTransfers&&c.AttachmentReads!=nil,DatabaseWrites:c.DatabaseWrites,TaskReceipts:c.TaskReceipts}
 reads:=&ExternalMCPReadBackend{Server:c.Server,Authz:c.Gate.auth,Policy:policy,Bindings:c.Bindings,AttachmentReads:c.AttachmentReads}
 resolver:=&ExternalServiceReviewResolver{Reads:reads,TaskService:c.TaskService}
 var files *ExternalMCPFileExecutor
 if c.FileService!=nil{files=&ExternalMCPFileExecutor{Reads:reads,Service:c.FileService,Transfers:c.FileTransfers&&c.AttachmentReads!=nil};resolver.Files=files}
 var writes *ExternalMCPDatabaseExecutor
 if c.DatabaseWrites{writes=&ExternalMCPDatabaseExecutor{Reads:reads};resolver.DatabaseWrites=writes}
 var collector *ExternalMCPCollector
 if c.TaskReceipts{collector=&ExternalMCPCollector{Reads:reads};resolver.Collector=collector}
 reviews,e:=OpenExternalMCPReviews(dirs["mcp-reviews"],c.Gate,resolver);if e!=nil{return nil,e}
 reviews.SSHSettlement=c.SSHSettlement
 reads.DatabaseReads=reviews
 if files!=nil{files.Reviews=reviews}
 if writes!=nil{writes.Reviews=reviews}
 if collector!=nil{collector.Reviews=reviews}
 executor:=&ExternalMCPExecutionBackend{Reads:reads,Files:files,DatabaseWrites:writes,Collector:collector}
 reconciler:=c.Reconciler
 var hostRecovery mcpbridge.HostRecovery
 if c.TaskService!=nil{executor.Tasks=&ExternalMCPTaskExecutor{Reads:reads,Reviews:reviews,Service:c.TaskService};reconciler=&externalTaskReconciler{tasks:executor.Tasks,other:c.Reconciler};hostRecovery=&externalTaskHostRecovery{tasks:executor.Tasks,policy:policy}}
 if files!=nil&&files.Transfers{hostRecovery=&externalTransferHostRecovery{executor:files,policy:policy,other:hostRecovery}}
 if writes!=nil{hostRecovery=&externalDatabaseHostRecovery{executor:writes,policy:policy,other:hostRecovery}}
 if c.SSHSettlement!=nil{
  executor.SSH=reviews
  hostRecovery=&externalSSHHostRecovery{backend:executor,reviews:reviews,policy:policy,other:hostRecovery}
 }
 caller:=&ExternalMCPCallerAdmission{Gate:c.Gate,Bindings:c.Bindings,Supervisor:c.Supervisor,Dialect:c.Dialect}
 return &ExternalMCPHost{Bridge:mcpbridge.Bridge{HostRecovery:hostRecovery,Policy:policy,Executor:executor,Journal:journal,Receipts:receipts,Reconciler:reconciler,Effects:c.Gate,Reviews:reviews},Reviews:reviews,Caller:caller},nil
}
// RecoverDurableEffects does not use the model-facing caller proof or expose
// any result data. It may repair only already admitted, exactly bound effects.
func(h *ExternalMCPHost)RecoverDurableEffects(ctx context.Context)(int,error){
 if h==nil||h.Caller==nil||h.Caller.Gate==nil||h.Caller.Bindings==nil{return 0,agentengine.ErrDisabled}
 return h.Caller.Gate.recoverDurableMCPEffects(ctx,h.Caller.Bindings,&h.Bridge)
}
// Listen requires an independently trusted attestor key, not a runtime
// bearer token. No automatic invocation from LocalExternalStartup exists.
func(h *ExternalMCPHost)Listen(ctx context.Context,ns netns.Ref,port uint16,key ed25519.PublicKey)(*mcpbridge.PrivateMCPListener,error){
 if h==nil||h.Caller==nil||h.Reviews==nil{return nil,agentengine.ErrDisabled}
 if _,e:=h.RecoverDurableEffects(ctx);e!=nil{return nil,e}
 listener,e:=mcpbridge.ListenPrivateMCP(ctx,ns,port,key,h.Caller,h.Bridge);if e!=nil{return nil,e}
 go monitorDurableMCPRecovery(ctx,listener.Done(),2*time.Second,h.RecoverDurableEffects,listener.Close)
 return listener,nil
}

// monitorDurableMCPRecovery observes bound work and committed receipts. If
// storage becomes unreliable the listener is closed; the durable lease and
// unresolved effect remain fenced for explicit host recovery.
func monitorDurableMCPRecovery(ctx context.Context,done <-chan struct{},interval time.Duration,recover func(context.Context)(int,error),closeListener func()){
 if ctx==nil||done==nil||interval<=0||recover==nil||closeListener==nil{return}
 ticker:=time.NewTicker(interval);defer ticker.Stop()
 for{
  select{
  case <-ctx.Done():return
  case <-done:return
  case <-ticker.C:
   if _,e:=recover(ctx);e!=nil{
    if ctx.Err()==nil{select{case <-done:return;default:closeListener()}}
    return
   }
  }
 }
}
