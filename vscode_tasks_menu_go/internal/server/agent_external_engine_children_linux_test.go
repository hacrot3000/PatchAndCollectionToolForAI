//go:build linux && (amd64 || arm64)

package server

import (
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
)
func TestLocalExternalChildTreeAndTerminalWitnesses(t *testing.T){
 ref:=agentengine.SessionRef{ExternalID:"ses_root"}
 tree:=[]agentengine.ChildSession{{ID:"ses_one",ParentID:ref.ExternalID,Status:agentengine.Running},{ID:"ses_two",ParentID:"ses_one",Status:agentengine.Running}}
 if e:=validateLocalChildTree(ref,tree,2);e!=nil{t.Fatal(e)}
 if e:=validateLocalChildTree(ref,tree,1);e==nil{t.Fatal("child budget bypass")}
 tree[1].ParentID="ses_other";if e:=validateLocalChildTree(ref,tree,2);e==nil{t.Fatal("foreign parent")}
 tree[1].ParentID="ses_one";tree[0].ParentID="ses_two";if e:=validateLocalChildTree(ref,tree,2);e==nil{t.Fatal("cycle")}
 tree[0].ParentID=ref.ExternalID
 w:=[]v2.TerminalWitness{{SessionID:ref.ExternalID},{SessionID:"ses_one",UserMessageID:"msg_1",IdleMessageID:"msg_2",Outcome:"succeeded",Created:1},{SessionID:"ses_two",UserMessageID:"msg_3",IdleMessageID:"msg_4",Outcome:"interrupted",Created:2}}
 if e:=validateLocalChildWitnesses(ref,w,tree);e==nil{t.Fatal("active child terminal")}
 for i:=range tree{tree[i].Status=agentengine.Idle}
 if e:=validateLocalChildWitnesses(ref,w,tree);e!=nil{t.Fatal(e)}
 if e:=validateLocalChildWitnesses(ref,w[:2],tree);e==nil{t.Fatal("missing child")}
 w[2].SessionID="ses_one";if e:=validateLocalChildWitnesses(ref,w,tree);e==nil{t.Fatal("duplicate witness")}
}
