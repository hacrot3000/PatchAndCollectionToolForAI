package agentrun

import (
	"context"
	"errors"
	"fmt"
)

// RegisterExistingTreeSpec carries host-layout and approval metadata for WS-03.04.
type RegisterExistingTreeSpec struct {
	Layout         OwnerGitLayout
	ApprovedAttach bool
	Mode           OwnerWorkspaceMode
}

// DecideRegisterExistingTree enforces existing-tree registration policy.
func DecideRegisterExistingTree(ctx context.Context, ownerRoot, executionPath string, strictBinding bool, spec RegisterExistingTreeSpec) error {
	if spec.Mode != "" {
		if err := spec.Mode.Validate(); err != nil {
			return err
		}
	}
	canonical, err := canonicalDirectory(executionPath)
	if err != nil {
		return err
	}
	if samePath(canonical, ownerRoot) {
		return errors.New("existing tree registration cannot target the owner root")
	}
	hostManaged, err := spec.Layout.ContainsHostManagedTreePath(canonical)
	if err != nil {
		return err
	}
	if strictBinding && !hostManaged && !spec.ApprovedAttach {
		return errors.New("shared registry refuses non-host-managed existing tree attach")
	}
	if !hostManaged && !spec.ApprovedAttach {
		return errors.New("arbitrary worktree attach is not allowed without host-managed path or explicit approval")
	}
	if hostManaged {
		if err := VerifyOwnerGitWorktreeBacklink(canonical, spec.Layout); err != nil {
			return fmt.Errorf("existing tree git backlink: %w", err)
		}
	}
	ownerCommon, err := gitCommonDir(ctx, ownerRoot)
	if err != nil {
		return err
	}
	if err := VerifyOwnerGitCommonDir(ctx, canonical, ownerCommon); err != nil {
		return err
	}
	return nil
}

// RegisterExisting binds a host-managed or explicitly approved execution tree in strict mode.
func (r *WorkspaceRegistry) RegisterExisting(ctx context.Context, executionPath, projectID, conversationID, runID, providerRef string, permissionScope []string, spec RegisterExistingTreeSpec, intents ...IntentRecord) (WorkspaceBinding, error) {
	execution, err := canonicalDirectory(executionPath)
	if err != nil {
		return WorkspaceBinding{}, err
	}
	if err := DecideRegisterExistingTree(ctx, r.root, execution, r.strictBinding, spec); err != nil {
		return WorkspaceBinding{}, err
	}
	if len(intents) == 0 {
		intents = []IntentRecord{{Kind: "create", State: "recorded"}}
	} else if len(intents) == 1 {
		intents[0].Kind = "create"
	}
	return r.Register(ctx, execution, projectID, conversationID, runID, providerRef, permissionScope, intents...)
}
