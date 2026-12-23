package v2

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// SettledRootText is deliberately bounded to one complete native page.
// Neither cursor direction nor a truncated page can be interpreted as a
// complete transcript. Every user turn must match a settled host receipt.
// Excluded: tool inputs/results, reasoning, system content, child history,
// attachments and native execution identifiers.
func(c *Client) SettledRootText(ctx context.Context,id string,loc SessionLocation,accepted []string)([]agentengine.SettledTextRow,error){
 if len(accepted)==0||len(accepted)>100{return nil,ErrNotTerminal}
 wanted:=map[string]bool{}
 for _,mid:=range accepted{if !safeID.MatchString(mid)||!strings.HasPrefix(mid,"msg_")||wanted[mid]{return nil,ErrProtocol};wanted[mid]=true}
 if e:=c.CheckRootSession(ctx,id,loc);e!=nil{return nil,e}
 path,_:=sessionPath(id)
 var page struct{
  Data []struct{
   ID,Type,Text,Outcome,Status string
   Time struct{Created,Completed float64}
   Content []struct{Type,Text string;State struct{Status string}}
  }
  Cursor *struct{Previous,Next string}
 }
 if e:=c.json(ctx,http.MethodGet,path+"/message?limit=100&order=desc",nil,&page);e!=nil{return nil,e}
 if len(page.Data)<2||len(page.Data)>100||page.Cursor==nil||page.Cursor.Previous!=""||page.Cursor.Next!=""||page.Data[0].Type!="idle"{return nil,ErrNotTerminal}
 seen:=map[string]bool{};turnOpen:=false;last:=float64(0);turnStart:=float64(0);lastCompletion:=float64(0);total:=0
 rows:=[]agentengine.SettledTextRow{}
 add:=func(role,text string)error{
  if !utf8.ValidString(text)||len(text)>agentengine.MaxSettledTextBytes-total||len(rows)>=4096{return ErrProtocol}
  if text!=""{rows=append(rows,agentengine.SettledTextRow{Role:role,Text:text});total+=len(text)}
  return nil
 }
 for i:=len(page.Data)-1;i>=0;i--{
  m:=page.Data[i]
  if !safeID.MatchString(m.ID)||!strings.HasPrefix(m.ID,"msg_")||seen[m.ID]||m.Time.Created<=0||m.Time.Created<last{return nil,ErrProtocol}
  seen[m.ID]=true;last=m.Time.Created
  switch m.Type{
  case "user":
   if turnOpen||!wanted[m.ID]{return nil,ErrNotTerminal};delete(wanted,m.ID);turnOpen=true;turnStart=m.Time.Created;lastCompletion=m.Time.Created
   if e:=add("user",m.Text);e!=nil{return nil,e}
  case "assistant":
   if !turnOpen||m.Time.Completed<m.Time.Created||m.Content==nil{return nil,ErrNotTerminal}
   if m.Time.Completed>lastCompletion{lastCompletion=m.Time.Completed}
   for _,part:=range m.Content{
    switch part.Type{
    case "text":if e:=add("assistant",part.Text);e!=nil{return nil,e}
    case "reasoning":
    case "tool":if part.State.Status!="completed"&&part.State.Status!="error"{return nil,ErrNotTerminal}
    default:return nil,ErrProtocol
    }
   }
  case "idle":
   if !turnOpen||m.Time.Created<=turnStart||m.Time.Created<lastCompletion||(m.Outcome!="succeeded"&&m.Outcome!="failed"&&m.Outcome!="interrupted"){return nil,ErrNotTerminal}
   turnOpen=false
  case "compaction":
   if m.Status!="completed"&&m.Status!="failed"{return nil,ErrNotTerminal}
  case "synthetic","system","skill","agent-switched","model-switched":
  default:return nil,ErrNotTerminal
  }
 }
 if turnOpen||len(wanted)!=0||len(rows)==0{return nil,ErrNotTerminal}
 raw,e:=json.Marshal(rows);if e!=nil||len(raw)>agentengine.MaxSettledTextBytes{return nil,ErrProtocol}
 return rows,nil
}
