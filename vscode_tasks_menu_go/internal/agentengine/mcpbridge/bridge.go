package mcpbridge

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "os"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const protocolVersion="2025-03-26"
const maxRPCBody=256<<10
// Authenticator must derive a session from a private authenticated transport
// and a short-lived, live host credential. It must attest actual native caller
// identity, including child session scope. A model-supplied session ID, runtime
// token inherited by a child, or loopback alone is NOT sufficient.
type Authenticator interface{ Authenticate(*http.Request)(agentengine.SessionRef,error) }
type Policy interface{
 Allowed(context.Context,agentengine.SessionRef,string)bool
 Authorize(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error
 AuthorizeReceipt(context.Context,agentengine.SessionRef,string,string)error
 // ProjectResult must enforce redaction and remove credentials. It returns
 // bounded JSON or an error; no raw backend exception reaches the model.
 ProjectResult(context.Context,agentengine.SessionRef,string,[]byte)([]byte,error)
}
type Reconciler interface{ LookupOperation(context.Context,agentengine.SessionRef,string)(agentengine.MCPReceipt,error) }
// EffectAdmission persists run-scoped host effect intent before dispatch.
// FinishEffect may settle only a durable classified backend receipt. An
// Accepted receipt for a mutating/asynchronous tool must mean its external
// work has settled, not merely that a remote job was started. Backends which
// cannot establish that contract must return Unknown and reconcile later.
type EffectAdmission interface{
 BeginEffect(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error
 FinishEffect(context.Context,agentengine.SessionRef,string,string,agentengine.SubmitReceipt)error
}
// ReviewAdmission is optional only for read-only, non-reviewed tools.
// Prepare may publish a pending owner review, but cannot dispatch work.
// Consume runs after both durable operation and effect intents exist.
var ErrReviewRequired=errors.New("owner review required before dispatch")
type ReviewAdmission interface{
 PrepareReview(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error
 ConsumeReview(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error
}
func requiresReview(name string)bool{
 switch name{case "ssh_execute","ssh_read_file","ssh_transfer","database_query","database_execute","run_task","collect_specialized":return true};return false
}
// HostRecovery is explicitly configured by the trusted host and may observe
// previously dispatched work only. It must never dispatch a service request.
type HostRecovery interface{
 LookupSettled(context.Context,agentengine.SessionRef,string,string)(agentengine.MCPReceipt,error)
 ProjectSettled(context.Context,agentengine.SessionRef,string,[]byte)([]byte,error)
}
type Bridge struct{
 HostRecovery HostRecovery
 Auth Authenticator;Policy Policy;Executor agentengine.MCPExecutor;Journal *operation.Journal;Receipts *ReceiptStore
 Reconciler Reconciler
 Effects EffectAdmission
 Reviews ReviewAdmission
}
type rpcRequest struct{JSONRPC string `json:"jsonrpc"`;ID json.RawMessage `json:"id,omitempty"`;Method string `json:"method"`;Params json.RawMessage `json:"params,omitempty"`}
type rpcError struct{Code int `json:"code"`;Message string `json:"message"`}
type rpcResponse struct{JSONRPC string `json:"jsonrpc"`;ID json.RawMessage `json:"id"`;Result any `json:"result,omitempty"`;Error *rpcError `json:"error,omitempty"`}
func respond(w http.ResponseWriter,id json.RawMessage,value any,err *rpcError){if len(id)==0{id=json.RawMessage("null")};w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");_ = json.NewEncoder(w).Encode(rpcResponse{"2.0",id,value,err})}
func rpcFail(w http.ResponseWriter,id json.RawMessage,code int,msg string){respond(w,id,nil,&rpcError{code,msg})}
func validID(id json.RawMessage)bool{if len(id)==0||len(id)>256||!validJSON(id){return false};var v any;if json.Unmarshal(id,&v)!=nil{return false};switch v.(type){case string,float64:return true};return false}
func resource(ref agentengine.SessionRef)(string,error){digest,e:=operation.Digest([]string{ref.ConversationID,ref.ExternalID});return "mcp:"+digest,e}
func backendID(ref agentengine.SessionRef,id string)(string,error){digest,e:=operation.Digest(struct{Ref agentengine.SessionRef;ID string}{ref,id});return "tdmcp_"+digest,e}
func validRef(ref agentengine.SessionRef)bool{return ref.Engine!=agentengine.NativeEngine&&ref.Engine!=""&&ref.ConversationID!=""&&ref.Validate(ref.Scope,ref.Engine)==nil}
func(b *Bridge) ready()bool{return b!=nil&&b.Auth!=nil&&b.Policy!=nil&&b.Executor!=nil&&b.Journal!=nil&&b.Receipts!=nil&&b.Effects!=nil}
func(b *Bridge) live(r *http.Request,ref agentengine.SessionRef)error{current,e:=b.Auth.Authenticate(r);if e!=nil||current!=ref||!validRef(current){return agentengine.ErrScope};return nil}

// ServeHTTP is a stateless JSON-only Streamable HTTP MCP endpoint. Host must
// bind it to a private transport; it is not registered on the public server.
func(b *Bridge) ServeHTTP(w http.ResponseWriter,r *http.Request){
 if !b.ready(){http.Error(w,"MCP unavailable",503);return};if r.Method!=http.MethodPost{w.Header().Set("Allow","POST");http.Error(w,"method not allowed",405);return};if r.URL.RawQuery!=""||r.Header.Get("Origin")!=""{http.Error(w,"MCP denied",403);return}
 ref,e:=b.Auth.Authenticate(r);if e!=nil||!validRef(ref){http.Error(w,"MCP denied",403);return}
 ct,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if e!=nil||ct!="application/json"{http.Error(w,"invalid content type",415);return}
 r.Body=http.MaxBytesReader(w,r.Body,maxRPCBody);raw,e:=io.ReadAll(r.Body);var req rpcRequest;if e!=nil||!strict(raw,&req)||req.JSONRPC!="2.0"||req.Method==""{rpcFail(w,nil,-32600,"invalid request");return}
 if req.Method=="notifications/initialized"&&len(req.ID)==0{w.WriteHeader(202);return};if !validID(req.ID){rpcFail(w,nil,-32600,"request ID required");return}
 ctx,cancel:=context.WithTimeout(r.Context(),60*time.Second);defer cancel();r=r.WithContext(ctx)
 switch req.Method{
 case "initialize":var params struct{ProtocolVersion string `json:"protocolVersion"`;Capabilities map[string]json.RawMessage `json:"capabilities"`;ClientInfo map[string]json.RawMessage `json:"clientInfo"`};if !strict(req.Params,&params)||params.ProtocolVersion==""{rpcFail(w,req.ID,-32602,"invalid initialize");return};respond(w,req.ID,map[string]any{"protocolVersion":protocolVersion,"capabilities":map[string]any{"tools":map[string]bool{"listChanged":false}},"serverInfo":map[string]string{"name":"taskdeck-specialized","version":"1"}},nil)
 case "ping":respond(w,req.ID,map[string]any{},nil)
 case "tools/list":
  if len(req.Params)>0&&string(req.Params)!="null"{var params struct{};if !strict(req.Params,&params){rpcFail(w,req.ID,-32602,"invalid list");return}}
  out:=make([]map[string]any,0);for _,t:=range tools{if b.Policy.Allowed(ctx,ref,t.name)&&(!requiresReview(t.name)||b.Reviews!=nil){out=append(out,t.schema())}};if b.Policy.Allowed(ctx,ref,statusTool){out=append(out,tool{name:statusTool,description:"Look up a previous authorized operation; never re-execute it."}.schema())};respond(w,req.ID,map[string]any{"tools":out},nil)
 case "tools/call":
  var params struct{Name string `json:"name"`;Arguments json.RawMessage `json:"arguments"`};if !strict(req.Params,&params)||!b.Policy.Allowed(ctx,ref,params.Name){rpcFail(w,req.ID,-32602,"tool unavailable");return}
  if params.Name==statusTool{id,_,e:=(tool{name:statusTool}).arguments(params.Arguments);if e!=nil{rpcFail(w,req.ID,-32602,"invalid arguments");return};value,e:=b.status(r,ref,id);b.finish(w,req.ID,value,e);return}
  t,ok:=findTool(params.Name);if !ok{rpcFail(w,req.ID,-32602,"tool unavailable");return};id,args,e:=t.arguments(params.Arguments);if e!=nil{rpcFail(w,req.ID,-32602,"invalid arguments");return};value,e:=b.call(r,ref,t.name,id,args);b.finish(w,req.ID,value,e)
 default:rpcFail(w,req.ID,-32601,"method not found")
 }
}
func(b *Bridge) finish(w http.ResponseWriter,id json.RawMessage,value any,e error){
 isError:=e!=nil;if e!=nil{msg:="operation unavailable";if errors.Is(e,ErrReviewRequired){msg="owner review required; no service dispatched. Only the identical operation ID and arguments may be presented again after approval."}else if errors.Is(e,operation.ErrUnknown)||errors.Is(e,operation.ErrBusy){msg="operation outcome unresolved; use operation_status, do not retry"};value=map[string]string{"status":"unresolved_or_denied","message":msg}}
 raw,err:=json.Marshal(value);if err!=nil||len(raw)>maxResult+4096{raw=[]byte(`{"status":"result_unavailable"}`);isError=true};respond(w,id,map[string]any{"content":[]map[string]string{{"type":"text","text":string(raw)}},"isError":isError},nil)
}
func(b *Bridge) persist(ctx context.Context,ref agentengine.SessionRef,name,id,backend string,result agentengine.MCPReceipt)(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};if result.OperationID!=backend{return unknown,operation.ErrUnknown}
 switch result.Certainty{case agentengine.NotAccepted:return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil;case agentengine.Accepted:default:return unknown,operation.ErrUnknown}
 if len(result.Result)>maxResult{return unknown,operation.ErrUnknown};safe,e:=b.Policy.ProjectResult(ctx,ref,name,result.Result);if e!=nil||len(safe)>maxResult||!validJSON(safe){return unknown,operation.ErrUnknown};digest,e:=b.Receipts.Put(ref,id,name,safe);if e!=nil{return unknown,e};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:digest,Correlation:backend},nil
}
func(b *Bridge) call(r *http.Request,ref agentengine.SessionRef,name,id string,args []byte)(any,error){
 ctx:=r.Context();res,e:=resource(ref);if e!=nil{return nil,e};backend,e:=backendID(ref,id);if e!=nil{return nil,e};req:=agentengine.MCPRequest{OperationID:backend,Tool:name,Arguments:args}
 if e=b.live(r,ref);e!=nil{return nil,e};if e=b.Policy.Authorize(ctx,ref,req);e!=nil{return nil,e};digest,e:=operation.Digest(req);if e!=nil{return nil,e}
 reviewed:=requiresReview(name)
 if reviewed{
  if b.Reviews==nil{return nil,agentengine.ErrUnsupported}
  // Do not publish a second review for an existing journal record.
  if _,e=b.Journal.Lookup(ref.Scope,res,id);errors.Is(e,os.ErrNotExist){
   if e=b.Reviews.PrepareReview(ctx,ref,req);e!=nil{return nil,e}
  }else if e!=nil{return nil,e}
 }
 receipt,e:=b.Journal.Do(ctx,ref.Scope,res,id,"mcp:"+name,digest,func()(agentengine.SubmitReceipt,error){
  rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
  if e:=b.live(r,ref);e!=nil{return rejected,e};if !b.Policy.Allowed(ctx,ref,name){return rejected,agentengine.ErrScope};if e:=b.Policy.Authorize(ctx,ref,req);e!=nil{return rejected,e}
  if e:=b.Effects.BeginEffect(ctx,ref,req);e!=nil{return rejected,e}
  if reviewed{
   if e:=b.Reviews.ConsumeReview(ctx,ref,req);e!=nil{return unknown,operation.ErrUnknown}
  }
  // Review may take time. Recheck native caller and live grants again
  // after consuming approval, immediately before entering the backend.
  if e:=b.live(r,ref);e!=nil{return rejected,nil}
  if !b.Policy.Allowed(ctx,ref,name){return rejected,nil}
  if e:=b.Policy.Authorize(ctx,ref,req);e!=nil{return rejected,nil}
  result,e:=b.Executor.Execute(ctx,ref,req)
  // Only an explicit matching negative receipt is proof that no service
  // dispatch occurred. Transport failures and unclassified errors stay
  // Unknown. Finish the durable run fence even when denial carries an error.
  if e!=nil&&(result.OperationID!=backend||result.Certainty!=agentengine.NotAccepted){return unknown,operation.ErrUnknown}
  return b.persist(ctx,ref,name,id,backend,result)
 });if e!=nil{return nil,e}
 // The operation journal and sanitized result are already durable. A crash
 // before finishing the run ledger can be repaired by replaying the receipt
 // only; the backend must never be dispatched again.
 if e=b.Effects.FinishEffect(ctx,ref,backend,name,receipt);e!=nil{return nil,e}
 return b.projectReceipt(r,ref,name,id,receipt)
}
func(b *Bridge) projectReceipt(r *http.Request,ref agentengine.SessionRef,name,id string,receipt agentengine.SubmitReceipt)(any,error){
 if e:=b.live(r,ref);e!=nil{return nil,e};ctx:=r.Context();if !b.Policy.Allowed(ctx,ref,name){return nil,agentengine.ErrScope};if e:=b.Policy.AuthorizeReceipt(ctx,ref,name,id);e!=nil{return nil,e}
 if receipt.Certainty!=agentengine.Accepted{return map[string]string{"operation_id":id,"certainty":string(receipt.Certainty)},nil}
 value,e:=b.Receipts.Get(ref,id,name,receipt.ExternalMessageID);if e!=nil{return nil,e};safe,e:=b.Policy.ProjectResult(ctx,ref,name,value);if e!=nil||len(safe)>maxResult||!validJSON(safe){return nil,operation.ErrStorage};return map[string]any{"operation_id":id,"certainty":receipt.Certainty,"result":json.RawMessage(safe)},nil
}
func(b *Bridge) status(r *http.Request,ref agentengine.SessionRef,id string)(any,error){
 ctx:=r.Context();res,e:=resource(ref);if e!=nil{return nil,e};record,e:=b.Journal.Lookup(ref.Scope,res,id);if e!=nil{return nil,e};name:=strings.TrimPrefix(record.Kind,"mcp:");if _,ok:=findTool(name);!ok||!b.Policy.Allowed(ctx,ref,name){return nil,agentengine.ErrScope};if e=b.Policy.AuthorizeReceipt(ctx,ref,name,id);e!=nil{return nil,e}
 receipt:=record.Receipt
 if receipt.Certainty==agentengine.Unknown&&b.Reconciler!=nil{backend,e:=backendID(ref,id);if e!=nil{return nil,e};receipt,e=b.Journal.ReconcileAccepted(ctx,ref.Scope,res,id,record.Kind,func()(agentengine.SubmitReceipt,error){unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown};if e:=b.live(r,ref);e!=nil{return unknown,e};if e:=b.Policy.AuthorizeReceipt(ctx,ref,name,id);e!=nil{return unknown,e};result,e:=b.Reconciler.LookupOperation(ctx,ref,backend);if e!=nil||result.Certainty!=agentengine.Accepted{return unknown,operation.ErrUnknown};return b.persist(ctx,ref,name,id,backend,result)});if e!=nil{return nil,e}}
 backend,e:=backendID(ref,id);if e!=nil{return nil,e}
 if receipt.Certainty!=agentengine.Unknown{if e=b.Effects.FinishEffect(ctx,ref,backend,name,receipt);e!=nil{return nil,e}}
 return b.projectReceipt(r,ref,name,id,receipt)
}
