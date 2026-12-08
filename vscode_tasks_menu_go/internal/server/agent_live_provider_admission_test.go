package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentSharedProviderAdmissionRevocation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	user, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil { t.Fatal(err) }
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil { t.Fatal(err) }
	member, err := s.Identity.ProjectMember(ctx, project.ID, user.ID)
	if err != nil { t.Fatal(err) }
	owner := "user:" + string(user.ID)
	if err = s.agentLiveProviderAdmission(ctx, owner); err != nil { t.Fatal(err) }
	native, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil { t.Fatal(err) }
	p := agentProviderFixture()
	store, err := s.agentChatStore()
	if err != nil { t.Fatal(err) }
	x, err := agentchat.NewSession(owner, s.Workspace, native.ID, p.ID, p.Models[0].ID, agentchat.Stateless)
	if err != nil { t.Fatal(err) }
	x.RetryMode = agentchat.RetryUnlimited
	x, err = store.Save(x, 0)
	if err != nil { t.Fatal(err) }
	calls, waits := 0, 0
	s.AgentChatCall = func(context.Context, agentchat.ProviderConfig, string, []byte) (agentchat.ResponsesResult, error) {
		calls++
		return agentchat.ResponsesResult{}, &agentchat.ProviderError{Code:"HTTP_503", HTTPStatus:503, Retryable:true}
	}
	_, err, _ = s.agentChatProviderWithRetryUsingWait(ctx, owner, x.ID, p, "synthetic-key", []byte(`{"model":"fixture","input":"synthetic"}`), func(context.Context,time.Duration) error {
		waits++
		member.Enabled = false
		return s.Identity.UpsertProjectMember(ctx, member)
	})
	var pre *agentProviderPreEgressError
	if !errors.As(err,&pre) || pre.code!="SHARED_AGENT_ACCESS_REVOKED" || calls!=1 || waits!=1 {
		t.Fatalf("revoked retry not blocked: calls=%d waits=%d err=%v",calls,waits,err)
	}
	resolver := ownerAgentRunProviderResolver{server:s,owner:owner}
	var pe *agentchat.ProviderError
	if err = resolver.AdmitProviderAttempt(ctx,agentchat.RunSpec{}); !errors.As(err,&pe) || pe.Code!="SHARED_AGENT_ACCESS_REVOKED" {
		t.Fatalf("Unified admission did not reject revoked member: %v",err)
	}
	member.Enabled = true
	if err = s.Identity.UpsertProjectMember(ctx,member); err != nil { t.Fatal(err) }
	if err = s.agentLiveProviderAdmission(ctx,owner); err != nil { t.Fatal(err) }
	if err = s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:project.ID,UserID:user.ID,PermissionID:identity.PermissionFilesRead,Effect:identity.PermissionDeny}); err != nil { t.Fatal(err) }
	if err = s.agentLiveProviderAdmission(ctx,owner); !errors.As(err,&pe) || pe.Code!="SHARED_AGENT_ACCESS_REVOKED" { t.Fatalf("revoked file read admitted: %v",err) }
	if err = s.agentLiveProviderAdmission(ctx,"local"); err == nil { t.Fatal("shared local owner admitted") }
}
