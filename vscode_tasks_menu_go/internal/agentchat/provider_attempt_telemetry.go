package agentchat

import (
 "context"
 "errors"
 "fmt"
 "strings"
)

// Outcome is bounded local transport telemetry only; it is never a provider
// ACK, native receipt, retry key or authorization. Empty means no observed
// outcome (legacy, interrupted, or local telemetry write failed).
type ProviderAttemptOutcome string
const (
 AttemptResponse ProviderAttemptOutcome="response_returned"
 AttemptCancelled ProviderAttemptOutcome="cancelled"
 AttemptConnectTimeout ProviderAttemptOutcome="connect_timeout"
 AttemptHeaderTimeout ProviderAttemptOutcome="header_timeout"
 AttemptRequestTimeout ProviderAttemptOutcome="request_timeout"
 AttemptHTTP499 ProviderAttemptOutcome="http_499"
 AttemptContextRejected ProviderAttemptOutcome="context_rejected"
 AttemptIncomplete ProviderAttemptOutcome="response_incomplete"
 AttemptHTTPRejected ProviderAttemptOutcome="http_rejected"
 AttemptUnknown ProviderAttemptOutcome="transport_or_parse_unknown"
)

type ProviderAttemptPolicy struct{
 Mode RetryMode
 RecoveryGeneration int
}
func validProviderAttemptOutcome(o ProviderAttemptOutcome)bool{
 switch o{
 case "",AttemptResponse,AttemptCancelled,AttemptConnectTimeout,AttemptHeaderTimeout,AttemptRequestTimeout,AttemptHTTP499,AttemptContextRejected,AttemptIncomplete,AttemptHTTPRejected,AttemptUnknown:return true
 }
 return false
}
func validProviderAttemptTelemetry(a ProviderAttempt)bool{
 switch a.RetryMode{case "",RetryOff,RetryLimited,RetryUnlimited:default:return false}
 return a.PayloadBytes>=0&&a.PayloadBytes<=maxProviderRunPayload&&a.EstimatedInputTokens>=0&&a.EstimatedInputTokens<=maxProviderRunPayload&&
  a.OutputBudget>=0&&a.OutputBudget<=1000000&&a.RecoveryGeneration>=0&&a.RecoveryGeneration<=4&&validProviderAttemptOutcome(a.Outcome)&&
  (a.HTTPStatus==0||(a.HTTPStatus>=100&&a.HTTPStatus<=599))&&
  (!a.DefiniteRejection||(DefiniteProviderHTTPRejection(a.HTTPStatus)&&(a.Outcome==AttemptHTTPRejected||a.Outcome==AttemptContextRejected)))
}

// Only explicit client-side request rejection is a terminal negative response.
// 408, 409, 425, 499, 5xx and unknown/custom statuses may hide upstream work.
func DefiniteProviderHTTPRejection(status int) bool {
 switch status {
 case 400,401,402,403,404,405,406,411,413,414,415,422,429,431:
  return true
 }
 return false
}

func ProviderAttemptHTTPMetadata(parentErr, err error)(int,bool){
 var pe *ProviderError
 if !errors.As(err,&pe)||pe.HTTPStatus<100||pe.HTTPStatus>599{return 0,false}
 return pe.HTTPStatus,parentErr==nil&&!errors.Is(err,context.Canceled)&&!pe.Ambiguous&&pe.Stage=="provider_http"&&pe.Code==fmt.Sprintf("PROVIDER_HTTP_%d",pe.HTTPStatus)&&DefiniteProviderHTTPRejection(pe.HTTPStatus)
}

// ConfirmedMessageRejection does not authorize replay. All attempts of the
// exact run must have explicit negative HTTP evidence. For an old single
// attempt journal, the exact terminal turn_failed event may supply its status;
// a generic legacy http_rejected outcome alone is never sufficient.
func ConfirmedMessageRejection(x Session,audit *ProviderAttemptAudit) int {
 run:=x.ProviderRun
 if run==nil||run.Kind!="message"||run.UsageRecorded||audit==nil||
   audit.RunID!=run.ID||audit.Truncated||audit.Total==0||audit.Total!=uint64(len(audit.Attempts))||
   (run.Phase!="sending"&&run.Phase!="unknown"){return 0}
 for _,a:=range audit.Attempts{
  if a.RecordedAt.Before(run.CreatedAt)||(!a.DefiniteRejection&&audit.Total!=1){return 0}
  if a.Outcome!=AttemptHTTPRejected&&a.Outcome!=AttemptContextRejected{return 0}
 }
 last:=audit.Attempts[len(audit.Attempts)-1]
 if last.DefiniteRejection&&DefiniteProviderHTTPRejection(last.HTTPStatus){return last.HTTPStatus}
 if audit.Total!=1||last.HTTPStatus!=0||x.Status!="failed"||run.Phase!="unknown"||
   last.PayloadSHA256!=run.PayloadSHA256{return 0}
 // The final failure must belong to this run, with no later turn/egress.
 for i:=len(x.Events)-1;i>=0;i--{
  e:=x.Events[i]
  if e.At.Before(last.RecordedAt){break}
  if e.Kind=="turn_failed"&&e.Status=="failed"&&e.CallID==""{
   code:=strings.SplitN(e.Detail,":",2)[0]
   for _,status:=range []int{400,401,402,403,404,405,406,411,413,414,415,422,429,431}{
    if code==fmt.Sprintf("PROVIDER_HTTP_%d",status){return status}
   }
   return 0
  }
  if e.Kind=="provider_egress"||e.Kind=="turn_finished"||e.Kind=="turn_cancelled"||e.Kind=="turn_interrupted"{return 0}
 }
 return 0
}

// ClassifyProviderAttemptOutcome intentionally never retains provider error
// messages, arbitrary codes, endpoints, prompt content or credentials.
func ClassifyProviderAttemptOutcome(parentErr,err error)ProviderAttemptOutcome{
 if parentErr!=nil||errors.Is(err,context.Canceled){return AttemptCancelled}
 if err==nil{return AttemptResponse}
 var pe *ProviderError
 if errors.As(err,&pe){
  if pe.HTTPStatus==499{return AttemptHTTP499}
  if pe.HTTPStatus==400&&!pe.Ambiguous&&(pe.ProviderErrorCode=="context_length_exceeded"||pe.ProviderErrorCode=="context_window_exceeded"){return AttemptContextRejected}
  switch pe.Code{
  case "CONNECT_TIMEOUT","DIAL_TIMEOUT","DNS_LOOKUP_TIMEOUT","TLS_TIMEOUT":return AttemptConnectTimeout
  case "RESPONSE_HEADER_TIMEOUT":return AttemptHeaderTimeout
  case "REQUEST_TIMEOUT","PROVIDER_TIMEOUT":return AttemptRequestTimeout
  case "RESPONSE_INCOMPLETE":return AttemptIncomplete
  }
  if pe.HTTPStatus>=400{return AttemptHTTPRejected}
 }
 if errors.Is(err,context.DeadlineExceeded){return AttemptRequestTimeout}
 return AttemptUnknown
}
func (o ProviderAttemptOutcome) StagnantTransport()bool{
 switch o{case AttemptConnectTimeout,AttemptHeaderTimeout,AttemptRequestTimeout,AttemptHTTP499,AttemptUnknown:return true}
 return false
}

// RecordProviderAttemptOutcome updates only the exact latest pre-egress
// reservation under the same existing audit lock. A late result cannot
// overwrite a new run, another attempt, or a conflicting recorded outcome.
func(s *Store) RecordProviderAttemptOutcome(id,owner,runID string,attempt uint64,digest string,outcome ProviderAttemptOutcome)error{
 return s.RecordProviderAttemptHTTPOutcome(id,owner,runID,attempt,digest,outcome,0,false)
}

func(s *Store) RecordProviderAttemptHTTPOutcome(id,owner,runID string,attempt uint64,digest string,outcome ProviderAttemptOutcome,httpStatus int,definite bool)error{
 if !validID(id)||outcome==""||!validProviderAttemptOutcome(outcome)||!validGuardDigest(digest)||
  (httpStatus!=0&&(httpStatus<100||httpStatus>599))||
  (definite&&(!DefiniteProviderHTTPRejection(httpStatus)||(outcome!=AttemptHTTPRejected&&outcome!=AttemptContextRejected))){return ErrInvalidSession}
 return s.withLock(func()error{
  x,err:=s.readLocked(id);if err!=nil{return err}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil||x.ProviderRun.ID!=runID||x.ProviderRun.Phase!="sending"||x.Status!="requesting_ai"{return ErrInvalidSession}
  audit,err:=s.readProviderAttemptsLocked(id);if err!=nil{return err}
  if audit.RunID!=runID||audit.Total!=attempt||len(audit.Attempts)==0{return ErrStaleRevision}
  last:=&audit.Attempts[len(audit.Attempts)-1]
  if last.PayloadSHA256!=digest{return ErrInvalidSession}
  if last.Outcome==outcome&&last.HTTPStatus==httpStatus&&last.DefiniteRejection==definite{return nil}
  if last.Outcome!=""{return ErrStaleRevision}
  last.Outcome=outcome
  last.HTTPStatus=httpStatus
  last.DefiniteRejection=definite
  return s.writeProviderAttemptsLocked(id,audit)
 })
}
