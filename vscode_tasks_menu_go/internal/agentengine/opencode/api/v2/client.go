package v2

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "mime"
 "net"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

const maxJSONBytes = 8 << 20
var ErrIdentity = errors.New("opencode runtime identity not verified")
var ErrProtocol = errors.New("opencode V2 response invalid")
var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var versionV2 = regexp.MustCompile(`^2\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)

// RuntimeGuard is provided by the supervisor. It must check actual process
// identity, private transport, generation and live authorization on every call.
// A server's self-reported PID is not an OS identity check. No production
// implementation is registered until the host has verified its boundary.
type RuntimeGuard interface { Authorization(context.Context) (string,error) }
type ExpectedIdentity struct { Version string; PID int; Paths map[string]string }
type Client struct { base string; expected ExpectedIdentity; guard RuntimeGuard; http *http.Client }

func NewClient(endpoint string, expected ExpectedIdentity, guard RuntimeGuard)(*Client,error){
 u,e:=url.Parse(endpoint);if e!=nil||u.Scheme!="http"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.Path!=""||u.Port()==""||u.Opaque!=""||guard==nil{return nil,ErrIdentity}
 ip:=net.ParseIP(u.Hostname());if ip==nil||!ip.IsLoopback()||!versionV2.MatchString(expected.Version)||expected.PID<=0||len(expected.Paths)==0{return nil,ErrIdentity}
 paths:=make(map[string]string,len(expected.Paths));for k,v:=range expected.Paths{if k==""||v==""{return nil,ErrIdentity};paths[k]=v};expected.Paths=paths
 tr:=&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:5*time.Second}).DialContext,DisableKeepAlives:true,ResponseHeaderTimeout:10*time.Second,MaxResponseHeaderBytes:64<<10}
 return &Client{base:u.String(),expected:expected,guard:guard,http:&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

type responseError struct { status int }
func(e responseError)Error()string{return fmt.Sprintf("opencode API status %d",e.status)}
func (c *Client) request(ctx context.Context,method,path,accept string,payload []byte)(*http.Response,error){
 if ctx.Err()!=nil{return nil,ctx.Err()};auth,e:=c.guard.Authorization(ctx);if e!=nil||strings.TrimSpace(auth)==""||strings.ContainsAny(auth,"\r\n"){return nil,ErrIdentity}
 req,e:=http.NewRequestWithContext(ctx,method,c.base+path,bytes.NewReader(payload));if e!=nil{return nil,ErrProtocol};req.GetBody=nil // never replay a mutation at this layer
 req.Header.Set("Authorization",auth);req.Header.Set("Accept",accept);if len(payload)>0{req.Header.Set("Content-Type","application/json")}
 resp,e:=c.http.Do(req);if e!=nil{return nil,errors.New("opencode transport interrupted")};if resp.StatusCode<200||resp.StatusCode>=300{resp.Body.Close();return nil,responseError{resp.StatusCode}};return resp,nil
}
func(c *Client) json(ctx context.Context,method,path string,payload any,out any)error{
 ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel();var b []byte;var e error;if payload!=nil{b,e=json.Marshal(payload);if e!=nil||len(b)>maxJSONBytes{return ErrProtocol}}
 resp,e:=c.request(ctx,method,path,"application/json",b);if e!=nil{return e};defer resp.Body.Close();if out==nil{return nil};if ct,_,_:=mime.ParseMediaType(resp.Header.Get("Content-Type"));ct!="application/json"{return ErrProtocol};b,e=io.ReadAll(io.LimitReader(resp.Body,maxJSONBytes+1));if e!=nil||len(b)>maxJSONBytes||json.Unmarshal(b,out)!=nil{return ErrProtocol};return nil
}

type ServerInfo struct { Version string `json:"version"`; PID int `json:"pid"`; Paths map[string]json.RawMessage `json:"paths"` }
func(c *Client) Probe(ctx context.Context)error{var i ServerInfo;if e:=c.json(ctx,http.MethodGet,"/api/info",nil,&i);e!=nil{return e};if i.Version!=c.expected.Version||i.PID!=c.expected.PID{return ErrIdentity};for k,v:=range c.expected.Paths{var p string;if json.Unmarshal(i.Paths[k],&p)!=nil||p!=v{return ErrIdentity}};return nil}
func sessionPath(id string)(string,error){if !safeID.MatchString(id)||!strings.HasPrefix(id,"ses"){return "",ErrProtocol};return "/api/session/"+id,nil}

type sessionInfo struct { ID string `json:"id"`; ParentID string `json:"parentID"` }
type sessionEnvelope struct { Data sessionInfo `json:"data"` }
// CreateSession uses a caller-reserved opaque native ID. The caller persists
// creation intent before calling and verifies the session's location separately.
// This operation does not automatically retry, even if the reference schema
// documents idempotency. Verify that behavior on the pinned binary first.
func(c *Client) CreateSession(ctx context.Context,id,title string)(string,error){if _,e:=sessionPath(id);e!=nil{return "",e};if e:=c.Probe(ctx);e!=nil{return "",e};var result sessionEnvelope;e:=c.json(ctx,http.MethodPost,"/api/session",struct{ID string `json:"id"`;Title string `json:"title,omitempty"`}{id,title},&result);if e!=nil{return "",e};if result.Data.ID!=id||result.Data.ParentID!=""{return "",ErrProtocol};return id,nil}

type Prompt struct { ID string `json:"id"`; Text string `json:"text"`; Delivery string `json:"delivery"`; Resume bool `json:"resume"`; Files []NativeFile `json:"files,omitempty"` }
type promptEnvelope struct { Data struct{ ID string `json:"id"`;SessionID string `json:"sessionID"`;Type string `json:"type"`;Delivery string `json:"delivery"` } `json:"data"` }
// Submit sends exactly fresh user input; no prior transcript, legacy grammar,
// provider payload or tool history can be passed through this typed method.
// A response loss/malformed receipt remains unknown; no automatic replay.
func(c *Client) Submit(ctx context.Context,sessionID,messageID,text string)(agentengine.SubmitReceipt,error){return c.SubmitFiles(ctx,sessionID,messageID,text,nil)}
func(c *Client) SubmitFiles(ctx context.Context,sessionID,messageID,text string,files []NativeFile)(agentengine.SubmitReceipt,error){
 p,e:=sessionPath(sessionID);if e!=nil||!safeID.MatchString(messageID)||!strings.HasPrefix(messageID,"msg_")||len(text)>maxJSONBytes/2||(strings.TrimSpace(text)==""&&len(files)==0)||!validNativeFiles(files){return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},ErrProtocol}
 if e=c.Probe(ctx);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},e};var r promptEnvelope;receipt:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown,Correlation:messageID};e=c.json(ctx,http.MethodPost,p+"/prompt",Prompt{ID:messageID,Text:text,Delivery:"queue",Resume:true,Files:files},&r);if e!=nil{return receipt,e};if r.Data.ID!=messageID||r.Data.SessionID!=sessionID||r.Data.Type!="user"||r.Data.Delivery!="queue"{return receipt,ErrProtocol};receipt.Certainty=agentengine.Accepted;receipt.ExternalMessageID=r.Data.ID;return receipt,nil
}
func(c *Client) Interrupt(ctx context.Context,id string)error{p,e:=sessionPath(id);if e!=nil{return e};if e=c.Probe(ctx);e!=nil{return e};var r struct{Interrupted *bool `json:"interrupted"`};if e=c.json(ctx,http.MethodPost,p+"/interrupt?resume=false",nil,&r);e!=nil{return e};if r.Interrupted==nil{return ErrProtocol};return nil}
func(c *Client) Events(ctx context.Context)(io.ReadCloser,error){if e:=c.Probe(ctx);e!=nil{return nil,e};resp,e:=c.request(ctx,http.MethodGet,"/api/event","text/event-stream",nil);if e!=nil{return nil,e};if ct,_,_:=mime.ParseMediaType(resp.Header.Get("Content-Type"));ct!="text/event-stream"{resp.Body.Close();return nil,ErrProtocol};return resp.Body,nil}

// VerifyAuthentication probes the API without credentials. A listening server
// that accepts unauthenticated requests is not an acceptable private runtime.
// Live guard validation must precede even this probe.
func(c *Client) VerifyAuthentication(ctx context.Context)error{
 if _,e:=c.guard.Authorization(ctx);e!=nil{return ErrIdentity};ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel();req,e:=http.NewRequestWithContext(ctx,http.MethodGet,c.base+"/api/info",nil);if e!=nil{return ErrProtocol};resp,e:=c.http.Do(req);if e!=nil{return ErrIdentity};defer resp.Body.Close();if resp.StatusCode!=http.StatusUnauthorized{return ErrIdentity};return nil
}
