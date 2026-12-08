package server

import (
 "encoding/json"
 "errors"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// Opaque namespace for internal reference lookups; do not alter the real
// owner used by journals, provider credentials, or browser authentication.
func(s *Server) agentArtifactOwnerScope(owner string)(string,error){
 if !s.Config.SharedServerEnabled{return owner,nil}
 if id,ok:=strings.CutPrefix(owner,"user:");!ok||id==""{return "",errors.New("shared artifact owner unavailable")}
 scope,err:=s.agentProviderProjectScope();if err!=nil{return "",err}
 raw,_:=json.Marshal([]string{"taskdeck-artifact-owner-v1",scope,owner})
 return "shared-artifact:"+agentchat.BodyDigest(raw),nil
}

// Broker metadata uses RBAC project identity, not the native project UUID.
// Shared filesystem history alone cannot prove which tenant ran a package.
func(s *Server) agentNativePatchEvidenceMetadataAllowed(owner,id string,meta session.Metadata)bool{
 if !s.Config.SharedServerEnabled{return true}
 user,ok:=strings.CutPrefix(owner,"user:")
 if !ok||user==""||id==""||meta.ID!=id||meta.OwnerUserID!=user||!strings.EqualFold(meta.Kind,"patch")||meta.Cwd==""||filepath.Clean(meta.Cwd)!=filepath.Clean(s.Workspace){return false}
 project,err:=s.agentSharedIdentityProjectID()
 return err==nil&&project!=""&&meta.ProjectID==project
}
