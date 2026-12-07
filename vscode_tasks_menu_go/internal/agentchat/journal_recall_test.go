package agentchat

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestJournalRecallExactActiveArchivedAndScope(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 s,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]HistoryItem{{Type:"user",Content:"goal"}}
 body:="source tiếng Việt\n"+strings.Repeat("exact receipt ",100)
 for i:=0;i<130;i++{
  id:=fmt.Sprintf("read-%d",i)
  content:=fmt.Sprintf("source-%d",i);if i==0{content=body}
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:content})
 }
 x,e=s.Save(x,0);if e!=nil||x.HistoryArchiveParts==0{t.Fatal("archive fixture",e)}
 s,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 digest:=BodyDigest([]byte(body))
 read:=func(owner,workspace,project,hash string,start,end int)(JournalRecall,error){return s.RecallJournalReceipt(x.ID,owner,workspace,project,x.Revision,hash,start,end)}
 got,e:=read(x.Owner,x.Workspace,x.ProjectID,digest,1,14)
 if e!=nil||got.Text!=body[:got.End]||got.Total!=len(body)||!got.Partial||got.End>14{t.Fatal("archived exact excerpt",got,e)}
 got,e=read(x.Owner,x.Workspace,x.ProjectID,digest,1,len(body))
 if e!=nil||got.Text!=body||got.Partial{t.Fatal("full historical receipt",e)}
 active:="source-129"
 got,e=read(x.Owner,x.Workspace,x.ProjectID,BodyDigest([]byte(active)),1,100)
 if e!=nil||got.Text!=active||got.Partial{t.Fatal("active receipt unavailable",e)}
 for _,scope:=range [][3]string{{"other",x.Workspace,x.ProjectID},{x.Owner,"/other",x.ProjectID},{x.Owner,x.Workspace,"other"}}{
  if _,e=read(scope[0],scope[1],scope[2],digest,1,10);e==nil{t.Fatal("foreign scope")}
 }
 if _,e=read(x.Owner,x.Workspace,x.ProjectID,digest,1,JournalRecallMaxBytes+1);e==nil{t.Fatal("unbounded range")}
 if _,e=read(x.Owner,x.Workspace,x.ProjectID,BodyDigest([]byte("missing")),1,10);e==nil{t.Fatal("invented receipt")}
 // Integrity corruption is unavailable, not proof of absence.
 path:=s.historyArchivePath(x.ID,1)
 raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 var rec historyArchiveSegment
 if json.Unmarshal(raw,&rec)!=nil{t.Fatal("archive fixture")}
 rec.Items[0].Content+="tamper"
 raw,_=json.Marshal(rec);if e=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
 if _,e=read(x.Owner,x.Workspace,x.ProjectID,digest,1,10);e==nil{t.Fatal("corrupt archive read")}
}

func TestJournalRecallMatchesCompactWireButNotMutation(t *testing.T){
 c:=HistoryItem{Type:"function_call",Name:AIManifestToolName,CallID:"manifest",Arguments:"{}"}
 o:=HistoryItem{Type:"function_call_output",CallID:c.CallID,Content:`{"status":"PASS","name":"doc","content":"exact text"}`}
 projected:=CompactProviderHistory([]HistoryItem{c,o})
 if projected[1].Content==o.Content{t.Fatal("fixture not projected")}
 if got,ok:=journalRecallMatch([]HistoryItem{c,o},BodyDigest([]byte(projected[1].Content)));!ok||got!=projected[1].Content{t.Fatal("compact wire receipt missing")}
 c.Name="taskdeck_submit_patch"
 if _,ok:=journalRecallMatch([]HistoryItem{c,o},BodyDigest([]byte(o.Content)));ok{t.Fatal("mutation ledger exposed")}
 if _,ok:=journalRecallMatch([]HistoryItem{o},BodyDigest([]byte(o.Content)));ok{t.Fatal("unpaired receipt exposed")}
}

func TestJournalRecallArchivedAssistantDecision(t *testing.T){
 s,e:=NewStore(filepath.Join(t.TempDir(),"private"));if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 decision:="Hypothesis: verify migration before any write. Kết luận chưa xác minh."
 x.History=[]HistoryItem{{Type:"user",Content:"goal"},{Type:"assistant",Content:decision}}
 for i:=0;i<260;i++{x.History=append(x.History,HistoryItem{Type:"assistant",Content:fmt.Sprintf("finding %d",i)})}
 x,e=s.Save(x,0);if e!=nil||x.HistoryArchiveParts==0{t.Fatal("archive fixture",e)}
 got,e:=s.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,BodyDigest([]byte(decision)),1,len(decision))
 if e!=nil||got.Text!=decision||got.Partial{t.Fatal("decision recall failed",e)}
}

func TestRecallJournalHistoryBoundSnapshotExactBytes(t *testing.T){
 body:="aệb"
 call:=HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"a"}
 output:=HistoryItem{Type:"function_call_output",CallID:"a",Content:body}
 digest:=BodyDigest([]byte(body))
 h:=[]HistoryItem{call,output}
 got,e:=RecallJournalHistory(h,digest,1,3)
 if e!=nil||got.Text!="a"||got.End!=1||!got.Partial{t.Fatal(got,e)}
 got,e=RecallJournalHistory(h,digest,2,4)
 if e!=nil||got.Text!="ệ"||got.End!=4{t.Fatal(got,e)}
 for _,rows:=range [][]HistoryItem{{output},{call,output,output},{call,call,output},{output,call},{ {Type:"function_call",Name:"taskdeck_database_execute",CallID:"a"},output }}{
  if _,e=RecallJournalHistory(rows,digest,1,5);e==nil{t.Fatal("ambiguous or forbidden receipt")}
 }
 if _,e=RecallJournalHistory(h,digest,3,5);e==nil{t.Fatal("accepted mid-character range")}
}
