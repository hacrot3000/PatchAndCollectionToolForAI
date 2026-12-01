package agentchat

import (
 "errors"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func isUCEStreamTool(name string)bool{return name==uce.ToolName}

// The transport's successful final result is the only source of canonical
// UCE calls. A stream callback is observational even if its JSON is valid.
// No fallback to a complete-looking delta, and no approval or ACK on mismatch.
func verifyFinalUCEStreamCalls(a *toolCallAccumulator,final []FunctionCall)error{
 if a==nil{return nil}
 for id,observed:=range a.calls{
  if !isUCEStreamTool(observed.name){continue}
  matches:=0
  for _,call:=range final{
   if call.CallID!=id{continue}
   matches++
   if call.Name!=observed.name||call.Arguments!=observed.arguments.String(){
    return errors.New("final UCE call differs from streamed arguments")
   }
  }
  if matches!=1{return errors.New("streamed UCE call missing or ambiguous in final response")}
 }
 return nil
}
