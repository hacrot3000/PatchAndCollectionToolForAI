package server

import (
	"encoding/json"
	"errors"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Domain-separated opaque routing key. The verified RBAC project is part of
// scope even when two projects share the exact native workspace and UUID.
func agentTenantAffinityKey(scope, base, credentialFingerprint string) string {
	if scope==""||base==""||credentialFingerprint==""{return ""}
	raw,_:=json.Marshal([]string{"taskdeck-tenant-affinity-v1",scope,base,credentialFingerprint})
	return agentchat.BodyDigest(raw)
}
func(s *Server) agentScopedProviderAffinity(x agentchat.Session,p agentchat.ProviderConfig,model,credential string)(string,error){
	base:=agentchat.ProviderAffinityKey(x,p,model)
	if !s.Config.SharedServerEnabled{return base,nil}
	scope,err:=s.agentProviderProjectScope()
	if err!=nil{return "",err}
	if base==""||credential==""{return "",errors.New("tenant affinity binding unavailable")}
	return agentTenantAffinityKey(scope,base,agentchat.RunCredentialFingerprint([]byte(credential))),nil
}

// Never rewrite immutable PREPARED bytes to migrate a routing key. Old
// mismatching keys require a fresh explicitly authorized turn instead.
func agentSharedAffinityPayloadMatches(payload []byte,expected string)bool{
	var v map[string]json.RawMessage
	if json.Unmarshal(payload,&v)!=nil{return false}
	raw,ok:=v["prompt_cache_key"]
	if !ok{return true}
	var key string
	return expected!=""&&json.Unmarshal(raw,&key)==nil&&key==expected
}
