package server

import (
 "encoding/json"
 "fmt"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Exercise actual request construction, journal archival/restoration,
// forced recovery projection, verified attempt audit and accepted-window
// reuse in one workload. No provider network or native mutation is run.
func TestAgentContextLongTaskArchiveRecoveryPinRecall(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 store,e:=agentchat.NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=agentchat.NewSession("local","/project","id","provider","model",agentchat.Stateless);if e!=nil{t.Fatal(e)}
 x.RetryMode=agentchat.RetryUnlimited
 goal:=agentchat.HistoryItem{Type:"user",Content:"Audit existing implementation"}
 decision:=agentchat.HistoryItem{Type:"assistant",Content:"Decision: verify unchanged schema before any mutation."}
 restriction:=agentchat.HistoryItem{Type:"user",Content:"Never change database schema."}
 long:=agentchat.HistoryItem{Type:"assistant",Content:strings.Repeat("historical analysis source ",8000)}
 x.History=[]agentchat.HistoryItem{goal,decision,restriction,long}
 for i:=0;i<130;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:"source "+id})
 }
 // Legal historical multi-call batch must not become orphan notes.
 x.History=append(x.History,
  agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"batch-a",Arguments:"{}"},
  agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"batch-b",Arguments:"{}"},
  agentchat.HistoryItem{Type:"function_call_output",CallID:"batch-a",Content:"exact batch A"},
  agentchat.HistoryItem{Type:"function_call_output",CallID:"batch-b",Content:"exact batch B"})
 x,e=store.Save(x,0);if e!=nil||x.HistoryArchiveParts==0{t.Fatal("archive fixture",e)}
 digest:=agentchat.BodyDigest([]byte(decision.Content))
 if _,e=store.ChangeEvidencePin(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,"pin",digest);e!=nil{t.Fatal("pin archived conclusion",e)}
 store,e=agentchat.NewStore(dir);if e!=nil{t.Fatal(e)}
 recalled,e:=store.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,digest,1,512)
 if e!=nil||recalled.Text!=decision.Content||recalled.Partial{t.Fatal("exact historical recall failed",e)}
 p:=agentchat.ProviderConfig{ID:"provider",APIType:"responses",Models:[]agentchat.ModelConfig{{ID:"model",MaxInputTokens:1024}}}
 m:=p.Models[0]
 server:=&Server{}
 c:=agentchat.RequestConfig{Model:"model",Mode:agentchat.Stateless,Instructions:"trusted policy",Next:[]agentchat.HistoryItem{{Type:"user",Content:"Continue audit"}},MaxOutputTokens:8192}
 original,e:=server.agentBuildCachedContextRequest(store,x,m,p,"key",c)
 if e!=nil||!strings.Contains(string(original),long.Content)||!strings.Contains(string(original),decision.Content){t.Fatal("full context lost before rejection",e)}
 pins,e:=store.ReadEvidencePinDigests(x.ID,x.Owner,x.Revision);if e!=nil{t.Fatal(e)}
 reduced,ok:=agentRetryContextPayloadWithPins(original,pins)
 if !ok||len(reduced)>=len(original)||strings.Contains(string(reduced),long.Content){t.Fatal("forced recovery did not shrink")}
 for _,value:=range []string{decision.Content,restriction.Content,"exact batch A","exact batch B","Continue audit"}{
  if strings.Count(string(reduced),value)!=1{t.Fatal("missing or duplicated mandatory evidence",value)}
 }
 // Persist the exact confirmed rejection and returned response, not a
 // simulated acceptance from token estimates or cache miss.
 now:=time.Now().UTC()
 x.Status="requesting_ai"
 x.ProviderRun=&agentchat.ProviderRun{ID:"run-long-context",Kind:"message",Phase:"sending",PayloadSHA256:agentchat.ProviderPayloadDigest(original),ProviderFingerprint:"provider-fingerprint",CreatedAt:now,UpdatedAt:now}
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 run:=x.ProviderRun.ID
 if _,e=store.RecordProviderAttempt(x.ID,x.Owner,run,1,original,false,agentchat.ProviderAttemptPolicy{Mode:agentchat.RetryUnlimited});e!=nil{t.Fatal(e)}
 if e=store.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,run,1,agentchat.ProviderPayloadDigest(original),agentchat.AttemptContextRejected,400,true);e!=nil{t.Fatal(e)}
 if _,e=store.RecordProviderAttempt(x.ID,x.Owner,run,2,reduced,false,agentchat.ProviderAttemptPolicy{Mode:agentchat.RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
 if e=store.RecordProviderAttemptOutcome(x.ID,x.Owner,run,2,agentchat.ProviderPayloadDigest(reduced),agentchat.AttemptResponse);e!=nil{t.Fatal(e)}
 if e=store.RememberContextRecoveryWindow(x.ID,x.Owner,run,2,p,"key",original,original,reduced);e!=nil{t.Fatal("accepted projection rejected",e)}
 x.History=append(x.History,c.Next...)
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"New verified conclusion"})
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 store,e=agentchat.NewStore(dir);if e!=nil{t.Fatal(e)}
 c.Next=[]agentchat.HistoryItem{{Type:"user",Content:"Final check"}}
 continued,e:=server.agentBuildCachedContextRequest(store,x,m,p,"key",c)
 if e!=nil{t.Fatal(e)}
 var a,b struct{Input []json.RawMessage;Instructions string}
 if json.Unmarshal(reduced,&a)!=nil||json.Unmarshal(continued,&b)!=nil||len(b.Input)!=len(a.Input)+2||a.Instructions!=b.Instructions{t.Fatal("accepted window not reused")}
 for i:=range a.Input{if string(a.Input[i])!=string(b.Input[i]){t.Fatal("accepted prefix changed",i)}}
 if strings.Contains(string(continued),long.Content)||!strings.Contains(string(continued),"New verified conclusion"){t.Fatal("continuation lost new evidence or restored rejected source")}
 // Live policy change invalidates the old window. Full history is safe
 // again at construction; the new provider may reject it independently.
 c.Instructions="trusted policy; mutation revoked"
 changed,e:=server.agentBuildCachedContextRequest(store,x,m,p,"key",c)
 if e!=nil||!strings.Contains(string(changed),long.Content)||!strings.Contains(string(changed),"mutation revoked"){t.Fatal("stale recovery scope reused",e)}
 if len(x.ToolCalls)!=0{t.Fatal("archived evidence revived active ledger")}
}
