package dbmysql

import (
 "context"
 "time"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// Internal metadata-only operation. Its output cannot grant permission and
// is not accepted by the mutation protocol. Use a dedicated transaction for
// the preview, then close it without DML. Execution must discover again
// under its own transaction locks, even for an identical preview digest.
func(h *Handler)handleAgentEffectDiscovery(ctx context.Context,request dbadapter.Envelope)(interface{},*dbadapter.ProtocolError){
 fail:=func(code string)(interface{},*dbadapter.ProtocolError){return nil,&dbadapter.ProtocolError{Code:code,Message:"Indirect effect metadata could not be verified; no write dispatched"}}
 if e:=h.requireConnected();e!=nil{return nil,e}
 if h.transaction!=nil||h.config.ReadOnly||h.config.CollectLegacyReadOnly{return fail("AGENT_EFFECT_MODE")}
 p,err:=dbadapter.DecodeAgentEffectRequest(request.Payload)
 if err!=nil||p.Catalog!=h.config.Database{return fail("AGENT_EFFECT_TARGET")}
 worker,err:=startMySQLTransaction(ctx,h.client,h.config)
 if err!=nil{return fail("AGENT_EFFECT_TRANSACTION")}
 closed:=false
 defer func(){if !closed{worker.rollbackBestEffort()}}()
 q:=func(c context.Context,sql string,max int)(dbadapter.ExecuteResult,error){return worker.Execute(c,h.config,sql,max)}
 lock:=func(name string)error{
  table,e:=mysqlQualifiedIdentifier(p.Catalog,name);if e!=nil{return e}
  _,e=q(ctx,"SELECT 1 FROM "+table+" LIMIT 0 FOR UPDATE",1);return e
 }
 if err=lock(p.Source);err!=nil{return fail("AGENT_EFFECT_METADATA_LOCK")}
 g,digest,err:=h.agentDiscoverDeleteEffects(ctx,p.Catalog,p.Source,q)
 if err!=nil{return fail("AGENT_EFFECT_UNVERIFIED")}
 for _,target:=range g.Targets{if err=lock(target.Table);err!=nil{return fail("AGENT_EFFECT_METADATA_LOCK")}}
 g,verified,err:=h.agentDiscoverDeleteEffects(ctx,p.Catalog,p.Source,q)
 if err!=nil||verified!=digest{return fail("AGENT_EFFECT_DRIFT")}
 result:=dbadapter.AgentEffectDiscoveryResult{Version:dbadapter.AgentEffectDiscoveryVersion,Catalog:p.Catalog,Source:p.Source,Event:"delete",GraphDigest:digest,Effects:[]dbadapter.AgentEffectDescriptor{}}
 for _,edge:=range g.Source.Incoming{
  op:=""
  switch edge.DeleteRule{case "CASCADE":op="delete";case "SET NULL":op="update";default:continue}
  descriptor:=dbadapter.AgentEffectDescriptor{Target:edge.Target,Constraint:edge.Constraint,Rule:edge.DeleteRule,Operation:op}
  for _,m:=range edge.Mappings{descriptor.Mappings=append(descriptor.Mappings,dbadapter.AgentEffectColumnMapping{Parent:m.Parent,Child:m.Child,Ordinal:m.Ordinal})}
  result.Effects=append(result.Effects,descriptor)
 }
 if err=dbadapter.ValidateAgentEffectResult(result);err!=nil{return fail("AGENT_EFFECT_UNVERIFIED")}
 rollbackCtx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 if _,err=worker.Rollback(rollbackCtx);err!=nil{return fail("AGENT_EFFECT_TRANSACTION")}
 closed=true
 return result,nil
}
