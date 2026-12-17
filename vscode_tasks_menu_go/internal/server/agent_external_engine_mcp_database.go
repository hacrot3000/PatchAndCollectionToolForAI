package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
 "bletonfc/vscode_tasks_menu/internal/dbsession"
)

// ExternalDatabaseReadPolicy is the live host grant boundary, not an
// assertion from the model. It must authorize the exact native caller, run,
// saved profile fingerprint (including credential/adapter identity), catalog
// and SQL bytes. No general approval to execute arbitrary SELECT functions
// or read arbitrary databases is implied by a read-only saved profile.
type ExternalDatabaseReadPolicy interface{
 AuthorizeDatabaseRead(context.Context,agentengine.SessionRef,ExternalDatabaseReadBinding)error
}
type ExternalDatabaseReadBinding struct{
 OperationID,ProfileID,Catalog,ProfileFingerprint,QuerySHA256 string
}
const externalDatabaseRows=100

func externalMCPDatabaseArguments(raw []byte)(string,string,error){
 if len(raw)==0||len(raw)>96<<10{return "","",agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return "","",agentengine.ErrScope}
 values:=map[string]string{}
 for d.More(){
  token,e:=d.Token();key,ok:=token.(string);if e!=nil||!ok||(key!="profile_id"&&key!="query"){return "","",agentengine.ErrScope}
  if _,ok=values[key];ok{return "","",agentengine.ErrScope}
  var v string;if e=d.Decode(&v);e!=nil||v==""{return "","",agentengine.ErrScope};values[key]=v
 }
 end,e:=d.Token();if e!=nil||end!=json.Delim('}'){return "","",agentengine.ErrScope}
 if _,e=d.Token();e!=io.EOF{return "","",agentengine.ErrScope}
 id,q:=values["profile_id"],values["query"]
 if id==""||len(id)>128||strings.TrimSpace(id)!=id||strings.ContainsAny(id,"/\\\x00\r\n")||
  q==""||len(q)>16384||strings.TrimSpace(q)!=q||strings.ContainsRune(q,0){return "","",agentengine.ErrScope}
 return id,q,nil
}

func externalReadProfileAllowed(p dbprofile.Profile,m dbadapter.Manifest)bool{
 return p.ID!=""&&p.ReadOnly&&!databaseProfileProduction(p)&&p.Transport==dbprofile.TransportDirect&&
  p.Database!=""&&p.File==""&&p.SSHProfileID==""&&p.Host!=""&&p.Username!=""&&
  p.AdapterID==dbmysql.AdapterID&&m.ID==dbmysql.AdapterID&&m.Kind==dbmysql.AdapterKind&&
  len(m.Args)==2&&m.Args[0]=="--db-adapter"&&m.Args[1]=="mysql"&&m.Capabilities.Connect&&m.Capabilities.Execute
}

func externalReadBinding(op,query string,p dbprofile.Profile,m dbadapter.Manifest,secret []byte)(ExternalDatabaseReadBinding,error){
 // Profile and manifest omit private fields in JSON. Bind them explicitly.
 // This fingerprint is internal authorization material and never returned.
 hash:=sha256.Sum256(secret)
 pin,e:=operation.Digest(struct{
  Profile dbprofile.Profile
  Manifest dbadapter.Manifest
  SecretRef,SecretHash,Command string
  Args []string
 }{p,m,p.SecretRef,hex.EncodeToString(hash[:]),m.Command,m.Args})
 if e!=nil{return ExternalDatabaseReadBinding{},e}
 q:=sha256.Sum256([]byte(query))
 return ExternalDatabaseReadBinding{op,p.ID,p.Database,pin,hex.EncodeToString(q[:])},nil
}
func(b *ExternalMCPReadBackend) resolveExternalDBRead(op,id,query string)(dbprofile.Profile,dbadapter.Manifest,dbadapter.ConnectPayload,ExternalDatabaseReadBinding,error){
 return b.resolveExternalDB(op,id,query,false)
}
func(b *ExternalMCPReadBackend) resolveExternalDB(op,id,query string,write bool)(dbprofile.Profile,dbadapter.Manifest,dbadapter.ConnectPayload,ExternalDatabaseReadBinding,error){
 var p dbprofile.Profile;var m dbadapter.Manifest;var connect dbadapter.ConnectPayload;var binding ExternalDatabaseReadBinding
 denied:=agentengine.ErrScope
 s:=b.Server;store,e:=s.databaseProfileStore();if e!=nil{return p,m,connect,binding,denied}
 p,e=store.Get(id);if e!=nil||p.ID!=id{return p,m,connect,binding,denied}
 reg,e:=s.databaseAdapterRegistry();if e!=nil{return p,m,connect,binding,denied}
 m,e=reg.Get(p.AdapterID);if e!=nil{return p,m,connect,binding,denied}
 if write{if !externalWriteProfileAllowed(p,m){return p,m,connect,binding,denied}}else if !externalReadProfileAllowed(p,m){return p,m,connect,binding,denied}
 var secret []byte
 if p.SecretRef!=""{
  secrets,e:=s.connectionSecretStore();if e!=nil{return p,m,connect,binding,denied}
  secret,e=secrets.Get(p.SecretRef);if e!=nil{return p,m,connect,binding,denied}
  defer func(){for i:=range secret{secret[i]=0}}()
 }
 binding,e=externalReadBinding(op,query,p,m,secret);if e!=nil{return p,m,connect,binding,denied}
 connect=dbadapter.ConnectPayload{Host:p.Host,Port:p.Port,Username:p.Username,Database:p.Database,Secret:string(secret),ReadOnly:!write,Options:p.Options}
 return p,m,connect,binding,nil
}

func(b *ExternalMCPReadBackend) executeDatabaseRead(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest,id,query string)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 unknown:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Unknown}
 if b.DatabaseReads==nil{return rejected,agentengine.ErrUnsupported}
 if e:=b.validate(ctx,ref,req.Tool);e!=nil{return rejected,e}
 if e:=b.Policy.AuthorizeCatalog(ctx,ref,req.Tool,id);e!=nil{return rejected,e}
 if e:=dbmysql.ValidateExternalReadOnlyStatement(query);e!=nil{return rejected,agentengine.ErrScope}
 // Reuse the lock already shared by TaskDeck profile mutations and
 // native database approvals. No fake Native conversation or grant.
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 profile,manifest,connect,binding,e:=b.resolveExternalDBRead(req.OperationID,id,query)
 if e!=nil{return rejected,e};defer func(){connect.Secret=""}()
 if e=b.DatabaseReads.AuthorizeDatabaseRead(ctx,ref,binding);e!=nil{return rejected,e}
 reg:=dbadapter.NewRegistry();if e=reg.Register(manifest);e!=nil{return rejected,agentengine.ErrScope}
 manager,e:=dbsession.NewManager(reg,1);if e!=nil{return rejected,agentengine.ErrScope};defer manager.Close()
 opCtx,cancel:=context.WithTimeout(ctx,25*time.Second);defer cancel()
 if e=b.validate(opCtx,ref,req.Tool);e!=nil{return rejected,e}
 if e=b.DatabaseReads.AuthorizeDatabaseRead(opCtx,ref,binding);e!=nil{return rejected,e}
 // From this point connection/query outcomes cannot be inferred from
 // a timeout. The manager is private and always closed; no browser session
 // is reused and no compatibility mode disables read-only transactions.
 meta,e:=manager.Open(opCtx,profile.ID,manifest.ID,dbadapter.ProcessOptions{Dir:b.Server.Workspace},connect)
 connect.Secret=""
 if e!=nil{return unknown,operation.ErrUnknown}
 if e=b.DatabaseReads.AuthorizeDatabaseRead(opCtx,ref,binding);e!=nil{return unknown,operation.ErrUnknown}
 payload:=dbadapter.ExecutePayload{Catalog:profile.Database,Statement:query,MaxRows:externalDatabaseRows}
 response,e:=manager.Request(opCtx,meta.ID,dbadapter.OpExecute,payload)
 if e!=nil||response.Error!=nil{return unknown,operation.ErrUnknown}
 var result dbadapter.ExecuteResult
 if json.Unmarshal(response.Payload,&result)!=nil||dbadapter.ValidateExecuteResult(result)!=nil||
  result.AffectedRows!=0||len(result.Rows)>externalDatabaseRows||len(result.Columns)==0{return unknown,operation.ErrUnknown}
 // Close the one-use session before issuing a positive settled receipt.
 if e=manager.CloseSession(meta.ID);e!=nil{return unknown,operation.ErrUnknown}
 _,_,fresh,freshBinding,e:=b.resolveExternalDBRead(req.OperationID,id,query);fresh.Secret=""
 if e!=nil||freshBinding!=binding||b.validate(opCtx,ref,req.Tool)!=nil||
  b.Policy.AuthorizeCatalog(opCtx,ref,req.Tool,id)!=nil||b.DatabaseReads.AuthorizeDatabaseRead(opCtx,ref,binding)!=nil{return unknown,operation.ErrUnknown}
 result.Edit=nil
 raw,e:=json.Marshal(result)
 if e!=nil||len(raw)>256<<10||inspectExternalJSON(opCtx,raw)!=nil{return unknown,operation.ErrUnknown}
 return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Accepted,Result:raw},nil
}
