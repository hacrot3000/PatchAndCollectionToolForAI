package server

import (
 "context"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
 "bletonfc/vscode_tasks_menu/internal/dbsession"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// A server-produced review projection; the transport result never becomes
// authority merely by being returned. Do not expose fingerprint or raw
// trigger bodies to the model/browser. Empty effects require no indirect grant.
func agentDBProjectDeleteEffects(result dbadapter.AgentEffectDiscoveryResult,catalog,source string)(agentdb.EffectReview,error){
 if err:=dbadapter.ValidateAgentEffectResult(result);err!=nil||result.Catalog!=catalog||result.Source!=source||!agentdb.ValidDatabase(catalog)||!agentdb.ValidTable(source){return agentdb.EffectReview{},errors.New("unverified effect result binding")}
 review:=agentdb.EffectReview{GraphDigest:result.GraphDigest,Effects:[]agentdb.EffectChoice{}}
 for _,e:=range result.Effects{
  if !agentdb.ValidTable(e.Target){return agentdb.EffectReview{},errors.New("invalid effect target")}
  review.Effects=append(review.Effects,agentdb.EffectChoice{Source:source,Event:agentdb.Delete,Target:e.Target,Operation:agentdb.Operation(e.Operation),Constraint:e.Constraint,Rule:e.Rule})
 }
 return review,nil
}

// Internal helper for a future owner review path. Caller MUST hold the
// canonical conversation lease and establish lane availability / durable call
// binding. No native tool or HTTP endpoint invokes this yet.
func(s *Server) agentDBDiscoverDeleteEffects(ctx context.Context,x agentchat.Session,selector,catalog,source string)(agentdb.EffectReview,dbadapter.AgentEffectDiscoveryResult,error){
 var review agentdb.EffectReview
 var result dbadapter.AgentEffectDiscoveryResult
 fail:=func()(agentdb.EffectReview,dbadapter.AgentEffectDiscoveryResult,error){return agentdb.EffectReview{},dbadapter.AgentEffectDiscoveryResult{},errors.New("indirect effect discovery unavailable or binding changed")}
 if ctx==nil||!agentdb.ToolsEnabled||!agentdb.ValidTable(source)||!agentdb.ValidDatabase(catalog)||s.DBAdapters==nil{return fail()}
 store,err:=s.agentChatStore();if err!=nil{return fail()}
 current,err:=store.Get(x.ID,x.Owner)
 if err!=nil||current.Revision!=x.Revision||current.ProjectID!=x.ProjectID||current.Workspace!=x.Workspace||current.Archived{return fail()}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil||identity.ID!=x.ProjectID{return fail()}
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 resolved,err:=s.agentDBResolve(current,selector,catalog);if err!=nil{return fail()}
 defer resolved.clear()
 manifest:=resolved.Manifest
 if manifest.ID!=dbmysql.AdapterID||manifest.Kind!=dbmysql.AdapterKind||len(manifest.Args)!=2||manifest.Args[0]!="--db-adapter"||manifest.Args[1]!="mysql"||!manifest.Capabilities.AgentEffectDiscovery{return fail()}
 registry:=dbadapter.NewRegistry()
 if err=registry.Register(manifest);err!=nil{return fail()}
 manager,err:=dbsession.NewManager(registry,1);if err!=nil{return fail()}
 defer manager.Close()
 opCtx,cancel:=context.WithTimeout(ctx,60*time.Second);defer cancel()
 meta,err:=manager.Open(opCtx,resolved.Profile.ID,manifest.ID,dbadapter.ProcessOptions{Dir:s.Workspace},resolved.Connect);if err!=nil{return fail()}
 result,err=manager.DiscoverAgentDeleteEffects(opCtx,meta.ID,dbadapter.AgentEffectDiscoveryPayload{Catalog:catalog,Source:source});if err!=nil{return fail()}
 fresh,err:=s.agentDBResolve(current,selector,catalog);if err!=nil{return fail()}
 defer fresh.clear()
 if fresh.Target!=resolved.Target||opCtx.Err()!=nil{return fail()}
 latest,err:=store.Get(x.ID,x.Owner)
 if err!=nil||latest.Revision!=x.Revision||latest.Archived||latest.ProjectID!=x.ProjectID||latest.Workspace!=x.Workspace{return fail()}
 review,err=agentDBProjectDeleteEffects(result,catalog,source);if err!=nil{return fail()}
 return review,result,nil
}
