package v2

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "time"
)

type Form struct { ID, SessionID, Title string; Metadata json.RawMessage; Fields []json.RawMessage }
func(c *Client) Forms(ctx context.Context,session string,loc SessionLocation)([]Form,error){
 if e:=c.CheckSession(ctx,session,loc);e!=nil{return nil,e};p,_:=sessionPath(session);var out struct{Data []Form};if e:=c.json(ctx,http.MethodGet,p+"/form",nil,&out);e!=nil{return nil,e};if out.Data==nil||len(out.Data)>100{return nil,ErrProtocol};seen:=map[string]bool{};for _,f:=range out.Data{if !safeID.MatchString(f.ID)||!strings.HasPrefix(f.ID,"frm_")||f.SessionID!=session||seen[f.ID]||len(f.Title)>8192||len(f.Fields)==0||len(f.Fields)>100{return nil,ErrProtocol};seen[f.ID]=true};return out.Data,nil
}
func(c *Client) ReplyForm(ctx context.Context,session,id string,answer map[string]json.RawMessage)error{
 p,e:=sessionPath(session);if e!=nil||!safeID.MatchString(id)||!strings.HasPrefix(id,"frm_")||answer==nil{return ErrProtocol};if e=c.Probe(ctx);e!=nil{return e};payload,e:=json.Marshal(struct{Answer map[string]json.RawMessage `json:"answer"`}{answer});if e!=nil||len(payload)>128<<10{return ErrProtocol};ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel();resp,e:=c.request(ctx,http.MethodPost,p+"/form/"+id+"/reply","application/json",payload);if e!=nil{return e};defer resp.Body.Close();if resp.StatusCode!=http.StatusNoContent{return ErrProtocol};return nil
}
