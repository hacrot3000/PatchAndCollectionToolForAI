package server

import (
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "sync"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
)

// The process owns all grants, including those used by workspace child
// Server instances. No persisted setting, browser state, or result can
// rebuild this registry after a daemon restart.
var agentDatabaseGrants = agentdb.NewManager()

// Hold the read side across resolution, approval or execution; profile
// mutations take the write side, invalidate all matching grants, and only
// then release it. Never take this lock from inside a grant callback that
// already holds it. Workbench SQL and manual PATCH/COLLECT are unchanged.
var agentDatabaseProfileMu sync.RWMutex

type agentDBFileIdentity struct{info os.FileInfo;resolved,nonce string}
var agentDBFileMu sync.Mutex
var agentDBFiles = map[string]agentDBFileIdentity{}

func agentDBScope(x agentchat.Session) agentdb.Scope{
 return agentdb.Scope{Owner:x.Owner,Workspace:x.Workspace,ProjectID:x.ProjectID,ConversationID:x.ID}
}

func agentDBSQLiteIdentity(path string)(string,string,error){
 if !filepath.IsAbs(path){return "","",errors.New("Agent database SQLite requires an absolute saved file path")}
 // Serialize observations as well as nonce replacement. Once an unavailable
 // or non-regular target has been observed, returning to the original inode
 // must not resurrect a previously granted fingerprint.
 agentDBFileMu.Lock();defer agentDBFileMu.Unlock()
 key:=filepath.Clean(path)
 resolved,err:=filepath.EvalSymlinks(path)
 if err!=nil{delete(agentDBFiles,key);return "","",errors.New("SQLite database file unavailable")}
 info,err:=os.Stat(resolved)
 if err!=nil||!info.Mode().IsRegular(){delete(agentDBFiles,key);return "","",errors.New("SQLite database must be a regular file")}
 entry,ok:=agentDBFiles[key]
 if !ok||entry.resolved!=resolved||!os.SameFile(entry.info,info){
  if !ok&&len(agentDBFiles)>=1024{return "","",errors.New("SQLite identity limit reached")}
  delete(agentDBFiles,key)
  var token [24]byte
  if _,err:=rand.Read(token[:]);err!=nil{return "","",err}
  entry=agentDBFileIdentity{info:info,resolved:resolved,nonce:hex.EncodeToString(token[:])}
  agentDBFiles[key]=entry
 }
 return resolved,entry.nonce,nil
}

type agentDBResolved struct{
 Target agentdb.Target
 Profile dbprofile.Profile
 Manifest dbadapter.Manifest
 Connect dbadapter.ConnectPayload
}
func(r *agentDBResolved)clear(){r.Connect.Secret=""}

// Resolve exact saved name or ID in one catalog snapshot. No fuzzy matching,
// fallback to first profile, or auto-selection by requested database.
// Reject even name/ID collisions across different profiles.
func agentDBResolveProfileSelector(store *dbprofile.Store,selector string)(dbprofile.Profile,error){
 profiles,err:=store.Load();if err!=nil{return dbprofile.Profile{},errors.New("database profile store unavailable")}
 var match dbprofile.Profile
 for _,profile:=range profiles{
  if profile.ID!=selector&&profile.Name!=selector{continue}
  if match.ID!=""&&match.ID!=profile.ID{return dbprofile.Profile{},errors.New("saved database profile selector is ambiguous; choose a unique saved name or ID")}
  match=profile
 }
 if match.ID==""{return dbprofile.Profile{},errors.New("saved database profile not found; use its exact saved display name or ID")}
 return match,nil
}

// Called under agentDatabaseProfileMu.RLock. Fail closed on unknown adapter,
// production profile, read_only, shared server, unsupported transport,
// credentials or ambiguous catalog. Fingerprint stays in backend RAM.
func(s *Server) agentDBResolve(x agentchat.Session,profileID,database string)(agentDBResolved,error){
 var out agentDBResolved
 if s.Config.SharedServerEnabled||x.Owner!="local"||x.Archived||x.Workspace!=s.agentOwnerWorkspace()||!agentdb.ValidDatabase(database){
  return out,agentdb.ErrDenied
 }
 store,err:=s.databaseProfileStore();if err!=nil{return out,errors.New("database profile store unavailable")}
 profile,err:=agentDBResolveProfileSelector(store,profileID);if err!=nil{return out,err}
 if profile.ReadOnly||databaseProfileProduction(profile)||profile.Transport!=dbprofile.TransportDirect{
  return out,errors.New("read-only, production and non-direct profiles are not enabled for Agent database writes")
 }
 reg,err:=s.databaseAdapterRegistry();if err!=nil{return out,errors.New("database adapter registry unavailable")}
 manifest,err:=reg.Get(profile.AdapterID);if err!=nil{return out,errors.New("saved database adapter unavailable")}
 if !manifest.Capabilities.Connect||!manifest.Capabilities.Execute||!manifest.Capabilities.MutateRows{
  return out,errors.New("database adapter has no supported write capability")
 }
 connect:=dbadapter.ConnectPayload{Host:profile.Host,Port:profile.Port,Username:profile.Username,Database:database,File:profile.File,Options:profile.Options}
 fileNonce:=""
 switch manifest.Kind{
 case "mysql":
  // An explicitly selected catalog is qualified in every generated action.
  // Profile can be catalog-neutral; if pinned, do not cross its boundary.
  if profile.Database!=""&&profile.Database!=database{return out,errors.New("database does not match saved profile catalog")}
 case "sqlite":
  if database!="main"{return out,errors.New("SQLite Agent writes require main catalog")}
  connect.Database=""
  connect.File,fileNonce,err=agentDBSQLiteIdentity(profile.File)
  if err!=nil{return out,err}
 default:return out,errors.New("Agent database writes require MySQL or SQLite")
 }
 secretHash:=""
 if profile.SecretRef!=""{
  secrets,err:=s.connectionSecretStore();if err!=nil{return out,errors.New("database credential store unavailable")}
  raw,err:=secrets.Get(profile.SecretRef);if err!=nil{return out,errors.New("database credential unavailable")}
  digest:=sha256.Sum256(raw)
  secretHash=hex.EncodeToString(digest[:]);connect.Secret=string(raw)
  for i:=range raw{raw[i]=0}
 }
 // SecretRef and adapter command are excluded from their public JSON types,
 // so bind them explicitly; never expose this digest outside the backend.
 data,err:=json.Marshal(struct{
  Profile dbprofile.Profile
  SecretRef,SecretHash,FileNonce,ResolvedFile,Command string
  Args []string
  Manifest dbadapter.Manifest
 }{profile,profile.SecretRef,secretHash,fileNonce,connect.File,manifest.Command,manifest.Args,manifest})
 if err!=nil{return out,errors.New("cannot bind database profile")}
 digest:=sha256.Sum256(data)
 out=agentDBResolved{Target:agentdb.Target{ProfileID:profile.ID,Database:database,Fingerprint:hex.EncodeToString(digest[:])},Profile:profile,Manifest:manifest,Connect:connect}
 return out,nil
}

// Read-only projection and revocation only. There is deliberately no generic
// HTTP grant endpoint: future grants must use a native permission tool call
// and a one-time owner decision bound to its exact canonical arguments.
func(s *Server) agentDatabasePermissionsAPI(w http.ResponseWriter,r *http.Request,id string){
 if r.Method!=http.MethodGet&&r.Method!=http.MethodDelete{http.Error(w,"method not allowed",405);return}
 owner:=aiPlanOwner(r)
 if owner!="local"||s.Config.SharedServerEnabled{http.Error(w,"Agent database permissions are local only",403);return}
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"conversation unavailable",500);return}
 x,err:=store.Get(id,owner)
 if err!=nil||x.Workspace!=s.agentOwnerWorkspace()||x.Archived{http.Error(w,"conversation unavailable",404);return}
 scope:=agentDBScope(x)
 if r.Method==http.MethodDelete{
  var req struct{
   All bool `json:"all"`
   Grant *agentdb.Grant `json:"grant,omitempty"`
   EffectGrant *agentdb.EffectGrant `json:"effect_grant,omitempty"`
  }
  d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));d.DisallowUnknownFields()
  if d.Decode(&req)!=nil{http.Error(w,"invalid revocation body",400);return}
  count:=0
  if req.All{count++};if req.Grant!=nil{count++};if req.EffectGrant!=nil{count++}
  if count!=1{http.Error(w,"specify all or one exact grant",400);return}
  var extra interface{};if d.Decode(&extra)!=io.EOF{http.Error(w,"invalid revocation body",400);return}
  if req.All{agentDatabaseGrants.Clear(scope)}else if req.EffectGrant!=nil{
   g:=*req.EffectGrant
   if g.ProfileID==""||!agentdb.ValidDatabase(g.Database)||!agentdb.ValidTable(g.Effect.Source)||!agentdb.ValidTable(g.Effect.Target)||!agentdb.ValidIdentifier(g.Effect.Constraint)||len(g.GraphDigest)!=64||g.Effect.Event!=agentdb.Delete||!((g.Effect.Rule=="CASCADE"&&g.Effect.Operation==agentdb.Delete)||(g.Effect.Rule=="SET NULL"&&g.Effect.Operation==agentdb.Update)){http.Error(w,"invalid effect grant",400);return}
   agentDatabaseGrants.RevokeEffect(scope,g)
  }else{
   g:=*req.Grant
   if g.ProfileID==""||!agentdb.ValidDatabase(g.Database)||!agentdb.ValidTable(g.Table)||!g.Operation.Valid(){http.Error(w,"invalid grant",400);return}
   agentDatabaseGrants.Revoke(scope,g)
  }
 }
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]interface{}{"enabled":s.agentDatabaseToolsAvailable(x)||(agentRunDatabaseToolsEnabled&&s.DBAdapters!=nil&&agentdb.ToolsEnabled),"grants":agentDatabaseGrants.List(scope),"effect_grants":agentDatabaseGrants.ListEffectGrants(scope),"indirect_review_enabled":agentDBIndirectReviewEnabled})
}
