package runtimehost

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
)
func TestProcessIdentityRejectsAmbiguousTransport(t *testing.T){
 i:=LaunchIntent{Key:strings.Repeat("a",64),LaunchID:strings.Repeat("b",32),RuntimeID:"r",Generation:1,Version:"2.5.1",BinarySHA256:strings.Repeat("c",64)}
 p:=ProcessIdentity{PID:100,StartMarker:"start",Version:i.Version,BinarySHA256:i.BinarySHA256,Endpoint:"http://127.0.0.1:1234"}
 if !validProcess(i,p){t.Fatal("legacy loopback identity invalid")}
 p.NativePID=2;if validProcess(i,p){t.Fatal("unverified TCP namespace mapping")}
 p.Unix=v2.UnixEndpoint{Path:"/tmp/td-test.sock",PeerPID:101,PeerUID:1000};if validProcess(i,p){t.Fatal("ambiguous transport")}
 p.Endpoint="";if v2.ValidUnixEndpoint(p.Unix)&&!validProcess(i,p){t.Fatal("valid unix metadata rejected")}
 p.Unix.PeerPID=0;if validProcess(i,p){t.Fatal("missing peer identity")}
}
