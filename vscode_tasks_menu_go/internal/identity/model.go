package identity

import (
	"context"
	"time"
)

// ID is an opaque stable identifier. Callers must not derive authorization
// decisions from workspace paths, ports, usernames or other mutable metadata.
type ID string

type User struct {
	ID                ID
	Username          string
	DisplayName       string
	PasswordHash      string
	Enabled           bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
	LastLoginAt       *time.Time
	PasswordChangedAt *time.Time
}

type Project struct {
	ID          ID
	Key         string
	DisplayName string
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Role struct {
	ID          ID
	Name        string
	Description string
	SystemRole  bool
}

type Permission struct {
	ID          ID
	Key         string
	Description string
}

type ProjectMember struct {
	ProjectID ID
	UserID    ID
	RoleID    ID
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ProjectMemberDetails struct {
	ProjectID           ID
	UserID              ID
	Username            string
	DisplayName         string
	UserEnabled         bool
	MemberEnabled       bool
	RoleID              ID
	RoleName            string
	UserCreatedAt       time.Time
	UserUpdatedAt       time.Time
	MemberCreatedAt     time.Time
	MemberUpdatedAt     time.Time
	LastLoginAt         *time.Time
	PasswordChangedAt   *time.Time
	PermissionOverrides map[string]PermissionEffect
}

type RoleDetails struct {
	Role
	Permissions []string
}

type AuthSessionQuery struct {
	ProjectID      ID
	UserID         ID
	IncludeRevoked bool
	Limit          int
}

type PermissionEffect string

const (
	PermissionAllow PermissionEffect = "ALLOW"
	PermissionDeny  PermissionEffect = "DENY"
)

type MemberPermission struct {
	ProjectID    ID
	UserID       ID
	PermissionID ID
	Effect       PermissionEffect
}

type AuthSession struct {
	ID             ID
	ProjectID      ID
	UserID         ID
	TokenHash      string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	LastSeenAt     time.Time
	RevokedAt      *time.Time
	ClientMetadata string
}

type AuditEvent struct {
	ID           ID
	Timestamp    time.Time
	UserID       *ID
	ProjectID    *ID
	Action       string
	ResourceType string
	ResourceID   string
	Result       string
	ClientIP     string
	Details      string
}

// CanonicalRemote is one admin-registered canonical Git remote of a project.
// The identifier is opaque and the URL is validated against an allowlisted
// transport before it is stored, so a credential is never part of it and a
// local path or a transport helper can never be registered.
type CanonicalRemote struct {
	ProjectID ID
	ID        string
	URL       string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CanonicalRemoteStore persists the canonical remotes of a project. The
// registry is project-scoped and lives in the shared identity database, so a
// workspace user cannot edit the source of authority.
type CanonicalRemoteStore interface {
	UpsertCanonicalRemote(ctx context.Context, remote CanonicalRemote) error
	ListCanonicalRemotes(ctx context.Context, projectID ID) ([]CanonicalRemote, error)
	DeleteCanonicalRemote(ctx context.Context, projectID ID, id string) error
}

type AuditQuery struct {
	ProjectID    ID
	UserID       ID
	Action       string
	ResourceType string
	ResourceID   string
	Result       string
	Before       *time.Time
	Limit        int
}

// Principal is the request-scoped identity/authorization projection consumed by
// HTTP handlers. Permissions are project-scoped and already resolved.
type Principal struct {
	UserID      ID
	Username    string
	ProjectID   ID
	ProjectKey  string
	RoleID      ID
	Restricted  bool
	Permissions map[string]bool
}

func (p Principal) Allowed(permission string) bool {
 if !KnownPermission(permission) || p.Permissions==nil || !p.Permissions[permission] { return false }
 // Even a buggy caller passing an overprivileged map cannot lift the
 // fixed restricted-role authorization boundary.
 if p.Restricted || p.RoleID==RestrictedDeveloperRoleID {
  for _,allowed:=range RestrictedDeveloperPermissions() {
   if permission==allowed {return true}
  }
  return false
 }
 return true
}
