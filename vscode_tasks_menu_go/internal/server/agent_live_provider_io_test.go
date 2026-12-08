package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
)

func TestAgentSharedProviderIORevocation(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	user, err := s.Identity.UserByUsername(ctx,"alice")
	if err != nil { t.Fatal(err) }
	project, err := s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID)
	if err != nil { t.Fatal(err) }
	member, err := s.Identity.ProjectMember(ctx,project.ID,user.ID)
	if err != nil { t.Fatal(err) }
	owner := "user:"+string(user.ID)

	// Simulate a blocked stream whose transport honors context cancellation.
	ioCtx, finish, err := s.beginAgentLiveIOWithInterval(ctx,owner,10*time.Millisecond,agentMessageIOPermissions()...)
	if err != nil { t.Fatal(err) }
	defer finish()
	member.Enabled = false
	if err = s.Identity.UpsertProjectMember(ctx,member); err != nil { t.Fatal(err) }
	select {
	case <-ioCtx.Done():
	case <-ctx.Done():
		t.Fatal("revoked in-flight transport was not cancelled")
	}
	var pe *agentchat.ProviderError
	if err = finish(); !errors.As(err,&pe) || pe.Code!="SHARED_AGENT_ACCESS_REVOKED" { t.Fatalf("unexpected cancellation: %v",err) }

	member.Enabled = true
	if err = s.Identity.UpsertProjectMember(ctx,member); err != nil { t.Fatal(err) }
	// A fast transport may return before the next poll: final verification is
	// still required. Never publish returned text or a reusable response ID.
	result, err := s.guardedAgentProviderCall(ctx,owner,agentMessageIOPermissions(),func(context.Context)(agentchat.ResponsesResult,error){
		if e := s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:project.ID,UserID:user.ID,PermissionID:identity.PermissionFilesRead,Effect:identity.PermissionDeny}); e!=nil { return agentchat.ResponsesResult{},e }
		return agentchat.ResponsesResult{Text:"synthetic withheld",ResponseID:"synthetic-id"},nil
	})
	if !errors.As(err,&pe) || pe.Code!="SHARED_AGENT_ACCESS_REVOKED" || !pe.Ambiguous || pe.Retryable || result.Text!="" || result.ResponseID!="" { t.Fatalf("revoked final response not withheld: %+v %v",result,err) }
	// Probe authority is independent of file-read permission.
	if err = s.agentLivePermissionAdmission(ctx,owner,agentProbeIOPermissions()...); err != nil { t.Fatal(err) }
	if err = s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:project.ID,UserID:user.ID,PermissionID:identity.PermissionSettingsWrite,Effect:identity.PermissionDeny}); err != nil { t.Fatal(err) }
	called := false
	_, err = s.guardedAgentProviderCall(ctx,owner,agentProbeIOPermissions(),func(context.Context)(agentchat.ResponsesResult,error){
		called=true
		return agentchat.ResponsesResult{},nil
	})
	if called || !errors.As(err,&pe) || pe.Code!="SHARED_AGENT_ACCESS_REVOKED" { t.Fatalf("revoked probe admitted: %v",err) }
}
