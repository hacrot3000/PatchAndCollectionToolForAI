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

// Initial bounded single-hop MySQL DELETE effect review is enabled. Actual
// writes still require live scoped grants and locked transaction proof.
const agentDBIndirectReviewEnabled = true

type agentDBEffectBinding struct{
 target agentdb.Target
 profileName string
 review agentdb.EffectReview
 projection dbadapter.AgentEffectDiscoveryResult
}

// Caller holds the canonical conversation lease and profile read lock from
// discovery through challenge creation or durable owner decision. Returning
// a target from the same observation prevents a profile-switch race.
func(s *Server) agentDBDiscoverDeleteEffectsLocked(ctx context.Context,x agentchat.Session,permission agentdb.PermissionRequest)(agentDBEffectBinding,error){
 var empty agentDBEffectBinding
 fail:=func()(agentDBEffectBinding,error){return empty,errors.New("indirect effect discovery unavailable or binding changed")}
 selector,catalog,source:=permission.ProfileID,permission.Database,permission.ReviewDeleteEffects
 if ctx==nil||!agentdb.ToolsEnabled||permission.Validate()!=nil||!agentdb.ValidTable(source)||s.DBAdapters==nil{return fail()}
 store,err:=s.agentChatStore();if err!=nil{return fail()}
 current,err:=store.Get(x.ID,x.Owner)
 if err!=nil||current.Revision!=x.Revision||current.ProjectID!=x.ProjectID||current.Workspace!=x.Workspace||current.Archived{return fail()}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil||identity.ID!=x.ProjectID{return fail()}
 resolved,err:=s.agentDBResolve(current,selector,catalog);if err!=nil{return fail()}
 defer resolved.clear()
 verified:=false
 defer func(){if !verified{agentDatabaseGrants.RetireSourceEffects(agentDBScope(x),resolved.Target,source)}}()
 manifest:=resolved.Manifest
 if manifest.ID!=dbmysql.AdapterID||manifest.Kind!=dbmysql.AdapterKind||len(manifest.Args)!=2||manifest.Args[0]!="--db-adapter"||manifest.Args[1]!="mysql"||(!manifest.Capabilities.AgentEffectDiscovery||!manifest.Capabilities.AgentEffectMutation){return fail()}
 registry:=dbadapter.NewRegistry()
 if err=registry.Register(manifest);err!=nil{return fail()}
 manager,err:=dbsession.NewManager(registry,1);if err!=nil{return fail()}
 defer manager.Close()
 opCtx,cancel:=context.WithTimeout(ctx,60*time.Second);defer cancel()
 meta,err:=manager.Open(opCtx,resolved.Profile.ID,manifest.ID,dbadapter.ProcessOptions{Dir:s.Workspace},resolved.Connect);if err!=nil{return fail()}
 result,err:=manager.DiscoverAgentDeleteEffects(opCtx,meta.ID,dbadapter.AgentEffectDiscoveryPayload{Catalog:catalog,Source:source});if err!=nil{return fail()}
 fresh,err:=s.agentDBResolve(current,selector,catalog);if err!=nil{return fail()}
 defer fresh.clear()
 if fresh.Target!=resolved.Target||opCtx.Err()!=nil{return fail()}
 latest,err:=store.Get(x.ID,x.Owner)
 if err!=nil||latest.Revision!=x.Revision||latest.Archived||latest.ProjectID!=x.ProjectID||latest.Workspace!=x.Workspace{return fail()}
 identity,err=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil||identity.ID!=x.ProjectID{return fail()}
 review,err:=agentDBProjectDeleteEffects(result,catalog,source);if err!=nil{return fail()}
 if len(review.Effects)==0{
  // Retire any previously observed graph. A direct-only permission
  // request can be used instead; never fabricate an effect grant.
  return empty,errors.New("no supported indirect DELETE effects found; request direct permission only")
 }
 if !agentdb.ValidateCombinedEffectReview(permission,review){return fail()}
 verified=true
 return agentDBEffectBinding{resolved.Target,resolved.Profile.Name,review,result},nil
}
