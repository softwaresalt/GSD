package shipmentclose

import "github.com/softwaresalt/GSD/internal/backlogexec"

// ResolvedBinary describes the resolved backlogit executable and its digest.
type ResolvedBinary = backlogexec.ResolvedBinary

// ResolveWorkspaceBacklogit finds and pins the workspace-owned Backlogit executable.
func ResolveWorkspaceBacklogit(workspace string) (ResolvedBinary, error) {
	return backlogexec.ResolveWorkspaceBacklogit(workspace)
}

// ResolveConfiguredWorkspaceBacklogit requires an explicit workspace
// Backlogit declaration before resolving the pinned executable.
func ResolveConfiguredWorkspaceBacklogit(workspace string) (ResolvedBinary, error) {
	return backlogexec.ResolveConfiguredWorkspaceBacklogit(workspace)
}
