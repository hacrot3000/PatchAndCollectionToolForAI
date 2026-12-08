package server

import (
	"context"
	"errors"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentSharedStatelessWireFence(t *testing.T) {
	s:=sharedLoginTestServer(t)
	calls:=0
	s.AgentChatCall=func(context.Context,agentchat.ProviderConfig,string,[]byte)(agentchat.ResponsesResult,error){
		calls++
		return agentchat.ResponsesResult{},nil
	}
	p:=agentProviderFixture()
	for _,body:=range []string{
		`{"model":"fixture","previous_response_id":"foreign"}`,
		`{"model":"fixture","conversation":"foreign"}`,
		`{"model":"fixture","conversation":{"id":"foreign"}}`,
		`{"model":"fixture","store":true}`,
		`{"model":"fixture","store":null}`,
		`null`,
	}{
		if agentSharedStatelessPayload([]byte(body)){t.Fatalf("accepted unsafe shared payload %s",body)}
		_,err,_:=s.agentChatProviderWithRetry(context.Background(),"user:synthetic","",p,"synthetic-key",[]byte(body))
		var pre *agentProviderPreEgressError
		if !errors.As(err,&pre)||pre.code!="SHARED_STATEFUL_CONTEXT_BLOCKED"{t.Fatalf("wrong pre-egress result: %v",err)}
	}
	if calls!=0{t.Fatal("stateful payload crossed transport")}
	for _,body:=range []string{`{"model":"fixture","store":false}`,`{"model":"fixture","messages":[]}`}{
		if !agentSharedStatelessPayload([]byte(body)){t.Fatal("valid stateless payload rejected")}
	}
}
