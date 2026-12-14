package server

import (
	"context"
	"errors"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

func TestSharedAdminReadAPIsNeverExposeCredentialHashes(t *testing.T) {
	s := sharedLoginTestServer(t)
	cookie := sharedAPILogin(t, s, "alice")
	for _, path := range []string{
		"/api/admin/users",
		"/api/admin/roles",
		"/api/admin/permissions",
		"/api/admin/sessions",
		"/api/admin/audit",
	} {
		response := sharedRequest(t, s, path, cookie)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
		}
		body := response.Body.String()
		if strings.Contains(body, "password_hash") || strings.Contains(body, "token_hash") || strings.Contains(body, cookie.Value) {
			t.Fatalf("%s exposed credential material: %s", path, body)
		}
	}
}

func TestSharedAdminAPIsStayUnavailableInLegacyMode(t *testing.T) {
	s := authTestServer()
	request := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	request.SetBasicAuth(s.Config.Username, s.Config.Password)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("legacy admin status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestSharedAdminCreatesProjectUserAndMembership(t *testing.T) {
	s := sharedLoginTestServer(t)
	cookie := sharedAPILogin(t, s, "alice")
	request := httptest.NewRequest(http.MethodPost, "https://taskdeck.test/api/admin/users", strings.NewReader(`{
		"username":"bob",
		"display_name":"Bob Developer",
		"password":"bob-private-password",
		"role_id":"system:viewer"
	}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create user status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "bob-private-password") || strings.Contains(recorder.Body.String(), "password_hash") || strings.Contains(recorder.Body.String(), "token_hash") {
		t.Fatalf("create response exposed credential material: %s", recorder.Body.String())
	}
	var response struct {
		User sharedAdminUserView `json:"user"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.User.Username != "bob" || response.User.RoleID != "system:viewer" || !response.User.UserEnabled || !response.User.MemberEnabled {
		t.Fatalf("unexpected created user: %+v", response.User)
	}
	user, err := s.Identity.UserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	verified, err := identity.VerifyPassword(context.Background(), "bob-private-password", user.PasswordHash)
	if err != nil || !verified {
		t.Fatalf("stored password verification=%v err=%v", verified, err)
	}
	project, err := s.Identity.ProjectByKey(context.Background(), s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := s.Identity.ProjectMember(context.Background(), project.ID, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if member.RoleID != "system:viewer" || !member.Enabled {
		t.Fatalf("unexpected membership: %+v", member)
	}
	events, err := s.Identity.ListAudit(context.Background(), identity.AuditQuery{ProjectID: project.ID, Action: "admin.user.create", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Result != "success" || events[0].ResourceID != string(user.ID) {
		t.Fatalf("missing create audit event: %+v", events)
	}

	duplicate := httptest.NewRequest(http.MethodPost, "https://taskdeck.test/api/admin/users", strings.NewReader(`{
		"username":"bob",
		"password":"another-private-password",
		"role_id":"system:viewer"
	}`))
	duplicate.Header.Set("Content-Type", "application/json")
	duplicate.AddCookie(cookie)
	duplicateRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(duplicateRecorder, duplicate)
	if duplicateRecorder.Code != http.StatusConflict {
		t.Fatalf("duplicate status=%d body=%s", duplicateRecorder.Code, duplicateRecorder.Body.String())
	}
}

func TestSharedAdminUpdatesProjectMembershipAccess(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bobID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectUser(ctx,
		identity.User{ID: bobID, Username: "bob", PasswordHash: alice.PasswordHash, Enabled: true, CreatedAt: now, UpdatedAt: now},
		identity.ProjectMember{ProjectID: project.ID, UserID: bobID, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now},
	); err != nil {
		t.Fatal(err)
	}
	bobCookie := sharedAPILogin(t, s, "bob")
	adminCookie := sharedAPILogin(t, s, "alice")

	request := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/users/access", strings.NewReader(`{
		"user_id":"`+string(bobID)+`",
		"role_id":"system:developer",
		"enabled":false
	}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(adminCookie)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("update access status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	member, err := s.Identity.ProjectMember(ctx, project.ID, bobID)
	if err != nil {
		t.Fatal(err)
	}
	if member.RoleID != "system:developer" || member.Enabled {
		t.Fatalf("unexpected updated membership: %+v", member)
	}
	bob, err := s.Identity.UserByID(ctx, bobID)
	if err != nil {
		t.Fatal(err)
	}
	if !bob.Enabled {
		t.Fatal("project membership update disabled the global user")
	}

	me := httptest.NewRequest(http.MethodGet, "https://taskdeck.test/api/auth/me", nil)
	me.AddCookie(bobCookie)
	meRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(meRecorder, me)
	if meRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("disabled member still authenticated: %d %s", meRecorder.Code, meRecorder.Body.String())
	}
	events, err := s.Identity.ListAudit(ctx, identity.AuditQuery{ProjectID: project.ID, UserID: alice.ID, Action: "admin.member.update", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Result != "success" || events[0].ResourceID != string(bobID) {
		t.Fatalf("missing membership audit event: %+v", events)
	}
}

func TestSharedAdminMemberPermissionOverridesTakeEffect(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bobID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectUser(ctx,
		identity.User{ID: bobID, Username: "bob", PasswordHash: alice.PasswordHash, Enabled: true, CreatedAt: now, UpdatedAt: now},
		identity.ProjectMember{ProjectID: project.ID, UserID: bobID, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now},
	); err != nil {
		t.Fatal(err)
	}
	adminCookie := sharedAPILogin(t, s, "alice")
	bobCookie := sharedAPILogin(t, s, "bob")

	setOverride := func(method, permission, effect string, want int) {
		t.Helper()
		body := `{"user_id":"`+string(bobID)+`","permission_key":"`+permission+`"`
		if method == http.MethodPut {
			body += `,"effect":"`+effect+`"`
		}
		body += `}`
		request := httptest.NewRequest(method, "https://taskdeck.test/api/admin/users/permission", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(adminCookie)
		recorder := httptest.NewRecorder()
		s.Handler().ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Fatalf("%s %s status=%d body=%s", method, permission, recorder.Code, recorder.Body.String())
		}
	}

	setOverride(http.MethodPut, identity.PermissionFilesRead, string(identity.PermissionDeny), http.StatusNoContent)
	setOverride(http.MethodPut, identity.PermissionSettingsWrite, string(identity.PermissionAllow), http.StatusNoContent)

	me := httptest.NewRequest(http.MethodGet, "https://taskdeck.test/api/auth/me", nil)
	me.AddCookie(bobCookie)
	meRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(meRecorder, me)
	if meRecorder.Code != http.StatusOK {
		t.Fatalf("current user status=%d body=%s", meRecorder.Code, meRecorder.Body.String())
	}
	var current sharedPrincipalResponse
	if err := json.Unmarshal(meRecorder.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	permissions := map[string]bool{}
	for _, key := range current.Permissions {
		permissions[key] = true
	}
	if permissions[identity.PermissionFilesRead] || !permissions[identity.PermissionSettingsWrite] {
		t.Fatalf("override permissions not applied: %v", current.Permissions)
	}

	setOverride(http.MethodDelete, identity.PermissionFilesRead, "", http.StatusNoContent)
	effective, err := s.Identity.EffectivePermissions(ctx, project.ID, bobID)
	if err != nil {
		t.Fatal(err)
	}
	if !effective[identity.PermissionFilesRead] {
		t.Fatalf("deleting DENY did not restore role permission: %v", effective)
	}
	events, err := s.Identity.ListAudit(ctx, identity.AuditQuery{ProjectID: project.ID, UserID: alice.ID, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var setCount, deleteCount int
	for _, event := range events {
		switch event.Action {
		case "admin.member_permission.set":
			setCount++
		case "admin.member_permission.delete":
			deleteCount++
		}
	}
	if setCount != 2 || deleteCount != 1 {
		t.Fatalf("unexpected permission audit counts set=%d delete=%d", setCount, deleteCount)
	}
}

func TestSharedAdminRevokesProjectMemberSession(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bobID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectUser(ctx,
		identity.User{ID: bobID, Username: "bob", PasswordHash: alice.PasswordHash, Enabled: true, CreatedAt: now, UpdatedAt: now},
		identity.ProjectMember{ProjectID: project.ID, UserID: bobID, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now},
	); err != nil {
		t.Fatal(err)
	}
	bobCookie := sharedAPILogin(t, s, "bob")
	adminCookie := sharedAPILogin(t, s, "alice")
	sessions, err := s.Identity.ListAuthSessions(ctx, identity.AuthSessionQuery{ProjectID: project.ID, UserID: bobID, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("bob session count=%d", len(sessions))
	}
	request := httptest.NewRequest(http.MethodDelete, "https://taskdeck.test/api/admin/sessions", strings.NewReader(`{"session_id":"`+string(sessions[0].ID)+`"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(adminCookie)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("revoke session status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	me := httptest.NewRequest(http.MethodGet, "https://taskdeck.test/api/auth/me", nil)
	me.AddCookie(bobCookie)
	meRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(meRecorder, me)
	if meRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session still authenticated: %d %s", meRecorder.Code, meRecorder.Body.String())
	}
	events, err := s.Identity.ListAudit(ctx, identity.AuditQuery{ProjectID: project.ID, UserID: alice.ID, Action: "admin.session.revoke", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Result != "success" || events[0].ResourceID != string(sessions[0].ID) {
		t.Fatalf("missing revoke audit event: %+v", events)
	}
}

func TestSharedAdminRejectsSelfAccessAndPermissionModification(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	cookie := sharedAPILogin(t, s, "alice")

	access := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/users/access", strings.NewReader(`{
		"user_id":"`+string(alice.ID)+`",
		"role_id":"system:viewer",
		"enabled":false
	}`))
	access.Header.Set("Content-Type", "application/json")
	access.AddCookie(cookie)
	accessRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(accessRecorder, access)
	if accessRecorder.Code != http.StatusConflict {
		t.Fatalf("self access status=%d body=%s", accessRecorder.Code, accessRecorder.Body.String())
	}

	override := httptest.NewRequest(http.MethodPut, "https://taskdeck.test/api/admin/users/permission", strings.NewReader(`{
		"user_id":"`+string(alice.ID)+`",
		"permission_key":"users.manage",
		"effect":"DENY"
	}`))
	override.Header.Set("Content-Type", "application/json")
	override.AddCookie(cookie)
	overrideRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(overrideRecorder, override)
	if overrideRecorder.Code != http.StatusConflict {
		t.Fatalf("self override status=%d body=%s", overrideRecorder.Code, overrideRecorder.Body.String())
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := s.Identity.ProjectMember(ctx, project.ID, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !member.Enabled || member.RoleID != "system:admin" {
		t.Fatalf("self modification changed membership: %+v", member)
	}
	effective, err := s.Identity.EffectivePermissions(ctx, project.ID, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !effective[identity.PermissionUsersManage] {
		t.Fatalf("self modification removed users.manage: %v", effective)
	}
}

func TestSharedAdminCustomRolesStayProjectScoped(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	cookie := sharedAPILogin(t, s, "alice")
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	other, err := s.Identity.EnsureProject(ctx, identity.Project{ID: "other-project", Key: "other-project", Enabled: true, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectRole(ctx, other.ID, identity.Role{ID: "custom:other", Name: "other-only"}); err != nil {
		t.Fatal(err)
	}

	create := httptest.NewRequest(http.MethodPost, "https://taskdeck.test/api/admin/roles", strings.NewReader(`{"name":"qa","description":"QA role"}`))
	create.Header.Set("Content-Type", "application/json")
	create.AddCookie(cookie)
	createRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(createRecorder, create)
	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create role status=%d body=%s", createRecorder.Code, createRecorder.Body.String())
	}
	var created struct {
		Role sharedAdminRoleView `json:"role"`
	}
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Role.ID == "" || created.Role.SystemRole || created.Role.Name != "qa" {
		t.Fatalf("unexpected created role: %+v", created.Role)
	}

	update := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/roles", strings.NewReader(`{
		"role_id":"`+string(created.Role.ID)+`",
		"permissions":["tasks.view","files.read","tasks.view"]
	}`))
	update.Header.Set("Content-Type", "application/json")
	update.AddCookie(cookie)
	updateRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(updateRecorder, update)
	if updateRecorder.Code != http.StatusNoContent {
		t.Fatalf("update role status=%d body=%s", updateRecorder.Code, updateRecorder.Body.String())
	}

	roles, err := s.Identity.ListProjectRoles(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var custom *identity.RoleDetails
	for i := range roles {
		if roles[i].ID == created.Role.ID {
			custom = &roles[i]
		}
		if roles[i].ID == "custom:other" {
			t.Fatalf("cross-project role leaked into current project: %+v", roles[i])
		}
	}
	if custom == nil || len(custom.Permissions) != 2 {
		t.Fatalf("custom role permissions not saved: %+v", custom)
	}

	systemUpdate := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/roles", strings.NewReader(`{"role_id":"system:admin","permissions":["tasks.view"]}`))
	systemUpdate.Header.Set("Content-Type", "application/json")
	systemUpdate.AddCookie(cookie)
	systemRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(systemRecorder, systemUpdate)
	if systemRecorder.Code != http.StatusConflict {
		t.Fatalf("system role update status=%d body=%s", systemRecorder.Code, systemRecorder.Body.String())
	}

	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	crossRole := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/users/access", strings.NewReader(`{
		"user_id":"`+string(alice.ID)+`",
		"role_id":"custom:other",
		"enabled":true
	}`))
	crossRole.Header.Set("Content-Type", "application/json")
	crossRole.AddCookie(cookie)
	crossRoleRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(crossRoleRecorder, crossRole)
	if crossRoleRecorder.Code != http.StatusConflict {
		t.Fatalf("self access guard should win before role scope check, status=%d", crossRoleRecorder.Code)
	}
}

func TestSharedAdminCannotRevokeAnotherProjectSession(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	projectA, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bobID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectUser(ctx,
		identity.User{ID: bobID, Username: "bob-cross-session", PasswordHash: alice.PasswordHash, Enabled: true, CreatedAt: now, UpdatedAt: now},
		identity.ProjectMember{ProjectID: projectA.ID, UserID: bobID, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now},
	); err != nil {
		t.Fatal(err)
	}
	projectB, err := s.Identity.EnsureProject(ctx, identity.Project{
		ID: "project-b-admin-session", Key: "project-b-admin-session",
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.UpsertProjectMember(ctx, identity.ProjectMember{
		ProjectID: projectB.ID, UserID: bobID, RoleID: "system:viewer",
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateAuthSession(ctx, identity.AuthSession{
		ID: "project-b-session", ProjectID: projectB.ID, UserID: bobID,
		TokenHash: "project-b-session-token-hash",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	adminCookie := sharedAPILogin(t, s, "alice")
	request := httptest.NewRequest(
		http.MethodDelete,
		"https://taskdeck.test/api/admin/sessions",
		strings.NewReader(`{"session_id":"project-b-session"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(adminCookie)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project revoke status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	session, err := s.Identity.AuthSessionByTokenHash(ctx, "project-b-session-token-hash")
	if err != nil {
		t.Fatal(err)
	}
	if session.RevokedAt != nil {
		t.Fatalf("project A admin revoked project B session: %+v", session)
	}
}

func TestSharedAdminCrossProjectResourcesStayIsolated(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	adminCookie := sharedAPILogin(t, s, "alice")
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	projectA, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	projectB, err := s.Identity.EnsureProject(ctx, identity.Project{
		ID: "isolated-project-b", Key: "isolated-project-b",
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	bobID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateUser(ctx, identity.User{
		ID: bobID, Username: "project-b-only-user", PasswordHash: alice.PasswordHash,
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.UpsertProjectMember(ctx, identity.ProjectMember{
		ProjectID: projectB.ID, UserID: bobID, RoleID: "system:viewer",
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Identity.CreateProjectRole(ctx, projectB.ID, identity.Role{
		ID: "custom:project-b-only", Name: "project-b-only-role",
	}); err != nil {
		t.Fatal(err)
	}
	auditID, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	projectBID := projectB.ID
	if err := s.Identity.AppendAudit(ctx, identity.AuditEvent{
		ID: auditID, Timestamp: now, UserID: &bobID, ProjectID: &projectBID,
		Action: "project-b.secret-event", Result: "success",
	}); err != nil {
		t.Fatal(err)
	}

	users := sharedRequest(t, s, "/api/admin/users", adminCookie)
	if users.Code != http.StatusOK {
		t.Fatalf("users status=%d body=%s", users.Code, users.Body.String())
	}
	if strings.Contains(users.Body.String(), "project-b-only-user") || strings.Contains(users.Body.String(), string(bobID)) {
		t.Fatalf("project B-only user leaked into project A users: %s", users.Body.String())
	}

	roles := sharedRequest(t, s, "/api/admin/roles", adminCookie)
	if roles.Code != http.StatusOK {
		t.Fatalf("roles status=%d body=%s", roles.Code, roles.Body.String())
	}
	if strings.Contains(roles.Body.String(), "project-b-only-role") || strings.Contains(roles.Body.String(), "custom:project-b-only") {
		t.Fatalf("project B-only role leaked into project A roles: %s", roles.Body.String())
	}

	audit := sharedRequest(t, s, "/api/admin/audit?user_id="+string(bobID), adminCookie)
	if audit.Code != http.StatusOK {
		t.Fatalf("audit status=%d body=%s", audit.Code, audit.Body.String())
	}
	if strings.Contains(audit.Body.String(), "project-b.secret-event") || strings.Contains(audit.Body.String(), string(auditID)) {
		t.Fatalf("project B audit leaked into project A audit: %s", audit.Body.String())
	}

	access := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/users/access", strings.NewReader(`{
		"user_id":"`+string(bobID)+`",
		"role_id":"system:viewer",
		"enabled":false
	}`))
	access.Header.Set("Content-Type", "application/json")
	access.AddCookie(adminCookie)
	accessRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(accessRecorder, access)
	if accessRecorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project member access status=%d body=%s", accessRecorder.Code, accessRecorder.Body.String())
	}

	override := httptest.NewRequest(http.MethodPut, "https://taskdeck.test/api/admin/users/permission", strings.NewReader(`{
		"user_id":"`+string(bobID)+`",
		"permission_key":"tasks.view",
		"effect":"DENY"
	}`))
	override.Header.Set("Content-Type", "application/json")
	override.AddCookie(adminCookie)
	overrideRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(overrideRecorder, override)
	if overrideRecorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project member permission status=%d body=%s", overrideRecorder.Code, overrideRecorder.Body.String())
	}

	roleUpdate := httptest.NewRequest(http.MethodPatch, "https://taskdeck.test/api/admin/roles", strings.NewReader(`{
		"role_id":"custom:project-b-only",
		"permissions":["tasks.view"]
	}`))
	roleUpdate.Header.Set("Content-Type", "application/json")
	roleUpdate.AddCookie(adminCookie)
	roleRecorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(roleRecorder, roleUpdate)
	if roleRecorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project role update status=%d body=%s", roleRecorder.Code, roleRecorder.Body.String())
	}

	memberB, err := s.Identity.ProjectMember(ctx, projectB.ID, bobID)
	if err != nil {
		t.Fatal(err)
	}
	if !memberB.Enabled || memberB.RoleID != "system:viewer" {
		t.Fatalf("project A mutation changed project B member: %+v", memberB)
	}
	effectiveB, err := s.Identity.EffectivePermissions(ctx, projectB.ID, bobID)
	if err != nil {
		t.Fatal(err)
	}
	if !effectiveB[identity.PermissionTasksView] {
		t.Fatalf("project A permission mutation changed project B permissions: %v", effectiveB)
	}
	if _, err := s.Identity.ProjectMember(ctx, projectA.ID, bobID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("project B-only user unexpectedly gained project A membership: %v", err)
	}
}


func TestSharedAuditTimelineFiltersUsernameResourceResultAndCursor(t *testing.T) {
	s := sharedLoginTestServer(t)
	cookie := sharedAPILogin(t, s, "alice")
	ctx := context.Background()
	alice, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil { t.Fatal(err) }
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil { t.Fatal(err) }
	projectID, userID := project.ID, alice.ID
	now := time.Now().UTC()
	for _, stamp := range []time.Time{now.Add(-time.Minute), now.Add(-2*time.Minute)} {
		id, err := identity.NewID()
		if err != nil { t.Fatal(err) }
		if err := s.Identity.AppendAudit(ctx, identity.AuditEvent{
			ID:id, Timestamp:stamp, UserID:&userID, ProjectID:&projectID,
			Action:"git.push", ResourceType:"git", ResourceID:"origin/main",
			Result:"success", ClientIP:"127.0.0.1", Details:"{}",
		}); err != nil { t.Fatal(err) }
	}
	otherID, err := identity.NewID()
	if err != nil { t.Fatal(err) }
	if err := s.Identity.AppendAudit(ctx, identity.AuditEvent{
		ID:otherID, Timestamp:now.Add(-30*time.Second), UserID:&userID, ProjectID:&projectID,
		Action:"file.write", ResourceType:"file", ResourceID:"README.md", Result:"success", Details:"{}",
	}); err != nil { t.Fatal(err) }

	path := "/api/admin/audit?user=alice&action=git.push&resource_type=git&resource_id=origin%2Fmain&result=success&limit=1"
	first := sharedRequest(t, s, path, cookie)
	if first.Code != http.StatusOK { t.Fatalf("first page status=%d body=%s", first.Code, first.Body.String()) }
	var firstPayload map[string]json.RawMessage
	if err := json.Unmarshal(first.Body.Bytes(), &firstPayload); err != nil { t.Fatal(err) }
	var firstEvents []sharedAdminAuditView
	if err := json.Unmarshal(firstPayload["events"], &firstEvents); err != nil { t.Fatal(err) }
	var nextBefore string
	if err := json.Unmarshal(firstPayload["next_before"], &nextBefore); err != nil { t.Fatal(err) }
	if len(firstEvents)!=1 || firstEvents[0].Username!="alice" || firstEvents[0].Action!="git.push" || firstEvents[0].ResourceID!="origin/main" {
		t.Fatalf("unexpected first page: %+v", firstEvents)
	}
	if nextBefore=="" { t.Fatal("bounded audit page did not expose next_before cursor") }

	second := sharedRequest(t, s, path+"&before="+nextBefore, cookie)
	if second.Code != http.StatusOK { t.Fatalf("second page status=%d body=%s", second.Code, second.Body.String()) }
	var secondPayload map[string]json.RawMessage
	if err := json.Unmarshal(second.Body.Bytes(), &secondPayload); err != nil { t.Fatal(err) }
	var secondEvents []sharedAdminAuditView
	if err := json.Unmarshal(secondPayload["events"], &secondEvents); err != nil { t.Fatal(err) }
	if len(secondEvents)!=1 || !secondEvents[0].Timestamp.Before(firstEvents[0].Timestamp) {
		t.Fatalf("cursor did not return older event: first=%+v second=%+v", firstEvents, secondEvents)
	}

	byID := sharedRequest(t, s, "/api/admin/audit?user="+string(alice.ID)+"&action=git.push&limit=10", cookie)
	if byID.Code != http.StatusOK || !strings.Contains(byID.Body.String(), "git.push") {
		t.Fatalf("user-id filter failed status=%d body=%s", byID.Code, byID.Body.String())
	}
}

// A project administrator registers the canonical remote of the project. The
// registry lives in the shared identity database, so the source of authority
// is not a workspace file, and only an allowlisted transport is accepted.
func TestCanonicalRemoteAdminRegistersProjectRemote(t *testing.T) {
	s := sharedLoginTestServer(t)
	cookie := sharedAPILogin(t, s, "alice")
	request := func(method string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body *strings.Reader
		if payload != nil {
			encoded, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			body = strings.NewReader(string(encoded))
		} else {
			body = strings.NewReader("")
		}
		req := httptest.NewRequest(method, "https://taskdeck.test/api/agent/runs/canonical-remotes", body)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	registered := request(http.MethodPost, map[string]any{
		"id": "origin", "url": "https://git.example.invalid/team/repo.git",
	})
	if registered.Code != http.StatusCreated {
		t.Fatalf("register canonical remote status=%d body=%s", registered.Code, registered.Body.String())
	}
	listed := request(http.MethodGet, nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), "https://git.example.invalid/team/repo.git") {
		t.Fatalf("list canonical remotes status=%d body=%s", listed.Code, listed.Body.String())
	}
	// A local file path, an arbitrary scheme, a transport helper and a
	// credential-bearing URL are all refused and never reach the registry.
	for _, unsafe := range []string{
		"/var/lib/repos/remote.git",
		"file:///var/lib/repos/remote.git",
		"git://git.example.invalid/team/repo.git",
		"ext::sh -c 'touch /tmp/pwn'",
		"https://user:secret@git.example.invalid/team/repo.git",
	} {
		refused := request(http.MethodPost, map[string]any{"id": "unsafe", "url": unsafe})
		if refused.Code != http.StatusBadRequest {
			t.Errorf("unsafe canonical remote %q accepted: status=%d body=%s", unsafe, refused.Code, refused.Body.String())
		}
	}
	after := request(http.MethodGet, nil)
	if strings.Contains(after.Body.String(), "unsafe") {
		t.Fatalf("refused canonical remote reached the registry: %s", after.Body.String())
	}
	if strings.Contains(after.Body.String(), "secret") {
		t.Fatalf("canonical remote listing exposed a credential: %s", after.Body.String())
	}
}

// A member without project.admin must not be able to register or read the
// canonical remote registry of the project.
func TestCanonicalRemoteAdminRequiresProjectAdmin(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	admin, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	memberID := identity.ID("canonical-member")
	if err := s.Identity.CreateProjectUser(ctx, identity.User{
		ID: memberID, Username: "canonical-member", PasswordHash: admin.PasswordHash,
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}, identity.ProjectMember{
		ProjectID: project.ID, UserID: memberID, RoleID: "system:developer",
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	cookie := sharedAPILogin(t, s, "canonical-member")
	encoded, err := json.Marshal(map[string]any{
		"id": "origin", "url": "https://git.example.invalid/team/repo.git",
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://taskdeck.test/api/agent/runs/canonical-remotes", strings.NewReader(string(encoded)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin canonical remote register status=%d body=%s", rec.Code, rec.Body.String())
	}
	remotes, err := s.Identity.ListCanonicalRemotes(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(remotes) != 0 {
		t.Fatalf("non-admin registration reached the canonical remote registry: %+v", remotes)
	}
}
