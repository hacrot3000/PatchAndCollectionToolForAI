package v2

import(
 "context"
 "fmt"
 "net/http"
 "strings"
 "testing"
)
func TestTerminalTurnRequiresPersistedExactOutcome(t *testing.T){
 const idle=`{"id":"msg_end","type":"idle","outcome":"succeeded","time":{"created":40}}`
 const answer=`{"id":"msg_a","type":"assistant","time":{"created":20,"completed":30},"content":[{"type":"tool","state":{"status":"completed"}}]}`
 const user=`{"id":"msg_input","type":"user","time":{"created":10}}`
 for _,tc:=range []struct{name,history string;ok bool}{
  {"valid",idle+","+answer+","+user,true},
  {"interrupted",strings.Replace(idle,"succeeded","interrupted",1)+","+user,true},
  {"failed",strings.Replace(idle,"succeeded","failed",1)+","+answer+","+user,true},
  {"idle missing",answer+","+user,false},
  {"unsettled tool",idle+","+strings.Replace(answer,"completed\"}}","running\"}}",1)+","+user,false},
  {"wrong user",idle+","+answer+","+strings.Replace(user,"msg_input","msg_other",1),false},
  {"old idle",strings.Replace(idle,"40","5",1)+","+user,false},
  {"new user",strings.Replace(user,"msg_input","msg_new",1)+","+idle+","+answer+","+user,false},
  {"missing target",idle+","+answer,false},
  {"invalid outcome",strings.Replace(idle,"succeeded","unknown",1)+","+user,false},
  {"unfinished assistant",idle+","+strings.Replace(answer,`"completed":30`,`"completed":0`,1)+","+user,false},
 }{t.Run(tc.name,func(t *testing.T){
  c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){
   if r.Method!="GET"{t.Error("unexpected mutation")}
   switch r.URL.Path{case "/api/session/ses_root":fmt.Fprint(w,`{"data":{"id":"ses_root","projectID":"p","location":{"directory":"/work"}}}`);case "/api/session/ses_root/message":fmt.Fprintf(w,`{"data":[%s],"cursor":{}}`,tc.history);default:t.Error(r.URL.Path);w.WriteHeader(404)}
  });v,e:=c.TerminalTurn(context.Background(),"ses_root","msg_input",SessionLocation{"p","/work"});if (e==nil)!=tc.ok||(tc.ok&&(v.UserMessageID!="msg_input"||v.IdleMessageID!="msg_end")){t.Fatal(v,e)}
 })}
}
func TestQuiescentRejectsPendingNativeWork(t *testing.T){
 for _,scenario:=range []string{"clear","active","inbox","permission","form","missing inbox"}{t.Run(scenario,func(t *testing.T){
  c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){
   switch r.URL.Path{
   case "/api/session/ses_root":fmt.Fprint(w,`{"data":{"id":"ses_root","projectID":"p","location":{"directory":"/work"}}}`)
   case "/api/session/active":if scenario=="active"{fmt.Fprint(w,`{"data":{"ses_root":{"type":"running"}}}`)}else{fmt.Fprint(w,`{"data":{}}`)}
   case "/api/session/ses_root/inbox":if scenario=="inbox"{fmt.Fprint(w,`{"data":[{"id":"msg_input"}]}`)}else if scenario=="missing inbox"{fmt.Fprint(w,`{}`)}else{fmt.Fprint(w,`{"data":[]}`)}
   case "/api/session/ses_root/permission":if scenario=="permission"{fmt.Fprint(w,`{"data":[{"id":"per_a","sessionID":"ses_root","action":"read","resources":["x"]}]}`)}else{fmt.Fprint(w,`{"data":[]}`)}
   case "/api/session/ses_root/form":if scenario=="form"{fmt.Fprint(w,`{"data":[{"id":"frm_a","sessionID":"ses_root","fields":[{"key":"x"}]}]}`)}else{fmt.Fprint(w,`{"data":[]}`)}
   default:t.Error(r.URL.Path);w.WriteHeader(404)}
  });if e:=c.Quiescent(context.Background(),"ses_root",SessionLocation{"p","/work"});(e==nil)!=(scenario=="clear"){t.Fatal(e)}
 })}
}
