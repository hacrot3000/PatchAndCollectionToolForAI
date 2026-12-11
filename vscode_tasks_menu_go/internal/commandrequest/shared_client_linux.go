//go:build linux

package commandrequest

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "os"
 "time"
)

type SharedExecutorClient struct{http *http.Client}

func NewSharedExecutorClient(socket string)(*SharedExecutorClient,error){
 if os.Geteuid()==0||!cleanAbsolute(socket)||len(socket)>107{return nil,errors.New("shared executor requires unprivileged daemon and explicit socket")}
 if err:=trustedParents(socket);err!=nil{return nil,err}
 tr:=&http.Transport{DisableKeepAlives:true,DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){
  if err:=trustedParents(socket);err!=nil{return nil,err}
  st,err:=os.Lstat(socket);if err!=nil||st.Mode()&os.ModeSocket==0||st.Mode().Perm()&0007!=0{return nil,errors.New("trusted supervisor socket unavailable")}
  id,err:=statIdentity(st);if err!=nil||id.Uid!=0{return nil,errors.New("untrusted supervisor socket owner")}
  dial:=net.Dialer{Timeout:2*time.Second}
  c,err:=dial.DialContext(ctx,"unix",socket);if err!=nil{return nil,err}
  if !sharedPeer(c.(*net.UnixConn),0){c.Close();return nil,errors.New("untrusted supervisor peer")}
  return c,nil
 }}
 return &SharedExecutorClient{http:&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *SharedExecutorClient) request(ctx context.Context,path string,in,out any,max int64)error{
 raw,err:=json.Marshal(in);if err!=nil{return err}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"http://shared-cer"+path,bytes.NewReader(raw));if err!=nil{return err}
 req.Header.Set("Content-Type","application/json")
 // No idempotency key or GetBody retry; execution is strictly one-shot.
 req.GetBody=nil
 res,err:=c.http.Do(req);if err!=nil{return err};defer res.Body.Close()
 if res.StatusCode!=http.StatusOK{return errors.New("supervisor refused request")}
 body,err:=io.ReadAll(io.LimitReader(res.Body,max+1));if err!=nil||int64(len(body))>max{return errors.New("invalid supervisor reply size")}
 d:=json.NewDecoder(bytes.NewReader(body));d.DisallowUnknownFields()
 var extra any
 if d.Decode(out)!=nil||d.Decode(&extra)!=io.EOF{return errors.New("invalid supervisor reply")}
 return nil
}
func(c *SharedExecutorClient) Resolve(ctx context.Context,b SharedBinding)(SharedResolution,error){
 var r SharedResolution
 if b.Validate()!=nil{return r,errors.New("invalid binding")}
 ctx,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel()
 if err:=c.request(ctx,"/v1/resolve",b,&r,256<<10);err!=nil{return r,err}
 return r,r.Validate(b)
}
func(c *SharedExecutorClient) Execute(ctx context.Context,e Entry,live Scope)(ExecutionReceipt,error){
 if err:=validateRunning(e,live,e.Block.Target.Type);err!=nil{return ExecutionReceipt{},err}
 req:=SharedExecution{Scope:live,Block:e.Block,ApprovalDigest:e.ApprovalDigest}
 if req.Binding().Validate()!=nil{return ExecutionReceipt{},errors.New("invalid shared scope")}
 ctx,cancel:=context.WithTimeout(ctx,time.Duration(e.Block.TimeoutSeconds+10)*time.Second);defer cancel()
 var r ExecutionReceipt
 if err:=c.request(ctx,"/v1/execute",req,&r,MaxSharedReceiptBytes);err==nil&&ValidateSharedReceipt(r,e.Block)==nil{return r,nil}
 // Any error after dispatch can conceal an admitted process. Never retry,
 // never claim that the remote process was stopped.
 r=ExecutionReceipt{Status:Unknown,StartedAt:e.StartedAt,EndedAt:time.Now().UTC(),Diagnostic:"shared_transport_outcome_unknown"}
 r.Console,_=r.Archive.Project(e.Block.Capture)
 return r,nil
}

func(c *SharedExecutorClient) LiveTail(ctx context.Context,e Entry,live Scope)(LiveConsoleTail,error){
 var out LiveConsoleTail
 if err:=validateRunning(e,live,e.Block.Target.Type);err!=nil{return out,err}
 req:=SharedExecution{Scope:live,Block:e.Block,ApprovalDigest:e.ApprovalDigest}
 if req.Binding().Validate()!=nil{return out,errors.New("invalid shared scope")}
 ctx,cancel:=context.WithTimeout(ctx,2*time.Second);defer cancel()
 if err:=c.request(ctx,"/v1/live-tail",req,&out,64<<10);err!=nil{return out,err}
 return out,out.Validate()
}
