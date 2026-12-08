package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentTenantAffinitySameNativeProject(t *testing.T) {
	s:=sharedLoginTestServer(t)
	native,err:=patchtool.EnsureProjectIdentity(s.Workspace)
	if err!=nil{t.Fatal(err)}
	now:=time.Now()
	project,err:=s.Identity.EnsureProject(context.Background(),identity.Project{ID:"affinity-other",Key:"affinity-other",DisplayName:"Other",Enabled:true,CreatedAt:now,UpdatedAt:now})
	if err!=nil{t.Fatal(err)}
	other:=authTestServer()
	other.Workspace=s.Workspace;other.Config=s.Config;other.Config.SharedProjectID=project.Key;other.Identity=s.Identity
	p:=agentProviderFixture()
	p.CacheAffinity="both"
	x,err:=agentchat.NewSession("user:synthetic",s.Workspace,native.ID,p.ID,p.Models[0].ID,agentchat.Stateless)
	if err!=nil{t.Fatal(err)}
	model:=p.Models[0].ID
	a,err:=s.agentScopedProviderAffinity(x,p,model,"same-key");if err!=nil{t.Fatal(err)}
	b,err:=other.agentScopedProviderAffinity(x,p,model,"same-key");if err!=nil{t.Fatal(err)}
	again,err:=s.agentScopedProviderAffinity(x,p,model,"same-key");if err!=nil{t.Fatal(err)}
	rotated,err:=s.agentScopedProviderAffinity(x,p,model,"different-key");if err!=nil{t.Fatal(err)}
	x2:=x;x2.Owner="user:other"
	owner,err:=s.agentScopedProviderAffinity(x2,p,model,"same-key");if err!=nil{t.Fatal(err)}
	if len(a)!=64||a!=again||a==b||a==rotated||a==owner||a==agentchat.ProviderAffinityKey(x,p,model){t.Fatal("tenant, owner or credential affinity collision")}
	body,_:=json.Marshal(map[string]string{"prompt_cache_key":a})
	if !agentSharedAffinityPayloadMatches(body,a)||agentSharedAffinityPayloadMatches(body,b)||agentSharedAffinityPayloadMatches(body,rotated){t.Fatal("immutable cache payload admission failed")}
	if !agentSharedAffinityPayloadMatches([]byte(`{"model":"fixture"}`),a){t.Fatal("optional wire key should not be required")}
	local:=authTestServer()
	key,err:=local.agentScopedProviderAffinity(x,p,model,"same-key")
	if err!=nil||key!=agentchat.ProviderAffinityKey(x,p,model){t.Fatal("local affinity changed")}
}
