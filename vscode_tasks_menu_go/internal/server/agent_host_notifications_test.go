package server

import(
 "reflect"
 "testing"
)

func TestAgentHostNotificationTransitions(t *testing.T){
 tracker:=agentHostNotificationTracker{}
 enabled:=agentHostNotificationCategories("")
 r:=agentTabActivity{ID:"c",State:"running"}
 if got:=tracker.observe([]agentTabActivity{r},enabled);len(got)!=0{t.Fatal("startup replay",got)}
 r.State="input";r.InputKind="question";r.EventKey="a"
 if got:=tracker.observe([]agentTabActivity{r},enabled);!reflect.DeepEqual(got,[]string{"question"}){t.Fatal(got)}
 if got:=tracker.observe([]agentTabActivity{r},enabled);len(got)!=0{t.Fatal("duplicate",got)}
 r.InputKind="approval";r.EventKey="b"
 if got:=tracker.observe([]agentTabActivity{r},enabled);!reflect.DeepEqual(got,[]string{"approval"}){t.Fatal(got)}
 r.State="queued"
 if got:=tracker.observe([]agentTabActivity{r},enabled);len(got)!=0{t.Fatal("continuation gap",got)}
 r.State="completed"
 if got:=tracker.observe([]agentTabActivity{r},enabled);!reflect.DeepEqual(got,[]string{"completed"}){t.Fatal(got)}
 r.State="stopped"
 if got:=tracker.observe([]agentTabActivity{r},enabled);len(got)!=0{t.Fatal("stop defaults off",got)}
 r.State="failed"
 if got:=tracker.observe([]agentTabActivity{r},enabled);!reflect.DeepEqual(got,[]string{"failed"}){t.Fatal(got)}
 if got:=tracker.observe([]agentTabActivity{r,{ID:"new",State:"input",InputKind:"question",EventKey:"x"},{ID:"restored",State:"completed"}},enabled);!reflect.DeepEqual(got,[]string{"question"}){t.Fatal("new pending vs historical terminal",got)}
 restart:=agentHostNotificationTracker{}
 if got:=restart.observe([]agentTabActivity{r},enabled);len(got)!=0{t.Fatal("restart replay",got)}
}
func TestAgentHostNotificationFixedCommands(t *testing.T){
 p,a:=agentHostNotificationCommand("linux","TaskDeck: Agent needs your answer")
 if p!="/usr/bin/notify-send"||len(a)!=5||a[2]!="--"{t.Fatal(p,a)}
 p,a=agentHostNotificationCommand("darwin","TaskDeck: Agent needs your answer")
 if p!="/usr/bin/osascript"||len(a)!=8||a[6]!="TaskDeck: Agent needs your answer"{t.Fatal(p,a)}
 p,a=agentHostNotificationCommand("windows","test")
 if p!=""||a!=nil{t.Fatal("unsupported host command")}
 if got:=agentHostNotificationCategories(" question, STOPPED, unknown ");!reflect.DeepEqual(got,map[string]bool{"question":true,"stopped":true}){t.Fatal(got)}
}
