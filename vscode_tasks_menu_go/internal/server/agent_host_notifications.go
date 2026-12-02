package server

import (
 "context"
 "log"
 "os"
 "os/exec"
 "runtime"
 "strings"
 "time"
)

const agentHostNotificationPoll = 8*time.Second
const agentHostNotificationTimeout = 3*time.Second
const agentHostNotificationBurst = 6

// Fixed, non-sensitive titles. No prompt, answer, workspace path, shell
// command, database value, provider error or conversation title is sent.
var agentHostNotificationTitles = map[string]string{
 "question":"Agent needs your answer",
 "approval":"Agent needs your approval",
 "completed":"Agent turn finished",
 "attention":"Agent needs attention",
 "failed":"Agent failed",
 "stopped":"Agent stopped",
}

func agentHostNotificationCategories(raw string)map[string]bool{
 if strings.TrimSpace(raw)==""{raw="question,approval,completed,attention,failed"}
 out:=map[string]bool{}
 for _,part:=range strings.Split(raw,","){
  k:=strings.ToLower(strings.TrimSpace(part))
  if _,ok:=agentHostNotificationTitles[k];ok{out[k]=true}
 }
 return out
}
func agentHostNotificationCategory(r agentTabActivity)string{
 if r.State=="input"{
  if r.InputKind=="question"{return "question"}
  return "approval"
 }
 if _,ok:=agentHostNotificationTitles[r.State];ok{return r.State}
 return ""
}
type agentHostNotificationTracker struct{
 initialized bool
 previous map[string]agentTabActivity
}
func(t *agentHostNotificationTracker) observe(rows []agentTabActivity,enabled map[string]bool)[]string{
 next:=make(map[string]agentTabActivity,len(rows))
 events:=make([]string,0)
 for _,row:=range rows{
  next[row.ID]=row
  if !t.initialized{continue}
  kind:=agentHostNotificationCategory(row)
  if !enabled[kind]{continue}
  old,exists:=t.previous[row.ID]
  // New pending input after startup deserves attention. Other previously
  // unseen terminal states may be restored history, not a new completion.
  if !exists{
   if row.State=="input"{events=append(events,kind)}
   continue
  }
  if old.State!=row.State||(row.State=="input"&&row.EventKey!=""&&row.EventKey!=old.EventKey){
   events=append(events,kind)
  }
 }
 // Advance before attempting OS delivery. No replay on ambiguous delivery.
 t.previous=next
 t.initialized=true
 return events
}

// No shell, PATH lookup, configurable command, privilege switching or
// desktop-session discovery. The daemon must inherit its own desktop
// session environment from its launching user.
func agentHostNotificationCommand(platform,title string)(string,[]string){
 body:="Open TaskDeck to view Agent status."
 switch platform{
 case "linux":
  return "/usr/bin/notify-send",[]string{"--app-name=TaskDeck","--urgency=normal","--",title,body}
 case "darwin":
  return "/usr/bin/osascript",[]string{"-e","on run argv","-e","display notification (item 2 of argv) with title (item 1 of argv)","-e","end run",title,body}
 default:
  return "",nil
 }
}
func agentHostNotificationAvailable(platform string)bool{
 path,_:=agentHostNotificationCommand(platform,"")
 if path==""{return false}
 info,err:=os.Stat(path)
 return err==nil&&info.Mode().IsRegular()&&info.Mode().Perm()&0111!=0
}
func agentHostNotificationSend(ctx context.Context,kind string)error{
 label,ok:=agentHostNotificationTitles[kind]
 if !ok{label="Multiple Agent status changes"}
 path,args:=agentHostNotificationCommand(runtime.GOOS,"TaskDeck: "+label)
 ctx,cancel:=context.WithTimeout(ctx,agentHostNotificationTimeout)
 defer cancel()
 // Discard command stdout/stderr: desktop diagnostics may expose local
 // environment. Errors are reported generically by the monitoring loop.
 return exec.CommandContext(ctx,path,args...).Run()
}

func(s *Server) startAgentHostNotifications(ctx context.Context){
 // Host-local administrative opt-in only. Shared-server owners must not
 // be allowed to cause notifications on an administrator's desktop.
 if s.Config.SharedServerEnabled||os.Getenv("TASKDECK_AGENT_HOST_NOTIFY")!="1"{return}
 if os.Geteuid()==0||!agentHostNotificationAvailable(runtime.GOOS){
  log.Print("TaskDeck Agent host notifications unavailable (desktop helper or non-root desktop account required)")
  return
 }
 categories:=agentHostNotificationCategories(os.Getenv("TASKDECK_AGENT_HOST_NOTIFY_EVENTS"))
 if len(categories)==0{return}
 log.Print("TaskDeck Agent host notifications enabled (local desktop, best effort)")
 tracker:=agentHostNotificationTracker{}
 var lastWarning time.Time
 warn:=func(){
  if time.Since(lastWarning)>=time.Minute{log.Print("TaskDeck Agent host notification unavailable; check desktop session or notification settings");lastWarning=time.Now()}
 }
 scan:=func(){
  if ctx.Err()!=nil{return}
  store,err:=s.agentChatStore();if err!=nil{warn();return}
  sessions,err:=store.List("local");if err!=nil{warn();return}
  rows,err:=s.agentTabActivitySnapshot("local",sessions);if err!=nil{warn();return}
  events:=tracker.observe(rows,categories)
  // One bounded burst per sampled snapshot, with a generic summary instead
  // of flooding the desktop when many conversations change simultaneously.
  if len(events)>agentHostNotificationBurst{events=append(events[:agentHostNotificationBurst-1],"summary")}
  for _,kind:=range events{
   if ctx.Err()!=nil{return}
   if err:=agentHostNotificationSend(ctx,kind);err!=nil{warn();break}
  }
 }
 scan()
 ticker:=time.NewTicker(agentHostNotificationPoll)
 defer ticker.Stop()
 for{
  select{
  case <-ctx.Done():return
  case <-ticker.C:scan()
  }
 }
}
