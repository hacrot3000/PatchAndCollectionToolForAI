package agentchat

import (
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestEvidencePinDurableBoundedAndScoped(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 s,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","p","m",Stateless);if e!=nil{t.Fatal(e)}
 text:="Decision: verify current source before mutation."
 digest:=BodyDigest([]byte(text))
 x.History=[]HistoryItem{{Type:"user",Content:"goal"},{Type:"assistant",Content:text},{Type:"assistant",Content:strings.Repeat("x",MaxEvidencePinBytes+1)}}
 for i:=0;i<MaxEvidencePins;i++{x.History=append(x.History,HistoryItem{Type:"assistant",Content:fmt.Sprintf("other %d",i)})}
 x,e=s.Save(x,0);if e!=nil{t.Fatal(e)}
 change:=func(op,hash string)([]EvidencePinRef,error){return s.ChangeEvidencePin(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,op,hash)}
 pins,e:=change("pin",digest)
 if e!=nil||len(pins)!=1||pins[0].Digest!="J"+digest{t.Fatal("pin failed",pins,e)}
 if pins,e=change("pin",digest);e!=nil||len(pins)!=1{t.Fatal("duplicate pin")}
 if _,e=change("pin",BodyDigest([]byte(strings.Repeat("x",MaxEvidencePinBytes+1))));e==nil{t.Fatal("large pin accepted")}
 if _,e=change("pin",BodyDigest([]byte("goal")));e==nil{t.Fatal("owner instruction incorrectly eligible")}
 for i:=0;i<MaxEvidencePins-1;i++{if _,e=change("pin",BodyDigest([]byte(fmt.Sprintf("other %d",i))));e!=nil{t.Fatal(e)}}
 if _,e=change("pin",BodyDigest([]byte(fmt.Sprintf("other %d",MaxEvidencePins-1))));e==nil{t.Fatal("pin capacity bypass")}
 if _,e=s.ChangeEvidencePin(x.ID,"other",x.Workspace,x.ProjectID,x.Revision,"unpin",digest);e==nil{t.Fatal("foreign unpin")}
 if _,e=s.ReadEvidencePinDigests(x.ID,x.Owner,x.Revision+1);e==nil{t.Fatal("stale read")}
 s,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 hashes,e:=s.ReadEvidencePinDigests(x.ID,x.Owner,x.Revision);if e!=nil||len(hashes)!=MaxEvidencePins||hashes[digest]!=digest{t.Fatal("restart lost pin",e)}
 // Archive the pinned decision, then simulate unavailable old archive.
 // The bounded private snapshot still returns exact bytes, never new proof.
 for i:=0;i<260;i++{x.History=append(x.History,HistoryItem{Type:"assistant",Content:fmt.Sprintf("more %d",i)})}
 x,e=s.Save(x,x.Revision);if e!=nil||x.HistoryArchiveParts==0{t.Fatal("archive fixture",e)}
 if e=os.Remove(s.historyArchivePath(x.ID,1));e!=nil{t.Fatal(e)}
 got,e:=s.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,digest,1,len(text));if e!=nil||got.Text!=text{t.Fatal("pin recall lost",e)}
 if pins,e=change("unpin",digest);e!=nil||len(pins)!=MaxEvidencePins-1{t.Fatal("unpin failed",e)}
 if _,e=s.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,digest,1,len(text));e==nil{t.Fatal("removed pin still available without archive")}
}
