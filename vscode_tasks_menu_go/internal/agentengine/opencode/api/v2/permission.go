package v2

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "time"
)

type PermissionRequest struct { ID, SessionID, Action string; Resources []string; Save json.RawMessage; Metadata json.RawMessage; Source json.RawMessage; Message json.RawMessage }
func(c *Client) Permissions(ctx context.Context,session string,location SessionLocation)([]PermissionRequest,error){
 if e:=c.CheckSession(ctx,session,location);e!=nil{return nil,e};p,_:=sessionPath(session)
 var out struct{Data []PermissionRequest};if e:=c.json(ctx,http.MethodGet,p+"/permission",nil,&out);e!=nil{return nil,e};if out.Data==nil||len(out.Data)>100{return nil,ErrProtocol};seen:=map[string]bool{};for _,r:=range out.Data{if !safeID.MatchString(r.ID)||seen[r.ID]||r.SessionID!=session||strings.TrimSpace(r.Action)==""||len(r.Action)>256||r.Resources==nil||len(r.Resources)>100{return nil,ErrProtocol};for _,v:=range r.Resources{if len(v)>4096{return nil,ErrProtocol}};seen[r.ID]=true};return out.Data,nil
}
// ReplyPermission only offers once/reject; persistent native grants are not exposed.
func(c *Client) ReplyPermission(ctx context.Context,session,id string,allow bool)error{
 p,e:=sessionPath(session);if e!=nil||!safeID.MatchString(id){return ErrProtocol};if e=c.Probe(ctx);e!=nil{return e};decision:="reject";if allow{decision="once"};payload,_:=json.Marshal(map[string]string{"decision":decision});ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel();resp,e:=c.request(ctx,http.MethodPost,p+"/permission/"+id+"/reply","application/json",payload);if e!=nil{return e};defer resp.Body.Close();if resp.StatusCode!=http.StatusNoContent{return ErrProtocol};return nil
}
