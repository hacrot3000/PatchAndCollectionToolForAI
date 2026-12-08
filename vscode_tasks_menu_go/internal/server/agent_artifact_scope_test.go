package server

import (
 "context"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

func TestSharedAgentArtifactScopeAndNativeEvidence(t *testing.T){
 s:=sharedLoginTestServer(t)
 if _,err:=patchtool.EnsureProjectIdentity(s.Workspace);err!=nil{t.Fatal(err)}
 ctx:=context.Background()
 u,err:=s.Identity.UserByUsername(ctx,"alice");if err!=nil{t.Fatal(err)}
 p,err:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID);if err!=nil{t.Fatal(err)}
 now:=time.Now()
 p2,err:=s.Identity.EnsureProject(ctx,identity.Project{ID:"artifact-other",Key:"artifact-other",DisplayName:"Other",Enabled:true,CreatedAt:now,UpdatedAt:now});if err!=nil{t.Fatal(err)}
 other:=authTestServer()
 other.Workspace=s.Workspace;other.Config=s.Config;other.Config.SharedProjectID=p2.Key;other.Identity=s.Identity
 owner:="user:"+string(u.ID)
 a,err:=s.agentUCERegistryLookupScope(owner,"same-session");if err!=nil{t.Fatal(err)}
 b,err:=other.agentUCERegistryLookupScope(owner,"same-session");if err!=nil{t.Fatal(err)}
 again,err:=s.agentUCERegistryLookupScope(owner,"same-session");if err!=nil{t.Fatal(err)}
 if a.Owner==b.Owner||a.Owner==owner||a!=again||a.ProjectID!=b.ProjectID||a.Workspace!=b.Workspace{t.Fatal("artifact owner namespace not tenant-bound or unstable")}
 if _,err=s.agentArtifactOwnerScope("local");err==nil{t.Fatal("shared local fallback admitted")}
 meta:=session.Metadata{ID:"native-a",OwnerUserID:string(u.ID),ProjectID:string(p.ID),Kind:"patch",Cwd:s.Workspace,Status:"exited"}
 if !s.agentNativePatchEvidenceMetadataAllowed(owner,meta.ID,meta){t.Fatal("own native evidence rejected")}
 if other.agentNativePatchEvidenceMetadataAllowed(owner,meta.ID,meta)||s.agentNativePatchEvidenceMetadataAllowed("user:other",meta.ID,meta)||s.agentNativePatchEvidenceMetadataAllowed(owner,"wrong-id",meta){t.Fatal("foreign native evidence admitted")}
 meta.ProjectID=""
 if s.agentNativePatchEvidenceMetadataAllowed(owner,meta.ID,meta){t.Fatal("unscoped native evidence admitted")}
 local:=authTestServer()
 if k,err:=local.agentArtifactOwnerScope("local");err!=nil||k!="local"{t.Fatal("local scope changed")}
}
