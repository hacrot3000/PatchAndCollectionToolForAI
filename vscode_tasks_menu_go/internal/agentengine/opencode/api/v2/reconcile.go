package v2

import (
 "context"
 "errors"
 "net/http"
 "strings"
)

// AcceptedPrompt checks exact native correlation. A positive matching user
// message or queued user inbox item proves admission, not turn completion.
// A missing item in either view is not proof of rejection: an item can move
// between the views or disappear. Never infer acceptance from text equality.
func(c *Client) AcceptedPrompt(ctx context.Context,sessionID,messageID string,location SessionLocation)(bool,error){
 if !safeID.MatchString(messageID)||!strings.HasPrefix(messageID,"msg_"){return false,ErrProtocol};if e:=c.CheckSession(ctx,sessionID,location);e!=nil{return false,e};p,_:=sessionPath(sessionID)
 var msg struct{Data struct{ID,Type string}};e:=c.json(ctx,http.MethodGet,p+"/message/"+messageID,nil,&msg);if e==nil{if msg.Data.ID!=messageID||msg.Data.Type!="user"{return false,ErrProtocol};return true,nil};var status responseError;if !errors.As(e,&status)||status.status!=http.StatusNotFound{return false,e}
 var inbox struct{Data []struct{ID,SessionID,Type,Delivery string}};if e=c.json(ctx,http.MethodGet,p+"/inbox",nil,&inbox);e!=nil{return false,e};if inbox.Data==nil{return false,ErrProtocol};found:=false;for _,item:=range inbox.Data{if item.ID!=messageID{continue};if found||item.SessionID!=sessionID||item.Type!="user"||item.Delivery!="queue"{return false,ErrProtocol};found=true};return found,nil
}
