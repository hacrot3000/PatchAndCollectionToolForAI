package v2

import (
 "context"
 "net/http"
 "net/url"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

const maxChildren=256
const maxChildDepth=16

// Children observes the native tree, never creates or schedules workers. Each
// page must remain within the exact parent, project and workspace. Bounds or
// inconsistent pagination are errors, not a falsely complete child count.
func(c *Client) Children(ctx context.Context,root string,loc SessionLocation)([]agentengine.ChildSession,error){
 if e:=c.CheckRootSession(ctx,root,loc);e!=nil{return nil,e}
 type pending struct{id string;depth int};queue:=[]pending{{root,0}};seen:=map[string]bool{root:true};out:=make([]agentengine.ChildSession,0)
 for len(queue)>0{parent:=queue[0];queue=queue[1:];cursor:="";cursors:=map[string]bool{};for page:=0;;page++{
  if page>maxChildren||ctx.Err()!=nil{return nil,ErrProtocol}
  q:=url.Values{"parentID":{parent.id},"project":{loc.ProjectID},"directory":{loc.Directory},"limit":{"100"},"order":{"asc"}}
  if cursor!=""{q=url.Values{"cursor":{cursor}}}
  var r struct{Data []struct{ID,ParentID,ProjectID string;Location struct{Directory string}};Cursor *struct{Next string}}
  if e:=c.json(ctx,http.MethodGet,"/api/session?"+q.Encode(),nil,&r);e!=nil{return nil,e}
  if r.Data==nil||r.Cursor==nil||len(r.Data)>100||len(r.Cursor.Next)>4096{return nil,ErrProtocol}
  for _,child:=range r.Data{if _,e:=sessionPath(child.ID);e!=nil||seen[child.ID]||child.ParentID!=parent.id||child.ProjectID!=loc.ProjectID||child.Location.Directory!=loc.Directory{return nil,ErrIdentity};if len(out)>=maxChildren||parent.depth>=maxChildDepth{return nil,ErrProtocol};seen[child.ID]=true;out=append(out,agentengine.ChildSession{ID:child.ID,ParentID:parent.id,Status:agentengine.Idle});queue=append(queue,pending{child.ID,parent.depth+1})}
  cursor=r.Cursor.Next;if cursor==""{break};if cursors[cursor]||len(r.Data)==0{return nil,ErrProtocol};cursors[cursor]=true
 }}
 var active struct{Data map[string]struct{Type string}};if e:=c.json(ctx,http.MethodGet,"/api/session/active",nil,&active);e!=nil{return nil,e};if active.Data==nil{return nil,ErrProtocol};for i:=range out{if state,ok:=active.Data[out[i].ID];ok{if state.Type!="running"{return nil,ErrProtocol};out[i].Status=agentengine.Running}}
 return out,nil
}
