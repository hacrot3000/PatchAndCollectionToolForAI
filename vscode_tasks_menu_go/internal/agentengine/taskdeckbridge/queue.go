package taskdeckbridge

import (
 "net/http"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func(a *API) messageQueue(w http.ResponseWriter,r *http.Request,id string,scope agentengine.Scope,binding agentengine.Binding,engine agentengine.Engine,route string){
 if r.URL.RawQuery!=""{fail(w,400,"invalid_request");return}
 queue,ok:=a.Runs.(agentengine.MessageQueue);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
 if r.Method==http.MethodGet&&route=="queue"{
  items,e:=queue.QueuedMessages(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}
  paused:=false;control,supported:=a.Runs.(agentengine.QueueControl)
  if supported{paused,e=control.QueuePaused(r.Context(),binding.Ref);if e!=nil{engineFailure(w,e);return}}
  if !a.liveObservation(w,r,id,scope,binding){return}
  if items==nil{items=[]agentengine.QueuedMessageView{}}
  _,retrySupported:=a.Runs.(agentengine.RejectedQueueRetry)
  write(w,200,map[string]any{"id":id,"queue":items,"paused":paused,"pause_supported":supported,"retry_supported":retrySupported});return
 }
 if r.Method!=http.MethodPost{fail(w,405,"method_not_allowed");return}
 if route=="queue-control"{
  control,ok:=a.Runs.(agentengine.QueueControl);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
  var req struct{Paused *bool `json:"paused"`}
  if !decode(w,r,&req){return};if req.Paused==nil{fail(w,400,"invalid_queue_control");return}
  if e:=control.SetQueuePaused(r.Context(),binding.Ref,*req.Paused);e!=nil{engineFailure(w,e);return}
  if !a.liveObservation(w,r,id,scope,binding){return}
  write(w,200,map[string]any{"id":id,"paused":*req.Paused});return
 }
 var item agentengine.QueuedMessageView
 var message string
 if route=="queue-retry"||route=="queue-discard"{
  retry,ok:=a.Runs.(agentengine.RejectedQueueRetry);if !ok{engineFailure(w,agentengine.ErrUnsupported);return}
  var req struct{MessageID string `json:"message_id"`;Replacement string `json:"replacement_id,omitempty"`}
  if !decode(w,r,&req){return};if req.MessageID==""||len(req.MessageID)>200||len(req.Replacement)>200{fail(w,400,"invalid_message");return}
  var err error
  if route=="queue-retry"{if req.Replacement==""||req.Replacement==req.MessageID{fail(w,400,"invalid_message");return};message=req.Replacement;item,err=retry.RetryRejected(r.Context(),engine,binding.Ref,req.MessageID,message)}else{if req.Replacement!=""{fail(w,400,"invalid_message");return};message=req.MessageID;item,err=retry.DiscardRejected(r.Context(),binding.Ref,message)}
  if err!=nil{engineFailure(w,err);return};if route=="queue-discard"&&(item.State!="not_accepted"||item.RetryAvailable){fail(w,409,"queue_outcome_unresolved");return}
 }else if route=="queue-cancel"{
  var req struct{MessageID string `json:"message_id"`}
  if !decode(w,r,&req){return}
  if req.MessageID==""||len(req.MessageID)>200{fail(w,400,"invalid_message");return}
  message=req.MessageID
  receipt,e:=queue.CancelQueued(r.Context(),binding.Ref,message);if e!=nil{engineFailure(w,e);return}
  if receipt.State!="cancelled"{fail(w,409,"queue_outcome_unresolved");return};item=receipt
 }else{
  var req struct{MessageID string `json:"message_id"`;Text string `json:"text"`;Attachments []agentengine.AttachmentRef `json:"attachments"`}
  if !decode(w,r,&req){return}
  if req.MessageID==""||len(req.MessageID)>200||(strings.TrimSpace(req.Text)==""&&len(req.Attachments)==0)||len(req.Attachments)>16||len(req.Text)>64<<10{fail(w,400,"invalid_message");return}
  message=req.MessageID
  receipt,e:=queue.Enqueue(r.Context(),engine,binding.Ref,agentengine.SubmitRequest{MessageID:message,Text:req.Text,Attachments:req.Attachments});if e!=nil{engineFailure(w,e);return};item=receipt
 }
 if item.MessageID!=message||item.Sequence==0{fail(w,409,"queue_outcome_unresolved");return}
 // Confirm live membership, registry and exact binding before exposing even
 // metadata. A lost response is inspected with GET, never auto-enqueued.
 if !a.liveObservation(w,r,id,scope,binding){return}
 write(w,200,map[string]any{"id":id,"item":item})
}
