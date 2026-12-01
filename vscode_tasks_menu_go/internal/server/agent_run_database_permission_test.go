package server

import (
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestAgentRunDatabasePermissionPublicGateRemainsOff(t *testing.T) {
 s:=&Server{}
 r:=httptest.NewRequest(http.MethodPost,"/api/agent/runs/r/tools/c/database-permission",nil)
 w:=httptest.NewRecorder()
 s.agentRunDatabasePermissionAPI(w,r,"local","r","c",agentRunDatabaseToolsEnabled)
 if w.Code!=http.StatusForbidden{t.Fatalf("unverified Run Manager permission route exposed: %d",w.Code)}
}
