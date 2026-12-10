package agentchat

import (
 "context"
 "encoding/json"
 "fmt"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func sendingAttemptFixture(t *testing.T)(*Store,Session,[]byte){
 t.Helper()
 store,err:=NewStore(filepath.Join(t.TempDir(),"private","agent"))
 if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace","project-id","provider","model",Stateless)
 if err!=nil{t.Fatal(err)}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 payload:=[]byte(`{"model":"m","input":"original immutable prompt"}`)
 now:=time.Now().UTC()
 x.Status="requesting_ai"
 x.ProviderRun=&ProviderRun{
  ID:"r2-e1",Kind:"message",Phase:"sending",PayloadSHA256:ProviderPayloadDigest(payload),
  ProviderFingerprint:"provider-fingerprint",CreatedAt:now,UpdatedAt:now,
 }
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 return store,x,payload
}

func TestProviderAttemptIDsPersistPerRetryAndNeverAuthorizeReplay(t *testing.T){
 store,x,payload:=sendingAttemptFixture(t)
 ids:=map[string]bool{}
 for i:=uint64(1);i<=3;i++{
  id,err:=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,i,payload,true)
  if err!=nil{t.Fatal(err)}
  if !strings.HasPrefix(id,"td-")||len(id)!=67||ids[id]{
   t.Fatalf("nonunique provider request correlation: %q",id)
  }
  ids[id]=true
 }
 reopened,err:=NewStore(store.dir);if err!=nil{t.Fatal(err)}
 audit,err:=reopened.ProviderAttempts(x.ID,"local")
 if err!=nil{t.Fatal(err)}
 if audit==nil||audit.RunID!=x.ProviderRun.ID||audit.Total!=3||
  audit.Truncated||len(audit.Attempts)!=3{
  t.Fatalf("audit did not survive restart: %+v",audit)
 }
 for i,item:=range audit.Attempts{
  if item.Attempt!=uint64(i+1)||!ids[item.ClientRequestID]||
   !item.HeaderConfigured||item.PayloadSHA256!=ProviderPayloadDigest(payload)||
   item.RecordedAt.IsZero(){
   t.Fatal("attempt audit lost exact pre-send correlation record")
  }
 }
 if _,err=reopened.ProviderAttempts(x.ID,"other");!errors.Is(err,ErrNotFound){
  t.Fatalf("cross-owner provider audit was exposed: %v",err)
 }
 if _,err=store.RecordProviderAttempt(x.ID,"other",x.ProviderRun.ID,4,payload,true);
  !errors.Is(err,ErrNotFound){t.Fatal("cross-owner audit write admitted")}
 if _,err=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,3,payload,true);
  !errors.Is(err,ErrStaleRevision){t.Fatal("duplicate attempt number was reused")}
 if _,err=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,5,payload,true);
  !errors.Is(err,ErrStaleRevision){t.Fatal("attempt index gap was admitted")}
 if _,err=store.RecordProviderAttempt(x.ID,"local","another-run",4,payload,true);
  !errors.Is(err,ErrInvalidSession){t.Fatal("foreign run ID was admitted")}
 x.ProviderRun.Phase="unknown"
 x.Status="failed"
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if _,err=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,4,payload,true);
  !errors.Is(err,ErrInvalidSession){
  t.Fatal("UNKNOWN provider egress created a replayable attempt")
 }
 review:=ProviderEgressReviewForSession(x)
 if review==nil||review.AutomaticReplayAllowed||!review.RequiresReconciliation{
  t.Fatal("provider correlation incorrectly authorized replay")
 }
 retained,err:=reopened.ProviderAttempts(x.ID,"local")
 if err!=nil||retained.Total!=3{
  t.Fatalf("unknown delivery destroyed support audit: %v %+v",err,retained)
 }
}

func TestProviderAttemptAuditRejectsCorruptionAndHasBoundedHistory(t *testing.T){
 store,x,payload:=sendingAttemptFixture(t)
 for i:=uint64(1);i<=132;i++{
  if _,err:=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,i,payload,i%2==0);err!=nil{
   t.Fatalf("attempt %d: %v",i,err)
  }
 }
 audit,err:=store.ProviderAttempts(x.ID,"local");if err!=nil{t.Fatal(err)}
 if audit.Total!=132||!audit.Truncated||len(audit.Attempts)!=maxProviderAttemptRecords||
  audit.Attempts[0].Attempt!=5||audit.Attempts[len(audit.Attempts)-1].Attempt!=132{
  t.Fatalf("unbounded or incorrectly ordered provider attempt audit: %+v",audit)
 }
 fi,err:=os.Stat(store.providerAttemptsPath(x.ID));if err!=nil{t.Fatal(err)}
 if fi.Mode().Perm()&0077!=0{t.Fatal("provider attempt audit exposed to another user")}
 if err=os.WriteFile(store.providerAttemptsPath(x.ID),[]byte(`{"version":1,"run_id":"r2-e1","total":132,"sha256":"fake","attempts":[]}`),0600);
  err!=nil{t.Fatal(err)}
 if _,err=store.ProviderAttempts(x.ID,"local");!errors.Is(err,ErrInvalidSession){
  t.Fatalf("tampered audit was trusted: %v",err)
 }
 if _,err=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,133,payload,true);
  !errors.Is(err,ErrInvalidSession){
  t.Fatalf("corrupt audit overwritten before new provider send: %v",err)
 }
}

func TestProviderClientRequestIDHeaderOnlyForOfficialOpenAIHosts(t *testing.T){
 id:="td-"+strings.Repeat("a",64)
 for _,tc:=range []struct{endpoint string;want bool}{
  {"https://api.openai.com/v1/responses",true},
  {"https://us.api.openai.com/v1/chat/completions",true},
  {"https://eu.api.openai.com/v1/responses",true},
  {"https://api.openai.com.evil.invalid/v1/responses",false},
  {"https://api.example.com/v1/responses",false},
  {"https://openrouter.ai/api/v1/responses",false},
 }{
  ctx:=WithProviderClientRequestID(context.Background(),id)
  req,err:=newProviderRequest(ctx,tc.endpoint,"synthetic-key",[]byte(`{"model":"m"}`))
  if err!=nil{t.Fatal(err)}
  if (req.Header.Get("X-Client-Request-Id")==id)!=tc.want{
   t.Fatalf("%s unexpected header %q",tc.endpoint,req.Header.Get("X-Client-Request-Id"))
  }
  if req.Header.Get("Authorization")!="Bearer synthetic-key"{
   t.Fatal("provider correlation unexpectedly affected authentication")
  }
 }
 invalid:=WithProviderClientRequestID(context.Background(),"td-"+strings.Repeat("é",64))
 req,err:=newProviderRequest(invalid,"https://api.openai.com/v1/responses","key",[]byte("{}"))
 if err!=nil||req.Header.Get("X-Client-Request-Id")!=""{
  t.Fatal("malformed non-ASCII request ID was emitted")
 }
}

func TestProviderAttemptFirstPayloadAndPrivateModeAreMandatory(t *testing.T){
 store,x,payload:=sendingAttemptFixture(t)
 other:=[]byte(`{"model":"m","input":"changed after PREPARED"}`)
 if _,err:=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,1,other,true);
  !errors.Is(err,ErrInvalidSession){
  t.Fatalf("first provider attempt drifted from canonical payload: %v",err)
 }
 if audit,err:=store.ProviderAttempts(x.ID,"local");err!=nil||audit!=nil{
  t.Fatalf("rejected first attempt created a journal hint: %v %+v",err,audit)
 }
 if _,err:=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,1,payload,true);err!=nil{t.Fatal(err)}
 file:=store.providerAttemptsPath(x.ID)
 if err:=os.Chmod(file,0644);err!=nil{t.Fatal(err)}
 if _,err:=store.ProviderAttempts(x.ID,"local");!errors.Is(err,ErrInvalidSession){
  t.Fatalf("world/group-readable attempt metadata was exposed: %v",err)
 }
 if _,err:=store.RecordProviderAttempt(x.ID,"local",x.ProviderRun.ID,2,payload,true);
  !errors.Is(err,ErrInvalidSession){
  t.Fatalf("insecure on-disk audit allowed another network attempt: %v",err)
 }
}


// The full-context builder can restore an older observation, but the
// attempt ledger is deliberately constructed from the canonical Store.
// Both must recognize the same exact archived receipt, without restoring
// its execution ledger or acknowledging a pre-egress attempt.
func TestProviderAttemptArchivedUCEProofSurvivesContextRecovery(t *testing.T){
 for _,damaged:=range []bool{false,true}{
  name:="verified_archive";if damaged{name="damaged_archive"}
  t.Run(name,func(t *testing.T){
   store,x,_:=sendingAttemptFixture(t)
   raw:="{\"source\":\"native_patch_tool_collect\",\"status\":\"PASS\",\"evidence_verified\":true,\"text_excerpt_truncated\":false,\"text_excerpt\":\"actual rows\",\"result_zip\":\"native.zip\",\"uce_catalog\":\"UCE refs (immutable; delivered coverage only):\\nFn1 a.go seen=1:2\",\"project\":{\"id\":\"project-id\"}}"
   x.History=[]HistoryItem{{Type:"user",Content:"Original owner goal"}}
   x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"old",Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:"old",Content:raw})
   for i:=0;i<130;i++{
    id:=fmt.Sprintf("recent-%03d",i)
    x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:"read observation"})
   }
   compact,ok:=CompactNativeCollectionObservation(raw);if !ok{t.Fatal("compact native evidence missing")}
   wire:=func(value string)[]byte{
    b,e:=json.Marshal(map[string]any{"input":[]any{map[string]any{"type":"function_call_output","call_id":"old","output":value}}})
    if e!=nil{t.Fatal(e)};return b
   }
   original:=wire(raw)
   x.ProviderRun.PayloadSHA256=ProviderPayloadDigest(original)
   var err error
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   if x.HistoryArchiveParts==0||!uceWireNeedsArchive(x.History,original){t.Fatal("archive fixture not reproduced")}
   if damaged{
    if err=os.WriteFile(store.historyArchivePath(x.ID,x.HistoryArchiveParts),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
   }
   run:=x.ProviderRun.ID
   if _,err=store.RecordProviderAttempt(x.ID,x.Owner,run,1,original,false);err!=nil{t.Fatal(err)}
   if p,e:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,1,ProviderPayloadDigest(original));e==nil||p!=nil{t.Fatal("pre-egress evidence treated as delivery")}
   if err=store.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,run,1,ProviderPayloadDigest(original),AttemptContextRejected,400,true);err!=nil{t.Fatal(err)}
   if p,e:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,1,ProviderPayloadDigest(original));e==nil||p!=nil{t.Fatal("rejected attempt treated as delivery")}
   accepted:=wire(compact)
   if _,err=store.RecordProviderAttempt(x.ID,x.Owner,run,2,accepted,false);err!=nil{t.Fatal(err)}
   if err=store.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,run,2,ProviderPayloadDigest(accepted),AttemptResponse,200,false);err!=nil{t.Fatal(err)}
   p,err:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,2,ProviderPayloadDigest(accepted))
   if err!=nil{t.Fatal(err)}
   if damaged{
    if p!=nil{t.Fatal("damaged archive trusted")}
   }else if p==nil||len(p.Receipts)!=1||p.Receipts[0].CallID!="old"||p.Receipts[0].ObservationSHA256!=ProviderPayloadDigest([]byte(compact)){
    t.Fatalf("archived compact receipt lost: %+v",p)
   }
   if p,e:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,2,ProviderPayloadDigest(original));e==nil||p!=nil{t.Fatal("wrong retry payload accepted")}
   if p,e:=store.SuccessfulUCEAttemptProjection(x.ID,"other",run,2,ProviderPayloadDigest(accepted));!errors.Is(e,ErrNotFound)||p!=nil{t.Fatal("cross-owner proof exposed")}
   a,e:=store.ProviderAttempts(x.ID,x.Owner);if e!=nil||a.UCEProjection!=nil{t.Fatal("sending audit exposed active projection")}
   got,e:=store.Get(x.ID,x.Owner);if e!=nil||got.Revision!=x.Revision||got.HistoryArchiveParts!=x.HistoryArchiveParts||len(got.History)!=len(x.History)||len(got.ToolCalls)!=len(x.ToolCalls){t.Fatal("proof projection mutated canonical journal")}
   got.ProviderRun.Phase="unknown";got.Status="failed"
   if _,err=store.Save(got,got.Revision);err!=nil{t.Fatal(err)}
   if p,e:=store.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,2,ProviderPayloadDigest(accepted));e==nil||p!=nil{t.Fatal("UNKNOWN run admitted")}
  })
 }
}


func TestProviderAttemptLongRetryPreservesLatestUCEProjection(t *testing.T){
 store,x,_:=sendingAttemptFixture(t)
 run:=x.ProviderRun.ID
 digest:=ProviderPayloadDigest([]byte("exact final attempt"))
 now:=time.Now().UTC()
 record:=providerAttemptSidecar{Version:1,RunID:run,Total:maxProviderAttemptRecords}
 for i:=uint64(1);i<=record.Total;i++{
  record.Attempts=append(record.Attempts,ProviderAttempt{
   Attempt:i,ClientRequestID:providerAttemptClientID(x.ID,run,i,digest),PayloadSHA256:digest,
   RecordedAt:now,RetryMode:RetryUnlimited,PayloadBytes:583170,EstimatedInputTokens:291589,OutputBudget:8192,
   RecoveryGeneration:1,Outcome:AttemptHTTPRejected,HTTPStatus:429,DefiniteRejection:true,
  })
 }
 last:=&record.Attempts[len(record.Attempts)-1]
 last.Outcome=AttemptResponse;last.HTTPStatus=200;last.DefiniteRejection=false
 projection:=UCEWireProjection{Version:1,RunID:run,Attempt:record.Total,PayloadSHA256:digest}
 for i:=0;i<maxUCEWireReceipts;i++{
  projection.Receipts=append(projection.Receipts,UCEWireReceipt{
   CallID:fmt.Sprintf("%04d",i)+strings.Repeat("x",252),
   ObservationSHA256:ProviderPayloadDigest([]byte(fmt.Sprintf("observation-%d",i))),
   CatalogSHA256:ProviderPayloadDigest([]byte(fmt.Sprintf("catalog-%d",i))),
  })
 }
 projection.SHA256=uceWireDigest(projection)
 record.UCEProjection=&projection
 if err:=store.withLock(func()error{return store.writeProviderAttemptsLocked(x.ID,record)});err!=nil{t.Fatal(err)}
 info,err:=os.Stat(store.providerAttemptsPath(x.ID));if err!=nil{t.Fatal(err)}
 if info.Size()<=int64(maxProviderAttemptAuditBytes)||info.Size()>int64(maxProviderAttemptSidecarBytes){t.Fatalf("old shared size limit not reproduced: %d",info.Size())}
 reopened,err:=NewStore(store.dir);if err!=nil{t.Fatal(err)}
 got,err:=reopened.SuccessfulUCEAttemptProjection(x.ID,x.Owner,run,record.Total,digest)
 if err!=nil||got==nil||got.SHA256!=projection.SHA256||len(got.Receipts)!=maxUCEWireReceipts{t.Fatalf("latest exact projection lost: %v",err)}
 audit,err:=reopened.ProviderAttempts(x.ID,x.Owner)
 if err!=nil||audit.Total!=record.Total||len(audit.Attempts)!=maxProviderAttemptRecords||audit.UCEProjection!=nil{t.Fatalf("attempt correlation or sending fence lost: %v",err)}
}
