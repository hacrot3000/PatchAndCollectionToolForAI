package server

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// In shared mode the workspace path alone cannot identify a tenant.
// Use the immutable authenticated RBAC project ID and the native UUID;
// neither is supplied by the browser. Legacy local mode is unchanged.
func(s *Server) agentSharedIdentityProjectID()(string,error){
 if s.Identity==nil||strings.TrimSpace(s.Config.SharedProjectID)==""{return "",errors.New("shared identity project unavailable")}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 p,err:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID)
 if err!=nil||!p.Enabled||p.ID==""{return "",errors.New("shared identity project unavailable")}
 return string(p.ID),nil
}
func(s *Server) agentProviderProjectScope()(string,error){
 workspace:=s.agentOwnerWorkspace()
 if !s.Config.SharedServerEnabled{return aiWorkspaceHash(workspace),nil}
 sharedID,err:=s.agentSharedIdentityProjectID();if err!=nil{return "",err}
 native,err:=patchtool.ReadProjectIdentity(workspace)
 if err!=nil&&!errors.Is(err,os.ErrNotExist){return "",err}
 // An uninitialized project may list an empty registry, but never inherits
 // an earlier project's registry or credential. Explicit PUT initializes it.
 payload,_:=json.Marshal([]string{"agent-shared-provider-v2",aiWorkspaceHash(workspace),sharedID,native.ID})
 digest:=sha256.Sum256(payload)
 return "shared-v2-"+hex.EncodeToString(digest[:]),nil
}
func(s *Server) agentProviderCredentialID(owner,provider string)(string,error){
 if !s.Config.SharedServerEnabled{return agentProviderSecretID(s.agentOwnerWorkspace(),owner,provider),nil}
 if !strings.HasPrefix(owner,"user:")||strings.TrimSpace(strings.TrimPrefix(owner,"user:"))==""{return "",errors.New("authenticated provider owner required")}
 if native,err:=patchtool.ReadProjectIdentity(s.agentOwnerWorkspace());err!=nil||native.ID==""{return "",errors.New("verified project identity required")}
 scope,err:=s.agentProviderProjectScope();if err!=nil{return "",err}
 return "ai/agent/"+scope+"/"+aiOwnerHash(owner)+"/"+provider,nil
}
func(s *Server) agentProviderGetKey(owner,provider string)([]byte,error){
 if s.ConnectionSecrets==nil{return nil,errors.New("encrypted credential store unavailable")}
 id,err:=s.agentProviderCredentialID(owner,provider);if err!=nil{return nil,err}
 return s.ConnectionSecrets.Get(id)
}
func(s *Server) agentProviderPutKey(owner,provider string,key []byte)error{
 if s.ConnectionSecrets==nil{return errors.New("encrypted credential store unavailable")}
 id,err:=s.agentProviderCredentialID(owner,provider);if err!=nil{return err}
 return s.ConnectionSecrets.Put(id,key)
}
func(s *Server) agentProviderDeleteKey(owner,provider string)error{
 if s.ConnectionSecrets==nil{return errors.New("encrypted credential store unavailable")}
 id,err:=s.agentProviderCredentialID(owner,provider);if err!=nil{return err}
 return s.ConnectionSecrets.Delete(id)
}
func(s *Server) agentSharedChatPrincipalAllowed(w http.ResponseWriter,r *http.Request)bool{
 if !s.Config.SharedServerEnabled{return true}
 p,ok:=PrincipalFromContext(r.Context())
 if !ok||p.UserID==""||p.ProjectID==""{sharedAuthError(w,identity.ErrUnauthenticated);return false}
 project,err:=s.agentSharedIdentityProjectID()
 if err!=nil{http.Error(w,"shared project unavailable",503);return false}
 if string(p.ProjectID)!=project{writePermissionDenied(w);return false}
 return true
}
func(s *Server) agentProviderPrincipalAllowed(w http.ResponseWriter,r *http.Request)bool{
 if !s.agentSharedChatPrincipalAllowed(w,r){return false}
 permission:=identity.PermissionSettingsWrite
 if r.Method==http.MethodGet{permission=identity.PermissionSettingsRead}
 return s.requireSharedActionPermission(w,r,permission,"agent.provider","personal_provider")
}
