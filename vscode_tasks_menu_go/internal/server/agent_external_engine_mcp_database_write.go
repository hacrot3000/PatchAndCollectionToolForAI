package server

import (
 "context"
 "encoding/json"
 "fmt"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
 "bletonfc/vscode_tasks_menu/internal/dbsession"
)

// Initial MCP write support is intentionally limited to the existing
// built-in MySQL guarded row transaction. No raw SQL, DDL, implicit
// cascade rights, SQLite or production profile. No fake Native session.
func parseExternalDBMutation(raw []byte)(agentdb.ExecuteRequest,error){
 req,e:=agentdb.ParseExecute(string(raw))
 if e!=nil||req.Create!=nil||req.UseReviewedDeleteEffects||len(raw)>96<<10||
 strings.ContainsAny(req.ProfileID,"/\\\x00\r\n")||strings.TrimSpace(req.ProfileID)!=req.ProfileID{return agentdb.ExecuteRequest{},agentengine.ErrScope}
 return req,nil
}
func externalWriteProfileAllowed(p dbprofile.Profile,m dbadapter.Manifest)bool{
 if p.ReadOnly||!m.Capabilities.MutateRows{return false}
 p.ReadOnly=true
 return externalReadProfileAllowed(p,m)
}
type ExternalMCPDatabaseExecutor struct{
 Reads *ExternalMCPReadBackend
 Reviews *ExternalMCPReviewStore
}
// Must be called under the existing profile mutation read lock.
func(x *ExternalMCPDatabaseExecutor)resolve(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentdb.ExecuteRequest,dbprofile.Profile,dbadapter.Manifest,dbadapter.ConnectPayload,ExternalDatabaseReadBinding,error){
 var p dbprofile.Profile;var m dbadapter.Manifest;var c dbadapter.ConnectPayload;var binding ExternalDatabaseReadBinding
 write,e:=parseExternalDBMutation(req.Arguments)
 if e!=nil||x==nil||x.Reads==nil||req.Tool!="database_execute"||!validExternalEffectID(req.OperationID){return write,p,m,c,binding,agentengine.ErrScope}
 if e=x.Reads.validate(ctx,ref,req.Tool);e!=nil{return write,p,m,c,binding,e}
 if e=x.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,write.ProfileID);e!=nil{return write,p,m,c,binding,e}
 p,m,c,binding,e=x.Reads.resolveExternalDB(req.OperationID,write.ProfileID,string(req.Arguments),true)
 if e!=nil||p.ID!=write.ProfileID||p.Database!=write.Database||c.ReadOnly{c.Secret="";return write,p,m,c,binding,agentengine.ErrScope}
 return write,p,m,c,binding,nil
}
func(x *ExternalMCPDatabaseExecutor)ReviewTarget(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPReviewTarget,error){
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 write,p,_,c,b,e:=x.resolve(ctx,ref,req);c.Secret=""
 if e!=nil{return ExternalMCPReviewTarget{},e}
 pin,e:=dbReviewTargetPin(b);if e!=nil{return ExternalMCPReviewTarget{},e}
 rights,e:=json.Marshal(write.Required());if e!=nil{return ExternalMCPReviewTarget{},e}
 label:=fmt.Sprintf("Database WRITE: %s (%s@%s:%d / %s) | guarded row transaction | exact rights %s",p.Name,p.Username,p.Host,p.Port,p.Database,rights)
 if len(label)>1024{return ExternalMCPReviewTarget{},agentengine.ErrUnsupported}
 return ExternalMCPReviewTarget{Label:label,Fingerprint:pin},nil
}
func(x *ExternalMCPDatabaseExecutor)authorize(ctx context.Context,ref agentengine.SessionRef,b ExternalDatabaseReadBinding)error{
 if x.Reviews==nil||x.Reviews.gate.authorizeEffect(ctx,ref)!=nil{return agentengine.ErrScope}
 pin,e:=dbReviewTargetPin(b);if e!=nil{return e}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,ref,b.OperationID,"database_execute",pin)
 if e!=nil{return e};if r.ExpiresAt<=time.Now().Unix(){return agentengine.ErrScope};return nil
}
func externalMutationReceipt(req agentdb.ExecuteRequest,out dbadapter.MutateRowsResult)(int64,error){
 if dbadapter.ValidateMutateRowsResult(out)!=nil||out.AgentBatch!=(req.Batch!=nil){return 0,operation.ErrUnknown}
 groups:=req.Batch
 if groups==nil{groups=[]dbadapter.AgentMutationGroup{{Table:req.Table,Mutations:req.Mutations}}}
 i:=0
 for _,g:=range groups{for _,m:=range g.Mutations{
  if i>=len(out.Results){return 0,operation.ErrUnknown}
  row:=out.Results[i]
  if row.Error!=nil||row.Index!=i||row.Action!=m.Action||row.AffectedRows!=1||(out.AgentBatch&&row.Table!=g.Table){return 0,operation.ErrUnknown};i++
 }}
 if i!=len(out.Results)||i==0{return 0,operation.ErrUnknown};return int64(i),nil
}
func(x *ExternalMCPDatabaseExecutor)Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 unknown:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Unknown}
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 write,p,m,c,b,e:=x.resolve(ctx,ref,req);if e!=nil{return rejected,e};defer func(){c.Secret=""}()
 if e=x.authorize(ctx,ref,b);e!=nil{return rejected,e}
 registry:=dbadapter.NewRegistry();if e=registry.Register(m);e!=nil{return rejected,agentengine.ErrScope}
 manager,e:=dbsession.NewManager(registry,1);if e!=nil{return rejected,agentengine.ErrScope};defer manager.Close()
 opCtx,cancel:=context.WithTimeout(ctx,25*time.Second);defer cancel()
 meta,e:=manager.Open(opCtx,p.ID,m.ID,dbadapter.ProcessOptions{Dir:x.Reads.Server.Workspace},c);c.Secret=""
 if e!=nil{return rejected,agentengine.ErrScope} // no mutation dispatched
 _,_,_,fresh,freshBinding,e:=x.resolve(opCtx,ref,req);fresh.Secret=""
 if e!=nil||freshBinding!=b||x.authorize(opCtx,ref,b)!=nil{return rejected,agentengine.ErrScope}
 // Exact consumed owner approval plus native AgentGuarded payload.
 // After dispatch, a missing reply or failed COMMIT is never retried.
 response,e:=manager.Request(opCtx,meta.ID,dbadapter.OpMutateRows,write.MutatePayload())
 if e!=nil||response.Error!=nil{return unknown,operation.ErrUnknown}
 var result dbadapter.MutateRowsResult
 if json.Unmarshal(response.Payload,&result)!=nil{return unknown,operation.ErrUnknown}
 count,e:=externalMutationReceipt(write,result);if e!=nil{return unknown,e}
 if e=manager.CloseSession(meta.ID);e!=nil{return unknown,operation.ErrUnknown}
 // Retain positive native COMMIT evidence before egress checks and the
 // outer MCP receipt write. A lost worker response or failed CloseSession
 // must not create a commit record. This does not perform a second query.
 if e=x.recordCommit(opCtx,ref,req,b,result);e!=nil{return unknown,operation.ErrUnknown}
 _,_,_,fresh,freshBinding,e=x.resolve(opCtx,ref,req);fresh.Secret=""
 if e!=nil||freshBinding!=b||x.authorize(opCtx,ref,b)!=nil{return unknown,operation.ErrUnknown}
 return externalDBCommittedResult(opCtx,req.OperationID,write.Database,count)
}
