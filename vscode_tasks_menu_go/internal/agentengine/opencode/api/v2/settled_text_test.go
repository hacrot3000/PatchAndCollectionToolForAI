package v2

import(
 "context"
 "fmt"
 "net/http"
 "strings"
 "testing"
)

func TestSettledRootTextRejectsIncompleteAndUnsettledHistory(t *testing.T){
 const user1=`{"id":"msg_1","type":"user","text":"first","time":{"created":10}}`
 const a1=`{"id":"msg_a1","type":"assistant","time":{"created":20,"completed":30},"content":[{"type":"reasoning","text":"PRIVATE_REASON"},{"type":"text","text":"answer"},{"type":"tool","text":"PRIVATE_TOOL","state":{"status":"completed"}}]}`
 const idle1=`{"id":"msg_e1","type":"idle","outcome":"succeeded","time":{"created":40}}`
 const user2=`{"id":"msg_2","type":"user","text":"second","time":{"created":50}}`
 const idle2=`{"id":"msg_e2","type":"idle","outcome":"interrupted","time":{"created":60}}`
 full:=strings.Join([]string{idle2,user2,idle1,a1,user1},",")
 for _,tc:=range []struct{name,history,cursor string;accepted []string;ok bool}{
  {"complete",full,`{}`,[]string{"msg_2","msg_1"},true},
  {"truncated",full,`{"next":"more"}`,[]string{"msg_1","msg_2"},false},
  {"unknown user",full,`{}`,[]string{"msg_1"},false},
  {"missing receipt",full,`{}`,[]string{"msg_1","msg_2","msg_3"},false},
  {"unsettled native",user2+","+idle1+","+a1+","+user1,`{}`,[]string{"msg_1","msg_2"},false},
  {"unfinished tool",strings.Replace(full,`"status":"completed"`,`"status":"running"`,1),`{}`,[]string{"msg_1","msg_2"},false},
  {"completion after idle",strings.Replace(full,`"completed":30`,`"completed":45`,1),`{}`,[]string{"msg_1","msg_2"},false},
 }{t.Run(tc.name,func(t *testing.T){
  c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){
   if r.Method!="GET"{t.Error("unexpected mutation")}
   switch r.URL.Path{case "/api/session/ses_root":fmt.Fprint(w,`{"data":{"id":"ses_root","projectID":"p","location":{"directory":"/work"}}}`);case "/api/session/ses_root/message":fmt.Fprintf(w,`{"data":[%s],"cursor":%s}`,tc.history,tc.cursor);default:t.Error(r.URL.Path);w.WriteHeader(404)}
  })
  rows,e:=c.SettledRootText(context.Background(),"ses_root",SessionLocation{"p","/work"},tc.accepted)
  if (e==nil)!=tc.ok{t.Fatal(rows,e)}
  if tc.ok&&(len(rows)!=3||rows[0].Text!="first"||rows[1].Text!="answer"||rows[2].Text!="second"){t.Fatal(rows)}
 })}
}
