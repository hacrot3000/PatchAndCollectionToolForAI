package agentchat

import (
 "fmt"
 "path/filepath"
 "reflect"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

const historicalDenialWire = `{"e":"invalid program"}`
const historicalDenialReceipt = `{"status":"REJECTED","reason_code":"UCE_INVALID","patch_queued":false,"patch_executed":false}`

func historicalDenialFixture(id string)(ToolCallRecord,[]HistoryItem){
 c:=ToolCallRecord{CallID:id,Name:uce.ToolName,Status:"rejected",
  ArgumentsSHA256:ProviderPayloadDigest([]byte(historicalDenialWire)),
  Result:historicalDenialReceipt,FeedbackSent:true,FeedbackStatus:"unknown"}
 return c,[]HistoryItem{
  {Type:"function_call",CallID:id,Name:uce.ToolName,Arguments:historicalDenialWire},
  {Type:"function_call_output",CallID:id,Content:c.Result},
  {Type:"user",Content:"Resume the original task"},
  {Type:"assistant",Content:"Continue with a corrected proposal."},
 }
}

func TestHistoricalUCEProtocolDenialArchiveKeepsUnknownAudit(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private","agent")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original task"}}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 now:=time.Now().UTC()
 x.Status="completed"
 x.ProviderRun=&ProviderRun{ID:"new-response",Kind:"message",Phase:"completed",PayloadSHA256:ProviderPayloadDigest([]byte("new request")),CreatedAt:now,UpdatedAt:now}
 original:=map[string]ToolCallRecord{}
 for i:=0;i<48;i++{
  c,h:=historicalDenialFixture(fmt.Sprintf("uce-denied-%02d",i))
  original[c.CallID]=c
  x.History=append(x.History,h...)
  x.ToolCalls=append(x.ToolCalls,c)
  x,err=store.Save(x,x.Revision)
  if err!=nil{t.Fatalf("denial %d: %v",i,err)}
 }
 if len(x.ToolCalls)>=activePatchRecordsTrigger||x.ArchivedPatchCalls==0{t.Fatal("denials accumulated in live ledger")}
 reopened,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 got,err:=reopened.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 seen:=map[string]bool{}
 check:=func(c ToolCallRecord){
  t.Helper()
  if seen[c.CallID]||!reflect.DeepEqual(c,original[c.CallID]){t.Fatal("unknown receipt lost, duplicated or modified",c.CallID)}
  seen[c.CallID]=true
 }
 for _,c:=range got.ToolCalls{check(c)}
 for n:=uint64(1);n<=got.PatchArchiveParts;n++{
  entries,e:=reopened.ArchivedPatchHistory(got.ID,"local",n);if e!=nil{t.Fatal(e)}
  for _,entry:=range entries{
   check(entry.Call)
   _,h:=historicalDenialFixture(entry.Call.CallID)
   if !reflect.DeepEqual(entry.History,h[:2]){t.Fatal("canonical denial evidence changed")}
  }
 }
 if len(seen)!=48||got.History[0].Content!="Original task"{t.Fatal("audit accounting or original task lost")}
}

func TestHistoricalUCEProtocolDenialArchiveRejectsUnsafeRecords(t *testing.T){
 makeFixture:=func()(Session,ToolCallRecord){
  c,h:=historicalDenialFixture("old")
  return Session{ProviderRun:&ProviderRun{ID:"new",Phase:"completed"},History:h},c
 }
 x,c:=makeFixture()
 if !historicalUCEProtocolDenialArchivable(x,c){t.Fatal("exact denial not eligible")}
 // Accepted UCE is normalized into the native Patch ledger; a pre-queue
 // protocol rejection still needs the exact canonical approval digest.
 raw:=`{"e":"@F1\nd 1"}`
 _,canonical,err:=NormalizeUCEApprovalArguments(raw);if err!=nil{t.Fatal(err)}
 x.History[0].Arguments=raw;c.Name="taskdeck_submit_patch";c.ArgumentsSHA256=ProviderPayloadDigest(canonical)
 if !historicalUCEProtocolDenialArchivable(x,c){t.Fatal("canonical normalized denial refused")}
 for name,mutate:=range map[string]func(*Session,*ToolCallRecord){
  "native attempt":func(_ *Session,c *ToolCallRecord){c.RunID="native"},
  "queued":func(_ *Session,c *ToolCallRecord){c.QueuePath="patchs/file.zip"},
  "unknown execution":func(_ *Session,c *ToolCallRecord){c.Status="unknown"},
  "native completion":func(_ *Session,c *ToolCallRecord){c.Status="done"},
  "owner decision":func(x *Session,c *ToolCallRecord){c.Result=`{"status":"REJECTED","reason_code":"USER_REJECTED","patch_queued":false,"patch_executed":false}`;x.History[1].Content=c.Result},
  "missing execution evidence":func(x *Session,c *ToolCallRecord){c.Result=`{"status":"REJECTED","reason_code":"UCE_INVALID","patch_queued":false}`;x.History[1].Content=c.Result},
  "execution occurred":func(x *Session,c *ToolCallRecord){c.Result=`{"status":"REJECTED","reason_code":"UCE_INVALID","patch_queued":false,"patch_executed":true}`;x.History[1].Content=c.Result},
  "wrong digest":func(_ *Session,c *ToolCallRecord){c.ArgumentsSHA256=ProviderPayloadDigest([]byte("different"))},
  "no subsequent response":func(x *Session,_ *ToolCallRecord){x.History=x.History[:3]},
  "active feedback":func(x *Session,c *ToolCallRecord){x.ProviderRun.CallID=c.CallID},
  "unacknowledged current run":func(x *Session,_ *ToolCallRecord){x.ProviderRun.Phase="unknown"},
  "other run":func(_ *Session,c *ToolCallRecord){c.AgentRunID="manager-run"},
  "missing receipt":func(x *Session,_ *ToolCallRecord){x.History=append(x.History[:1],x.History[2:]...)},
 }{
  t.Run(name,func(t *testing.T){
   x,c:=makeFixture();mutate(&x,&c)
   if historicalUCEProtocolDenialArchivable(x,c){t.Fatal("unsafe historical archive admitted")}
  })
 }
}
