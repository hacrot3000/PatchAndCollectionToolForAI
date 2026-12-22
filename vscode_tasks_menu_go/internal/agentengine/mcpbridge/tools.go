// Package mcpbridge exposes only specialized TaskDeck capabilities; native
// file/edit/search/shell tools remain the responsibility of the engine.
package mcpbridge

import (
 "encoding/json"
 "regexp"
 "strings"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

type field struct{name string;required bool;limit int}
type tool struct{name,description string;fields []field}
var tools=[]tool{
 {"project_info","Read authorized project metadata.",nil},
 {"list_tasks","List authorized TaskDeck tasks.",nil},
 {"list_ssh_profiles","List authorized SSH profiles without secrets.",nil},
 {"ssh_execute","Execute an SSH command only under live TaskDeck approval policy.",[]field{{"profile_id",true,128},{"command",true,16384}}},
 {"ssh_read_file","Read an authorized file through an SSH profile.",[]field{{"profile_id",true,128},{"path",true,4096}}},
 {"ssh_transfer","Transfer a file only through approved TaskDeck transfer policy.",[]field{{"profile_id",true,128},{"source_ref",true,256},{"destination",true,4096}}},
 {"list_database_profiles","List authorized database profiles without credentials.",nil},
 {"database_query","Run an authorized read-only database query.",[]field{{"profile_id",true,128},{"query",true,16384}}},
 {"database_execute","Execute reviewed structured row mutations using the native guarded database transaction. No raw SQL or DDL; never replay UNKNOWN.",nil},
 {"run_task","Start a configured TaskDeck task under the existing task policy.",[]field{{"task_id",true,256}}},
 {"task_status","Read status of an authorized task run.",[]field{{"run_id",true,256}}},
 {"task_logs","Read bounded logs of an authorized task run.",[]field{{"run_id",true,256}}},
 {"list_attachments","List authorized attachment references.",nil},
 {"read_attachment","Read an authorized attachment reference.",[]field{{"attachment_id",true,256}}},
 {"collect_specialized","Collect an existing authenticated native Task completion receipt. Requires exact grant and owner review; no Task execution.",[]field{{"collector_id",true,128},{"input_ref",true,128}}},
}
const statusTool="operation_status"
var opPattern=regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
func findTool(name string)(tool,bool){for _,t:=range tools{if t.name==name{return t,true}};return tool{},false}
func(t tool) schema()map[string]any{
 if t.name=="database_execute"{
  for _,native:=range agentdb.ToolSchemas(){if native["name"]!=agentdb.ExecuteTool{continue}
   schema:=native["parameters"].(map[string]interface{});props:=schema["properties"].(map[string]interface{})
   delete(props,"create");delete(props,"use_reviewed_delete_effects")
   props["operation_id"]=map[string]any{"type":"string","maxLength":128}
   schema["required"]=[]string{"operation_id","profile_id","database"}
   return map[string]any{"name":t.name,"description":t.description,"inputSchema":schema}
  }
 }
 properties:=map[string]any{"operation_id":map[string]any{"type":"string","description":"Stable unique ID for this operation; use the same ID only for the same request.","maxLength":128}};required:=[]string{"operation_id"}
 for _,f:=range t.fields{properties[f.name]=map[string]any{"type":"string","maxLength":f.limit};if f.required{required=append(required,f.name)}}
 return map[string]any{"name":t.name,"description":t.description,"inputSchema":map[string]any{"type":"object","properties":properties,"required":required,"additionalProperties":false}}
}
func(t tool) arguments(raw json.RawMessage)(string,[]byte,error){
 var values map[string]json.RawMessage;if !validJSON(raw)||json.Unmarshal(raw,&values)!=nil||values==nil{return "",nil,agentengine.ErrScope}
 var id string;if json.Unmarshal(values["operation_id"],&id)!=nil||!opPattern.MatchString(id){return "",nil,agentengine.ErrScope};delete(values,"operation_id")
 if t.name=="database_execute"{
  args,e:=json.Marshal(values);if e!=nil{return "",nil,e}
  req,e:=agentdb.ParseExecute(string(args));if e!=nil||req.Create!=nil||req.UseReviewedDeleteEffects{return "",nil,agentengine.ErrScope}
  return id,args,nil
 }
 allowed:=map[string]field{};for _,f:=range t.fields{allowed[f.name]=f;if f.required&&values[f.name]==nil{return "",nil,agentengine.ErrScope}}
 for k,raw:=range values{f,ok:=allowed[k];var value string;if !ok||len(raw)==0||raw[0]!='"'||json.Unmarshal(raw,&value)!=nil||len(value)>f.limit||(f.required&&strings.TrimSpace(value)=="")||strings.ContainsRune(value,0){return "",nil,agentengine.ErrScope}}
 args,e:=json.Marshal(values);return id,args,e
}
