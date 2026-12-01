package server

import (
 "context"
 "strings"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

const maxUCEPreviewCalls=4

type ucePreviewBuffer struct {
 name string
 raw string
 limited bool
 last time.Time
 view uce.StreamPreview
}
type ucePreviewAttempt struct {
 calls map[string]*ucePreviewBuffer
 order []string
}

func (a *ucePreviewAttempt) observe(ctx context.Context,e agentchat.StreamEvent) {
 if ctx.Err()!=nil||e.CallID==""||len(e.CallID)>256{return}
 switch e.Type{
 case "tool.call.delta","response.function_call_arguments.delta","response.output_item.added","response.output_item.done":
 default:return
 }
 if a.calls==nil{a.calls=map[string]*ucePreviewBuffer{}}
 b:=a.calls[e.CallID]
 if b==nil{
  if len(a.calls)>=maxUCEPreviewCalls{return}
  b=&ucePreviewBuffer{};a.calls[e.CallID]=b;a.order=append(a.order,e.CallID)
 }
 if e.CallName!=""{b.name=e.CallName}
 if b.name!=""&&b.name!=uce.ToolName{b.raw="";b.limited=true;return}
 if b.limited{return}
 // The Responses accumulator emits only a missing suffix on item.done.
 // Injected transports may repeat a complete exact prefix instead.
 delta:=e.Arguments
 if e.Type=="response.output_item.done"&&b.raw!=""&&strings.HasPrefix(delta,b.raw){delta=strings.TrimPrefix(delta,b.raw)}
 if len(delta)>uce.MaxStreamPreviewArguments-len(b.raw){
  b.raw="";b.limited=true;b.view=uce.StreamPreview{Provisional:true,State:"limited"};return
 }
 b.raw+=delta
 if b.name!=uce.ToolName{return}
 now:=time.Now()
 if !b.last.IsZero()&&now.Sub(b.last)<200*time.Millisecond&&e.Type!="response.output_item.done"{
  // Never show stale counts when newer arguments have not been parsed.
  b.view=uce.StreamPreview{Provisional:true,State:"waiting"};return
 }
 b.last=now
 // Syntax only: no registry, compiler, source I/O, or approval on SSE.
 b.view=uce.ProvisionalStreamPreview(ctx,b.raw,nil)
}
func (a *ucePreviewAttempt) views()[]uce.StreamPreview{
 var out []uce.StreamPreview
 for _,id:=range a.order{
  b:=a.calls[id]
  if b.name==uce.ToolName&&b.view.Provisional{out=append(out,b.view)}
 }
 return out
}

type uceRunPreviewKey struct{workspace,owner,run string}
var uceRunPreviewMu sync.Mutex
var uceRunPreviews=map[uceRunPreviewKey]*ucePreviewAttempt{}

// Attempt-owned process memory. Late callbacks and cleanup cannot affect
// a replacement attempt. This is not a RunEvent or history record.
func beginUCERunPreview(workspace,owner,run string,ctx context.Context)(func(agentchat.StreamEvent),func()){
 key:=uceRunPreviewKey{workspace,owner,run}
 a:=&ucePreviewAttempt{}
 uceRunPreviewMu.Lock();uceRunPreviews[key]=a;uceRunPreviewMu.Unlock()
 return func(e agentchat.StreamEvent){
  uceRunPreviewMu.Lock();defer uceRunPreviewMu.Unlock()
  if uceRunPreviews[key]==a{a.observe(ctx,e)}
 },func(){
  uceRunPreviewMu.Lock();defer uceRunPreviewMu.Unlock()
  if uceRunPreviews[key]==a{delete(uceRunPreviews,key)}
 }
}
func uceRunPreviewViews(workspace,owner,run string)[]uce.StreamPreview{
 uceRunPreviewMu.Lock();defer uceRunPreviewMu.Unlock()
 if a:=uceRunPreviews[uceRunPreviewKey{workspace,owner,run}];a!=nil{return a.views()}
 return nil
}
