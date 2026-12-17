package v2

import (
 "context"
 "net/http"
 "net/url"
 "path/filepath"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// SessionLocation is an upstream identity supplied by the trusted runtime
// admission layer, not a browser-provided path or a TaskDeck project ID.
type SessionLocation struct { ProjectID, Directory string }

// CheckSession verifies the bound native session before projecting its state.
// Filesystem/process isolation is still the responsibility of RuntimeGuard.
func (c *Client) CheckSession(ctx context.Context, id string, location SessionLocation) error {
 return c.checkSession(ctx,id,location,false)
}
// CheckRootSession also rejects a child session masquerading as the root.
func (c *Client) CheckRootSession(ctx context.Context,id string,location SessionLocation)error{return c.checkSession(ctx,id,location,true)}
func (c *Client) checkSession(ctx context.Context,id string,location SessionLocation,root bool)error{
 p, e := sessionPath(id)
 if e != nil { return e }
 if location.ProjectID == "" || !filepath.IsAbs(location.Directory) || filepath.Clean(location.Directory) != location.Directory { return ErrIdentity }
 if e = c.Probe(ctx); e != nil { return e }
 var info struct { Data struct { ID, ProjectID, ParentID string; Location struct { Directory string } } }
 if e = c.json(ctx, http.MethodGet, p, nil, &info); e != nil { return e }
 if info.Data.ID != id || info.Data.ProjectID != location.ProjectID || info.Data.Location.Directory != location.Directory || (root && info.Data.ParentID != "") { return ErrIdentity }
 return nil
}

// ActiveState is an observation, never workflow completion evidence. The
// upstream active endpoint excludes idle sessions, including interrupted ones.
func (c *Client) ActiveState(ctx context.Context, id string, location SessionLocation) (agentengine.Status, error) {
 if e := c.CheckSession(ctx,id,location); e != nil { return agentengine.OutcomeUnknown,e }
 var r struct { Data map[string]struct { Type string } }
 if e := c.json(ctx,http.MethodGet,"/api/session/active",nil,&r); e != nil { return agentengine.OutcomeUnknown,e }
 if r.Data == nil { return agentengine.OutcomeUnknown,ErrProtocol }
 if state,ok := r.Data[id]; ok { if state.Type != "running" {return agentengine.OutcomeUnknown,ErrProtocol}; return agentengine.Running,nil }
 return agentengine.Idle,nil
}

type MessagePage struct { Messages []agentengine.Projection; Previous, Next string }

// ReadMessages yields a bounded, lossy UI projection only. It deliberately
// omits reasoning, provider credentials, raw tool inputs/outputs and metadata.
// The message cursor is not an event cursor. An empty page cannot establish
// that a submitted prompt was not accepted: the inbox is separate upstream.
func (c *Client) ReadMessages(ctx context.Context,id string, location SessionLocation,cursor string,limit int) (MessagePage,error) {
 if limit < 1 || limit > 100 || len(cursor)>4096 {return MessagePage{},ErrProtocol}
 if e:=c.CheckSession(ctx,id,location);e!=nil{return MessagePage{},e}
 p,_:=sessionPath(id)
 q:=url.Values{"limit":{strconv.Itoa(limit)}}
 if cursor!=""{q.Set("cursor",cursor)}else{q.Set("order","desc")}
 var r struct {
  Data []struct { ID, Type, Text string; Content []struct {Type, Text, ID, Name string; State struct{Status string}} }
  Cursor *struct {Previous, Next string}
 }
 if e:=c.json(ctx,http.MethodGet,p+"/message?"+q.Encode(),nil,&r);e!=nil{return MessagePage{},e}
 if r.Data==nil || r.Cursor==nil || len(r.Data)>limit || len(r.Cursor.Previous)>4096 || len(r.Cursor.Next)>4096{return MessagePage{},ErrProtocol}
 out:=MessagePage{Messages:make([]agentengine.Projection,0),Previous:r.Cursor.Previous,Next:r.Cursor.Next}
 seen:=make(map[string]bool)
 for _,m:=range r.Data{
  if !safeID.MatchString(m.ID)||!strings.HasPrefix(m.ID,"msg_")||seen[m.ID]{return MessagePage{},ErrProtocol};seen[m.ID]=true
  switch m.Type {
  case "user":out.Messages=append(out.Messages,agentengine.Projection{ID:m.ID,Role:"user",Kind:"text",Text:m.Text})
  case "assistant":
   for i,part:=range m.Content{
    projection:=agentengine.Projection{ID:m.ID+":"+strconv.Itoa(i),ParentID:m.ID,Role:"assistant"}
    switch part.Type{
    case "text":projection.Kind="text";projection.Text=part.Text
    case "tool":projection.Kind="tool";projection.Text=part.Name;switch part.State.Status{case "streaming","running","completed","error":projection.Status=part.State.Status;default:projection.Status="unknown"}
    default:continue
    }
    out.Messages=append(out.Messages,projection)
   }
  }
 }
 return out,nil
}
