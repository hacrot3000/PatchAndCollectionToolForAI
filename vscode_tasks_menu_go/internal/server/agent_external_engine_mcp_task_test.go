package server
import (
 "strconv"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)
func TestExternalMCPTaskPlanPinsNativeCompiler(t *testing.T){
 root:=t.TempDir();ref:=gateRef(root,"one");op:="tdmcp_"+strings.Repeat("a",64)
 raw:=[]byte(`{"tasks":[{"label":"fixture","type":"process","command":"/bin/echo","args":["hello"]}]}`)
 items,e:=tasks.Parse(raw,"tasks.json");if e!=nil||len(items)!=1{t.Fatal(items,e)}
 plan,e:=externalTaskPlanFromCatalog(ref,op,items[0].ID,raw);if e!=nil{t.Fatal(e)}
 if plan.Spec.Command!="/bin/echo"||len(plan.Spec.Args)!=1||plan.Spec.Args[0]!="hello"||plan.Spec.Cwd!=root{t.Fatal(plan.Spec)}
 again,e:=externalTaskPlanFromCatalog(ref,op,items[0].ID,raw);if e!=nil||matchExternalTaskPlan(plan,again)!=nil{t.Fatal(e)}
 changed:=append(append([]byte(nil),raw...),' ');again,e=externalTaskPlanFromCatalog(ref,op,items[0].ID,changed);if e!=nil||matchExternalTaskPlan(plan,again)==nil{t.Fatal("changed catalog accepted",e)}
 for _,bad:=range []string{
 `{"tasks":[{"label":"fixture","type":"process","command":"/bin/echo","taskdeckApproval":"deploy"}]}`,
 `{"tasks":[{"label":"fixture","type":"process","command":"/bin/echo","taskdeckSecrets":{"KEY":"secret"}}]}`,
 `{"tasks":[{"label":"fixture","type":"process","command":"/bin/echo","options":{"cwd":"/"}}]}`,
 `{"tasks":[{"label":"fixture","type":"process","command":"/bin/echo","dependsOn":["other"]},{"label":"other","type":"process","command":"/bin/echo"}]}`,
 }{
  tasksList,e:=tasks.Parse([]byte(bad),"tasks.json");if e!=nil{t.Fatal(e)}
  if _,e=externalTaskPlanFromCatalog(ref,op,tasksList[0].ID,[]byte(bad));e==nil{t.Fatal("unsupported task admitted",bad)}
 }
 if id,e:=externalMCPTaskID([]byte(`{"task_id":"`+strconv.Itoa(items[0].ID)+`"}`));e!=nil||id!=items[0].ID{t.Fatal(id,e)}
 for _,bad:=range []string{`{"task_id":"01"}`,`{"task_id":"1","task_id":"2"}`,`{"task_id":"1","command":"echo"}`}{if _,e=externalMCPTaskID([]byte(bad));e==nil{t.Fatal(bad)}}
}
