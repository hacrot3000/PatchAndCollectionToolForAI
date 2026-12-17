package server

import(
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
func TestExternalMCPCapabilityGrantExactResources(t *testing.T){
 ref:=gateRef(t.TempDir(),"one")
 grant:=ExternalMCPCapabilityGrant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration,Tools:map[string][]string{"project_info":nil,"database_query":{"read-db"},"list_ssh_profiles":{"profile-a"}}}
 pin,e:=externalMCPGrantPin(grant,false);if e!=nil||len(pin)!=64{t.Fatal(pin,e)}
 if !externalMCPResourceAllowed(grant,"database_query","read-db")||externalMCPResourceAllowed(grant,"database_query","write-db")||externalMCPResourceAllowed(grant,"database_execute","read-db"){t.Fatal("resource policy bypass")}
 grant.Tools["database_query"]=[]string{"*"};if _,e=externalMCPGrantPin(grant,false);e==nil{t.Fatal("wildcard")}
 grant.Tools["database_query"]=[]string{"other"};next,e:=externalMCPGrantPin(grant,false);if e!=nil||pin==next{t.Fatal("grant change did not invalidate pin")}
 grant.Tools["ssh_execute"]=[]string{"profile-a"};if _,e=externalMCPGrantPin(grant,false);e==nil{t.Fatal("SSH without settlement verifier")}
 if _,e=externalMCPGrantPin(grant,true);e!=nil{t.Fatal(e)}
 req:=agentengine.MCPRequest{OperationID:"tdmcp_"+strings.Repeat("a",64),Tool:"database_query",Arguments:[]byte(`{"profile_id":"other","query":"SELECT 1"}`)}
 if id,e:=externalMCPPolicyResource(req);e!=nil||id!="other"{t.Fatal(id,e)}
 req.Tool="database_execute";if _,e=externalMCPPolicyResource(req);e==nil{t.Fatal("unimplemented tool")}
}
