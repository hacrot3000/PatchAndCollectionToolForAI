package v2

import (
 "context"
 "errors"
 "net/http"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

var ErrNotTerminal=errors.New("native turn terminal evidence unavailable")

// TerminalWitness contains only correlation and outcome metadata, not text,
// tool arguments, reasoning, or raw error payloads.
type TerminalWitness struct {
 SessionID, UserMessageID, IdleMessageID, Outcome string
 Created float64
}
type terminalMessage struct{
 ID, Type, Outcome, Status string
 Time struct{Created,Completed float64}
 Content []struct{Type string; State struct{Status string}}
}

// TerminalTurn requires the newest persisted message to be a native idle
// outcome, and its preceding turn to contain the exact submitted user ID.
// A mere absence from /active or successful experimental wait is insufficient.
// For a child, an empty expectedUser selects its most recent native user turn.
// A truncated/unrecognized history is unresolved, not terminal. The caller
// must independently enforce single writer, side-effect and execution fences.
func(c *Client) TerminalTurn(ctx context.Context,session,expectedUser string,loc SessionLocation)(TerminalWitness,error){
 var none TerminalWitness
 if expectedUser!=""&&(!safeID.MatchString(expectedUser)||!strings.HasPrefix(expectedUser,"msg_")){return none,ErrProtocol}
 if e:=c.CheckSession(ctx,session,loc);e!=nil{return none,e};p,_:=sessionPath(session)
 var page struct{Data []terminalMessage; Cursor *struct{Previous,Next string}}
 if e:=c.json(ctx,http.MethodGet,p+"/message?limit=100&order=desc",nil,&page);e!=nil{return none,e}
 if len(page.Data)<2||len(page.Data)>100||page.Cursor==nil||page.Cursor.Previous!=""{return none,ErrNotTerminal}
 head:=page.Data[0]
 if head.Type!="idle"||head.Time.Created<=0||(head.Outcome!="succeeded"&&head.Outcome!="failed"&&head.Outcome!="interrupted"){return none,ErrNotTerminal}
 seen:=map[string]bool{};prior:=head.Time.Created
 for i,m:=range page.Data{
  if !safeID.MatchString(m.ID)||!strings.HasPrefix(m.ID,"msg_")||seen[m.ID]||m.Time.Created<=0||m.Time.Created>prior{return none,ErrProtocol}
  seen[m.ID]=true;prior=m.Time.Created
  if i==0{continue}
  switch m.Type{
  case "user":
   if (expectedUser!=""&&m.ID!=expectedUser)||m.Time.Created>=head.Time.Created{return none,ErrNotTerminal}
   return TerminalWitness{SessionID:session,UserMessageID:m.ID,IdleMessageID:head.ID,Outcome:head.Outcome,Created:head.Time.Created},nil
  case "assistant":
   if m.Time.Completed<m.Time.Created||m.Time.Completed>head.Time.Created||m.Content==nil{return none,ErrNotTerminal}
   for _,part:=range m.Content{
    switch part.Type{case "text","reasoning":case "tool":if part.State.Status!="completed"&&part.State.Status!="error"{return none,ErrNotTerminal};default:return none,ErrProtocol}
   }
  case "compaction":if m.Status!="completed"&&m.Status!="failed"{return none,ErrNotTerminal}
  case "synthetic","system","skill","agent-switched","model-switched":
   // These are recorded native history, not terminal evidence.
  default:return none,ErrNotTerminal
  }
 }
 return none,ErrNotTerminal
}

// Quiescent checks current native observable queues and interactions. Empty
// inbox and inactive execution do not alone establish terminal proof.
func(c *Client) Quiescent(ctx context.Context,session string,loc SessionLocation)error{
 state,e:=c.ActiveState(ctx,session,loc);if e!=nil{return e};if state!=agentengine.Idle{return ErrNotTerminal}
 p,_:=sessionPath(session);var inbox struct{Data []struct{ID string}}
 if e=c.json(ctx,http.MethodGet,p+"/inbox",nil,&inbox);e!=nil{return e};if inbox.Data==nil||len(inbox.Data)!=0{return ErrNotTerminal}
 permissions,e:=c.Permissions(ctx,session,loc);if e!=nil{return e};if len(permissions)!=0{return ErrNotTerminal}
 forms,e:=c.Forms(ctx,session,loc);if e!=nil{return e};if len(forms)!=0{return ErrNotTerminal}
 return nil
}

// RuntimeQuiescent requires the entire dedicated native runtime to report
// no active session, including a sibling or unprojected child. It is
// observation only; the host must independently fence future dispatch.
func(c *Client) RuntimeQuiescent(ctx context.Context)error{
 if e:=c.Probe(ctx);e!=nil{return e}
 var active struct{Data map[string]struct{Type string}}
 if e:=c.json(ctx,http.MethodGet,"/api/session/active",nil,&active);e!=nil{return e}
 if active.Data==nil||len(active.Data)!=0{return ErrNotTerminal}
 return nil
}
