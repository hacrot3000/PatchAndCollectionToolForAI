package agentchat

import (
 "errors"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

func isDatabaseStreamTool(name string)bool{return name==agentdb.PermissionTool||name==agentdb.ExecuteTool}

// Native mutation/approval calls may never be synthesized from stream
// previews. Only an exact, unique call in the successful transport result
// becomes canonical. Check both directions, including a changed tool name.
func verifyFinalDatabaseStreamCalls(a *toolCallAccumulator,final []FunctionCall)error{
 if a==nil{return nil}
 for id,observed:=range a.calls{
  protected:=isDatabaseStreamTool(observed.name)
  matches:=0
  for _,call:=range final{
   if call.CallID!=id{continue}
   matches++
   protected=protected||isDatabaseStreamTool(call.Name)
  }
  if !protected{continue}
  if matches!=1{return errors.New("streamed database call missing or ambiguous in final response")}
  for _,call:=range final{
   if call.CallID==id&&(call.Name!=observed.name||call.Arguments!=observed.arguments.String()){
    return errors.New("final database call differs from streamed arguments")
   }
  }
 }
 return nil
}
