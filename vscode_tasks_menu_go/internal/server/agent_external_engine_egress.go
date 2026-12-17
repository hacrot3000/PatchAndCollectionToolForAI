package server

import (
 "context"
 "crypto/subtle"
 "encoding/json"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// ExternalPayloadInspector must inspect every native payload under the live
// TaskDeck egress/redaction policy. It may reject but must not reconstruct
// native history. No no-op default is supplied.
type ExternalPayloadInspector interface {
 InspectExternalPayload(context.Context,agentengine.SessionRef,[]byte)error
}

// ExternalProviderAccess uses the existing owner-scoped provider and encrypted
// credential stores. Only the local primary workspace is supported initially.
// The authorized provider version is a digest of the entire current catalog;
// the credential generation is the existing Native credential fingerprint.
// Neither a saved preference nor an archived provider version grants access.
type ExternalProviderAccess struct {
 Server *Server
 Runs *ExternalRunGate
 Authz agentengine.Authz
 Inspector ExternalPayloadInspector
 ProviderVersion string
}
var _ egress.Policy=(*ExternalProviderAccess)(nil)
var _ egress.CredentialBroker=(*ExternalProviderAccess)(nil)
var _ egress.RequestAdmission=(*ExternalProviderAccess)(nil)

func externalProviderVersion(p agentchat.ProviderConfig)(string,error){return operation.Digest(p)}
func(a *ExternalProviderAccess) current(ctx context.Context,g egress.Grant)(agentchat.ProviderConfig,[]byte,error){
 denied:=func()(agentchat.ProviderConfig,[]byte,error){return agentchat.ProviderConfig{},nil,egress.ErrDenied}
 if a==nil||a.Server==nil||a.Authz==nil||a.Runs==nil||a.Inspector==nil||ctx==nil||ctx.Err()!=nil||g.Scope.Validate()!=nil||len(a.ProviderVersion)!=64||g.Route!="/v1/chat/completions"||g.AllowPrivate{return denied()}
 s:=a.Server;scope:=g.Scope
 if s.Config.SharedServerEnabled||s.Config.Restricted!=nil||scope.OwnerID!="local"{return denied()}
 root,e:=filepath.EvalSymlinks(s.agentOwnerWorkspace());if e!=nil||root!=scope.WorkspaceRoot{return denied()}
 current,e:=filepath.EvalSymlinks(s.Workspace);if e!=nil||current!=root{return denied()}
 identity,e:=patchtool.ReadProjectIdentity(root);if e!=nil||identity.ID!=scope.NativeUUID{return denied()}
 project,e:=s.agentProviderProjectScope();if e!=nil||project!=scope.ProjectID{return denied()}
 if e=s.agentLiveProviderAdmission(ctx,scope.OwnerID);e!=nil{return denied()}
 store,e:=s.agentChatProviders();if e!=nil{return denied()}
 p,e:=store.Get(scope.OwnerID,g.ProviderID);if e!=nil||p.APIType!="chat_completions"||len(p.TrustedSharedIPs)!=0{return denied()}
 version,e:=externalProviderVersion(p);if e!=nil||version!=a.ProviderVersion{return denied()}
 endpoint,e:=p.APIURL("chat_completions");if e!=nil||endpoint!=g.Upstream{return denied()}
 key,e:=s.agentProviderGetKey(scope.OwnerID,p.ID);if e!=nil||len(key)==0||len(key)>8192||strings.ContainsAny(string(key),"\x00\r\n"){return denied()}
 fingerprint:=agentchat.RunCredentialFingerprint(key)
 if subtle.ConstantTimeCompare([]byte(fingerprint),[]byte(scope.CredentialGeneration))!=1{return denied()}
 if ctx.Err()!=nil{return denied()};return p,key,nil
}
// CheckLive also supports gateway provisioning before the first primary run.
// Actual provider requests must additionally pass Inspect and Bearer, both
// of which require an active reservation. No key is returned by CheckLive.
func(a *ExternalProviderAccess) CheckLive(ctx context.Context,g egress.Grant)error{
 if _,_,e:=a.current(ctx,g);e!=nil{return e}
 if ctx.Value(externalEgressContextKey{})!=nil{
  ref,e:=a.Runs.pinnedProviderRef(ctx,g);if e!=nil{return e};return a.Authz.Authorize(ctx,ref.Scope,agentengine.ActionSubmit,ref.ConversationID)
 }
 // An existing active run must still be authorized. An absent run is
 // allowed here only so the isolated listener can be provisioned.
 ref,found,e:=a.Runs.providerRunRef(ctx,g);if e!=nil{return e}
 if found{return a.Authz.Authorize(ctx,ref.Scope,agentengine.ActionSubmit,ref.ConversationID)}
 return nil
}
func(a *ExternalProviderAccess) Inspect(ctx context.Context,g egress.Grant,raw []byte)error{
 p,_,e:=a.current(ctx,g);if e!=nil{return e}
 ref,e:=a.Runs.pinnedProviderRef(ctx,g);if e!=nil{return egress.ErrDenied}
 if e=a.Authz.Authorize(ctx,ref.Scope,agentengine.ActionSubmit,ref.ConversationID);e!=nil{return egress.ErrDenied}
 var body struct{Model string `json:"model"`}
 if json.Unmarshal(raw,&body)!=nil{return egress.ErrDenied};if _,ok:=p.FindModel(body.Model);!ok{return egress.ErrDenied}
 return a.Inspector.InspectExternalPayload(ctx,ref,raw)
}
func(a *ExternalProviderAccess) Bearer(ctx context.Context,g egress.Grant)(string,error){
 _,key,e:=a.current(ctx,g);if e!=nil{return "",e}
 ref,e:=a.Runs.pinnedProviderRef(ctx,g);if e!=nil{return "",egress.ErrDenied}
 if e=a.Authz.Authorize(ctx,ref.Scope,agentengine.ActionSubmit,ref.ConversationID);e!=nil{return "",egress.ErrDenied};return string(key),nil
}

func(a *ExternalProviderAccess) BeginRequest(ctx context.Context,g egress.Grant)(context.Context,func(),error){
 if _,_,e:=a.current(ctx,g);e!=nil{return nil,nil,e}
 pinned,release,e:=a.Runs.beginProviderRequest(ctx,g);if e!=nil{return nil,nil,e}
 ref,e:=a.Runs.pinnedProviderRef(pinned,g);if e!=nil{release();return nil,nil,e}
 if e=a.Authz.Authorize(pinned,ref.Scope,agentengine.ActionSubmit,ref.ConversationID);e!=nil{release();return nil,nil,egress.ErrDenied}
 return pinned,release,nil
}
