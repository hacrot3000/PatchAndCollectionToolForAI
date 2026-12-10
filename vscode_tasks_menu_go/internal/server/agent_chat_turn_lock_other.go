//go:build !linux && !darwin

package server

// Unsupported platforms retain in-process turn serialization only, matching
// the Agent journal's non-Unix lock fallback. Do not run multiple TaskDeck
// daemons over a shared Agent state directory on these platforms.
func acquireAgentTurnOSLock(workspace,id string)(func(),error){
 return acquireAgentTurnOSLockInScope(workspace,aiWorkspaceHash(workspace),id)
}

func acquireAgentTurnOSLockInScope(workspace,scope,id string)(func(),error){
 return func(){},nil
}


// As with Agent journal leases, only one daemon may use the same local
// state directory on unsupported platforms. Server mutex still serializes.
func acquirePrivateTaskHistoryLock(dir string)(func(),error){return func(){},nil}
