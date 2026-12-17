package server

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

func TestExternalEngineDefaultDisabledWithoutHost(t *testing.T){
 s:=&Server{}
 r:=httptest.NewRequest(http.MethodGet,"/api/agent/engines",nil);w:=httptest.NewRecorder();s.agentEnginesAPI(w,r)
 if w.Code!=200||!strings.Contains(w.Body.String(),`"default_engine":"taskdeck-native"`)||!strings.Contains(w.Body.String(),`"id":"opencode","enabled":false`){t.Fatalf("discovery %d %s",w.Code,w.Body.String())}
 r=httptest.NewRequest(http.MethodPost,taskdeckbridge.ExternalPrefix+"ext_1234567890123456",strings.NewReader(`{"engine":"opencode"}`));w=httptest.NewRecorder();s.agentExternalConversationAPI(w,r);if w.Code!=503{t.Fatal(w.Code)}
}
