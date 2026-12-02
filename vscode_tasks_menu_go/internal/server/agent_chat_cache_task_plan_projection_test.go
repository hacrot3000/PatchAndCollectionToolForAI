package server

import (
 "encoding/json"
 "fmt"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentCacheLegacyTaskPlanAvoidsDuplicateNextStep(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","legacy")
 acceptance:=strings.Repeat("unique acceptance evidence ",20)
 plan:=&agentchat.TaskPlan{Goal:"fixture owner goal",State:"active",Steps:[]agentchat.TaskPlanStep{
  {ID:"done",Title:"finished step",Status:"done",Acceptance:"done receipt"},
  {ID:"next",Title:"unique next title",Status:"active",Acceptance:acceptance},
 }}
 for i:=1;i<=8;i++{
  plan.Steps=append(plan.Steps,agentchat.TaskPlanStep{ID:fmt.Sprintf("future-%d",i),Title:fmt.Sprintf("future title %d",i),Status:"pending",Acceptance:fmt.Sprintf("future criterion %d",i)})
 }
 x:=agentchat.Session{Owner:"local",ProjectID:"project",TaskPlan:plan}
 stable,current:=agentChatInstructionsWithAutomationParts(x,true,"fixture")
 if strings.Count(current,acceptance)!=1||strings.Count(current,"unique next title")!=1||
  !strings.Contains(current,"NEXT PLANNED STEP: next (unique next title). ACCEPTANCE: "+acceptance)||
  !strings.Contains(current,"[next: see NEXT PLANNED STEP above; state=active]")||
  !strings.Contains(current,"[future-7: future title 7, state=pending, acceptance=future criterion 7]")||
  strings.Contains(current,"future-8")||strings.Contains(current,"finished step")||
  !strings.Contains(current,"taskdeck-evidence-suggestion")||!strings.Contains(current,"only the user-owned plan API can mark steps done"){
  t.Fatal("duplicate or lost plan facts/authority")
 }
 oldRow:=fmt.Sprintf(" [%s: %s, state=%s, acceptance=%s]","next","unique next title","active",acceptance)
 newRow:=" [next: see NEXT PLANNED STEP above; state=active]"
 saved:=len(oldRow)-len(newRow)
 if saved<500{t.Fatal("fixture did not exercise meaningful duplicate bytes")}
 // Compare identical actual wire projections, not a tokenizer estimate.
 c:=agentchat.RequestConfig{Model:"fixture-model",Mode:agentchat.Stateless,Instructions:stable,CurrentInstructions:current,EnableCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"fixture continue"}}}
 body,e:=agentchat.BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 c.CurrentInstructions=strings.Replace(current,newRow,oldRow,1)
 oldBody,e:=agentchat.BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
 if len(oldBody)-len(body)!=saved{t.Fatal("unexpected wire savings",len(oldBody)-len(body),saved)}
 var wire struct{Instructions string;Input []json.RawMessage}
 if json.Unmarshal(body,&wire)!=nil||!strings.HasSuffix(wire.Instructions,current)||len(wire.Input)!=1||strings.Contains(string(wire.Input[0]),acceptance){t.Fatal("plan no longer trusted")}
 t.Logf("Legacy task plan duplicate removal: %d serialized bytes saved per fixture request",saved)
 plan.Steps[1].Acceptance="revised criterion"
 stable2,updated:=agentChatInstructionsWithAutomationParts(x,true,"fixture")
 if stable2!=stable||strings.Contains(updated,acceptance)||strings.Count(updated,"revised criterion")!=1{t.Fatal("current owner update not reflected")}
 plan.State="paused"
 paused:=agentChatTaskPlanInstructions(x)
 if strings.Contains(paused,"NEXT PLANNED STEP")||!strings.Contains(paused,"[next: unique next title, state=active, acceptance=revised criterion]"){t.Fatal("paused plan lost criterion")}
}
