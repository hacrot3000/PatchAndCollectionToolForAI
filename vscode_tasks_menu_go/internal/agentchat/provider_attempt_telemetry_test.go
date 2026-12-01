package agentchat

import (
 "context"
 "errors"
 "os"
 "strings"
 "testing"
)

func TestProviderAttemptTelemetryPreservesLegacyAuditAndNoAck(t *testing.T){
 s,x,payload:=sendingAttemptFixture(t)
 if _,err:=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,payload,true);err!=nil{t.Fatal(err)}
 // Existing v1 records without optional fields must still validate.
 for i:=uint64(2);i<=4;i++{
  if _,err:=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,i,payload,false,ProviderAttemptPolicy{Mode:RetryUnlimited});err!=nil{t.Fatal(err)}
  if err:=s.RecordProviderAttemptOutcome(x.ID,x.Owner,x.ProviderRun.ID,i,ProviderPayloadDigest(payload),AttemptConnectTimeout);err!=nil{t.Fatal(err)}
 }
 opened,err:=NewStore(s.dir);if err!=nil{t.Fatal(err)}
 audit,err:=opened.ProviderAttempts(x.ID,x.Owner);if err!=nil{t.Fatal(err)}
 if audit.Total!=4||audit.Attempts[0].Outcome!=""||audit.Attempts[3].Outcome!=AttemptConnectTimeout||audit.Attempts[3].PayloadBytes!=len(payload)||audit.Attempts[3].RetryMode!=RetryUnlimited{t.Fatalf("bad telemetry %+v",audit)}
 if err=opened.RecordProviderAttemptOutcome(x.ID,x.Owner,x.ProviderRun.ID,3,ProviderPayloadDigest(payload),AttemptResponse);!errors.Is(err,ErrStaleRevision){t.Fatal("old attempt outcome overwritten")}
 if err=opened.RecordProviderAttemptOutcome(x.ID,x.Owner,x.ProviderRun.ID,4,ProviderPayloadDigest(payload),AttemptResponse);!errors.Is(err,ErrStaleRevision){t.Fatal("conflicting outcome accepted")}
 raw,err:=os.ReadFile(s.providerAttemptsPath(x.ID));if err!=nil{t.Fatal(err)}
 if strings.Contains(string(raw),"original immutable prompt"){t.Fatal("prompt leaked into diagnostics")}
 got,err:=opened.Get(x.ID,x.Owner);if err!=nil||got.ProviderRun.Phase!="sending"||got.Revision!=x.Revision{t.Fatal("telemetry changed canonical journal")}
}

func TestProviderAttemptOutcomeClassification(t *testing.T){
 for _,tc:=range []struct{err error;want ProviderAttemptOutcome}{
  {nil,AttemptResponse},{context.Canceled,AttemptCancelled},{context.DeadlineExceeded,AttemptRequestTimeout},
  {&ProviderError{Code:"DIAL_TIMEOUT"},AttemptConnectTimeout},{&ProviderError{Code:"RESPONSE_HEADER_TIMEOUT"},AttemptHeaderTimeout},
  {&ProviderError{HTTPStatus:499},AttemptHTTP499},{&ProviderError{HTTPStatus:400,ProviderErrorCode:"context_length_exceeded"},AttemptContextRejected},
  {&ProviderError{HTTPStatus:400,ProviderErrorCode:"context_length_exceeded",Ambiguous:true},AttemptHTTPRejected},
  {&ProviderError{Code:"RESPONSE_INCOMPLETE"},AttemptIncomplete},{errors.New("synthetic secret"),AttemptUnknown},
 }{if got:=ClassifyProviderAttemptOutcome(nil,tc.err);got!=tc.want{t.Fatalf("got %q want %q",got,tc.want)}}
 if ClassifyProviderAttemptOutcome(context.Canceled,nil)!=AttemptCancelled{t.Fatal("Stop did not win")}
}

// Revocation between attempts fences automatic feedback, but not an explicit
// owner turn. The existing SENDING journal and earlier attempt stay unchanged.
func TestProviderAttemptFeedbackRevocationBetweenRetries(t *testing.T) {
 for _, automatic := range []bool{true,false} {
  t.Run(map[bool]string{true:"automatic",false:"explicit"}[automatic],func(t *testing.T){
   s,x,payload:=sendingAttemptFixture(t)
   // Automation is durable metadata: Save refreshes it from the journal.
   // Grant via the real settings path before persisting the run marker.
   var err error
   for _, option := range []string{"continue", "feedback"} {
    x,err=s.UpdateAutomation(x.ID,x.Owner,x.Workspace,x.Revision,option,true,"");if err!=nil{t.Fatal(err)}
   }
   x,err=s.UpdateAutomation(x.ID,x.Owner,x.Workspace,x.Revision,"retry",false,RetryUnlimited);if err!=nil{t.Fatal(err)}
   x.ProviderRun.FeedbackAutoResume=automatic
   x,err=s.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   if automatic && !FeedbackAutoResumeAllowed(x){t.Fatal("automatic attempt fixture lacks durable consent")}
   if _,err=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,payload,false);err!=nil{t.Fatal(err)}
   if _,err=s.UpdateAutomation(x.ID,x.Owner,x.Workspace,x.Revision,"feedback",false,"");err!=nil{t.Fatal(err)}
   _,err=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,2,payload,false)
   if automatic && !errors.Is(err,ErrCollectionReplanRevoked){t.Fatalf("automatic retry not fenced: %v",err)}
   if !automatic && err!=nil{t.Fatalf("explicit retry was blocked: %v",err)}
   audit,err:=s.ProviderAttempts(x.ID,x.Owner);if err!=nil{t.Fatal(err)}
   want:=uint64(2);if automatic{want=1}
   if audit==nil||audit.Total!=want{t.Fatalf("attempt ledger=%+v, want %d",audit,want)}
   got,err:=s.Get(x.ID,x.Owner);if err!=nil{t.Fatal(err)}
   if got.ProviderRun.Phase!="sending"||got.ProviderRun.ID!=x.ProviderRun.ID{t.Fatal("admission changed existing egress state")}
  })
 }
}

func TestConfirmedMessageRejectionRequiresEveryAttempt(t *testing.T) {
 for _,tc:=range []struct{name string;status int;ambiguous bool;want int}{
  {"bad_request",400,false,400},{"rate_limit",429,false,429},
  {"ambiguous_400",400,true,0},{"timeout",408,false,0},{"gateway_499",499,false,0},{"server_503",503,false,0},
 }{
  t.Run(tc.name,func(t *testing.T){
   s,x,payload:=sendingAttemptFixture(t)
   if _,err:=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,payload,false);err!=nil{t.Fatal(err)}
   err:=parseProviderHTTPError(tc.status,"",nil);err.Ambiguous=tc.ambiguous
   httpStatus,definite:=ProviderAttemptHTTPMetadata(nil,err)
   if e:=s.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,x.ProviderRun.ID,1,ProviderPayloadDigest(payload),ClassifyProviderAttemptOutcome(nil,err),httpStatus,definite);e!=nil{t.Fatal(e)}
   a,e:=s.ProviderAttempts(x.ID,x.Owner);if e!=nil{t.Fatal(e)}
   if a.Attempts[0].HTTPStatus!=tc.status{t.Fatalf("HTTP code not retained: %+v",a)}
   if got:=ConfirmedMessageRejection(x,a);got!=tc.want{t.Fatalf("got %d want %d",got,tc.want)}
   if tc.want!=0{
    a.Truncated=true
    if ConfirmedMessageRejection(x,a)!=0{t.Fatal("truncated attempt history admitted")}
    a.Truncated=false
    a.Attempts=append([]ProviderAttempt{{Outcome:AttemptRequestTimeout,RecordedAt:a.Attempts[0].RecordedAt}},a.Attempts...)
    a.Total=2
    if ConfirmedMessageRejection(x,a)!=0{t.Fatal("earlier ambiguous attempt admitted")}
   }
  })
 }
}
