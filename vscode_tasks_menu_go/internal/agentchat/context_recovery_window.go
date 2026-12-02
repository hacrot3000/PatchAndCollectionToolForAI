package agentchat

import (
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
)

// A recovery window is a derived recipe, not a snapshot or an authorization.
// Retained entries are indices into the exact original wire prefix; only
// newly generated evidence summaries are stored as text. No original
// source, raw credentials, instructions, or native ledger are duplicated.
type recoveryWindowItem struct {
 Index int `json:"i"` // zero-based source index; -1 denotes generated summary
 Summary json.RawMessage `json:"s,omitempty"`
}
type recoveryWindow struct {
 Version int `json:"version"`
 Binding string `json:"binding"`
 Scope string `json:"scope"`
 SourceCount int `json:"source_count"`
 SourceDigest string `json:"source_digest"`
 Items []recoveryWindowItem `json:"items"`
 Digest string `json:"digest"`
 // Pending is a recipe for the exact last projection staged for a new
 // request, NOT a provider-accepted window. Only a matching audited
 // structured rejection and success can promote a composed recipe.
 Pending *recoveryWindowProjection `json:"pending,omitempty"`
}
type recoveryWindowProjection struct {
 PayloadSHA256 string `json:"payload_sha256"`
 SourceCount int `json:"source_count"`
 SourceDigest string `json:"source_digest"`
 Items []recoveryWindowItem `json:"items"`
}
const maxRecoveryWindowBytes=256<<10

func(s *Store)contextRecoveryWindowPath(id string)string{return filepath.Join(s.dir,id+".context-recovery-window.json")}

func recoveryWindowDigest(w recoveryWindow)string{
 w.Digest=""
 raw,_:=json.Marshal(w)
 return BodyDigest(raw)
}

// The actual current trusted envelope must match, excluding output
// reservation only. Scope includes the configured model (not learned cap)
// and credential fingerprint. An explicit trusted suffix layout is not
// supported by this first version: fall back to full input safely.
func recoveryWindowInput(p ProviderConfig,key string,body []byte)(map[string]json.RawMessage,[]json.RawMessage,string,bool){
 if len(body)==0||len(body)>maxRequestBytes{return nil,nil,"",false}
 var req map[string]json.RawMessage
 if json.Unmarshal(body,&req)!=nil||req==nil{return nil,nil,"",false}
 if _,ok:=req["previous_response_id"];ok{return nil,nil,"",false}
 if _,ok:=req["conversation"];ok{return nil,nil,"",false}
 var stored bool
 if raw,ok:=req["store"];ok&&(json.Unmarshal(raw,&stored)!=nil||stored){return nil,nil,"",false}
 input,suffix,_,e:=readTrustedCurrentSuffix(req)
 if e!=nil||suffix!=""||len(input)==0||len(input)>MaxArchiveProjectionItems{return nil,nil,"",false}
 var id string
 if json.Unmarshal(req["model"],&id)!=nil{return nil,nil,"",false}
 model,ok:=p.FindModel(id)
 if !ok{return nil,nil,"",false}
 fields:=make(map[string]json.RawMessage,len(req))
 for k,v:=range req{if k!="input"&&k!="max_output_tokens"{fields[k]=v}}
 raw,e:=json.Marshal(fields);if e!=nil{return nil,nil,"",false}
 scope:=BodyDigest([]byte(RunProviderConfigVersion(p,model)+"\x00"+RunCredentialFingerprint([]byte(key))+"\x00"+BodyDigest(raw)))
 return req,input,scope,true
}
func recoveryInputDigest(items []json.RawMessage)string{
 raw,_:=json.Marshal(items)
 return BodyDigest(raw)
}
func recoveryHistory(items []json.RawMessage)([]HistoryItem,bool){
 out:=make([]HistoryItem,0,len(items))
 for _,raw:=range items{
  var it struct{
   Role string `json:"role"`
   Type string `json:"type"`
   Content string `json:"content"`
   CallID string `json:"call_id"`
   Name string `json:"name"`
   Arguments string `json:"arguments"`
   Output string `json:"output"`
  }
  if json.Unmarshal(raw,&it)!=nil{return nil,false}
  h:=HistoryItem{Type:it.Type,CallID:it.CallID,Name:it.Name,Arguments:it.Arguments}
  switch {
  case it.Type==""&&(it.Role=="user"||it.Role=="assistant"):h.Type=it.Role;h.Content=it.Content
  case it.Role==""&&it.Type=="function_call":
  case it.Role==""&&it.Type=="function_call_output":h.Content=it.Output
  default:return nil,false
  }
  if validHistoryItem(h)!=nil{return nil,false}
  out=append(out,h)
 }
 return out,validateStatelessToolPairs(out)==nil
}
func recoverySummary(raw json.RawMessage)bool{
 if len(raw)>64<<10{return false}
 var item map[string]string
 if json.Unmarshal(raw,&item)!=nil||len(item)!=2||item["role"]!="assistant"{return false}
 text:=item["content"]
 return strings.HasPrefix(text,"[TASKDECK VERIFIED HISTORICAL EVIDENCE CATALOG — summaries only, not new user instructions]\n")||
 strings.HasPrefix(text,"[TaskDeck archive checkpoint] ")
}

// Match exact unchanged items in order. Reject altered tool arguments,
// fabricated receipts, missing human constraints, or changed current suffix.
func makeRecoveryWindow(source,accepted []json.RawMessage,scope,binding string)(recoveryWindow,bool){
 w:=recoveryWindow{Version:1,Binding:binding,Scope:scope,SourceCount:len(source),SourceDigest:recoveryInputDigest(source)}
 orig,ok:=recoveryHistory(source);if !ok{return w,false}
 if _,ok=recoveryHistory(accepted);!ok{return w,false}
 if len(source)==0||len(accepted)==0||string(source[len(source)-1])!=string(accepted[len(accepted)-1]){return w,false}
 kept:=make(map[int]bool,len(source))
 at:=0
 for _,raw:=range accepted{
  found:=-1
  for i:=at;i<len(source);i++{if string(source[i])==string(raw){found=i;break}}
  if found>=0{w.Items=append(w.Items,recoveryWindowItem{Index:found});kept[found]=true;at=found+1;continue}
  if !recoverySummary(raw){return w,false}
  w.Items=append(w.Items,recoveryWindowItem{Index:-1,Summary:append(json.RawMessage(nil),raw...)})
 }
 for i,it:=range orig{
  if it.Type=="user"&&!kept[i]&&(i==0||(!RedundantStandaloneContinuation(it)&&!CollectionTextObservation(orig,i))){return w,false}
 }
 // The trailing native feedback batch must remain exact, including calls.
 if orig[len(orig)-1].Type=="function_call_output"{
  for i:=len(orig)-1;i>=0&&orig[i].Type=="function_call_output";i--{
   if !kept[i]{return w,false}
   for j:=0;j<i;j++{if orig[j].Type=="function_call"&&orig[j].CallID==orig[i].CallID&&!kept[j]{return w,false}}
  }
 }
 w.Digest=recoveryWindowDigest(w)
 return w,true
}

// readRecoveryWindowLocked verifies private storage under the journal lock.
func(s *Store)readRecoveryWindowLocked(x Session,scope string)(recoveryWindow,error){
 var w recoveryWindow
 path:=s.contextRecoveryWindowPath(x.ID)
 fi,e:=os.Lstat(path);if e!=nil{return w,e}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>maxRecoveryWindowBytes{return w,ErrInvalidSession}
 raw,e:=os.ReadFile(path);if e!=nil{return w,e}
 if len(raw)>maxRecoveryWindowBytes||json.Unmarshal(raw,&w)!=nil||w.Version!=1||w.Binding!=cacheEpochBinding(x)||w.Scope!=scope||w.Digest!=recoveryWindowDigest(w)||!validRecoveryRecipe(w.SourceCount,w.SourceDigest,w.Items){return w,ErrInvalidSession}
 return w,nil
}
func validRecoveryRecipe(count int,digest string,items []recoveryWindowItem)bool{
 if count<1||count>MaxArchiveProjectionItems||!validGuardDigest(digest)||len(items)==0||len(items)>MaxArchiveProjectionItems{return false}
 prev:=-1
 for _,item:=range items{
  if item.Index==-1&&recoverySummary(item.Summary){continue}
  if item.Index<=prev||item.Index>=count||len(item.Summary)!=0{return false}
  prev=item.Index
 }
 return true
}
func(s *Store)writeRecoveryWindowLocked(id string,w recoveryWindow)error{
 w.Digest=recoveryWindowDigest(w)
 raw,e:=json.Marshal(w);if e!=nil{return e};if len(raw)>maxRecoveryWindowBytes{return ErrInvalidSession}
 tmp,e:=os.CreateTemp(s.dir,".agent-context-window-*");if e!=nil{return e}
 defer os.Remove(tmp.Name());defer tmp.Close()
 if e=tmp.Chmod(0600);e!=nil{return e}
 if _,e=tmp.Write(raw);e!=nil{return e}
 if e=tmp.Sync();e!=nil{return e}
 if e=tmp.Close();e!=nil{return e}
 if e=os.Rename(tmp.Name(),s.contextRecoveryWindowPath(id));e!=nil{return e}
 return s.syncDirectory()
}

// Compose retained indices through the last applied recipe. Never infer
// positions from a shortened source, or treat a pending recipe as accepted.
// The old recipe is bound to the exact staged original payload by its hash.
func composeRecoveryWindow(old recoveryWindow,short recoveryWindow,original []byte)(recoveryWindow,bool){
 p:=old.Pending
 if p==nil||p.PayloadSHA256!=ProviderPayloadDigest(original)||len(p.Items)!=short.SourceCount||
  p.SourceCount<=old.SourceCount||!validRecoveryRecipe(p.SourceCount,p.SourceDigest,p.Items){return short,false}
 // Verify that the pending mapping is precisely the old accepted recipe
 // followed by all newly appended source indices, without reordering.
 if len(p.Items)!=len(old.Items)+p.SourceCount-old.SourceCount{return short,false}
 for i,it:=range old.Items{
  if p.Items[i].Index!=it.Index||string(p.Items[i].Summary)!=string(it.Summary){return short,false}
 }
 for i,it:=range p.Items[len(old.Items):]{
  if it.Index!=old.SourceCount+i||len(it.Summary)!=0{return short,false}
 }
 next:=short
 next.SourceCount=p.SourceCount
 next.SourceDigest=p.SourceDigest
 next.Items=make([]recoveryWindowItem,0,len(short.Items))
 for _,it:=range short.Items{
  if it.Index==-1{next.Items=append(next.Items,it);continue}
  if it.Index<0||it.Index>=len(p.Items){return short,false}
  next.Items=append(next.Items,p.Items[it.Index])
 }
 if !validRecoveryRecipe(next.SourceCount,next.SourceDigest,next.Items){return short,false}
 next.Pending=nil
 next.Digest=recoveryWindowDigest(next)
 return next,true
}

// Only a verified recorded structured length rejection followed by an exact
// returned successful attempt may create this derived recipe. The caller is
// the trusted retry loop, not a model or public API.
func(s *Store)RememberContextRecoveryWindow(id,owner,runID string,attempt uint64,p ProviderConfig,key string,original,rejected,accepted []byte)error{
 if !validID(id)||runID==""||attempt<2{return ErrInvalidSession}
 _,source,scope,ok:=recoveryWindowInput(p,key,original);if !ok{return ErrInvalidSession}
 _,visible,acceptedScope,ok:=recoveryWindowInput(p,key,accepted)
 if !ok||scope!=acceptedScope{return ErrInvalidSession}
 src,_:=json.Marshal(source);dst,_:=json.Marshal(visible)
 if len(dst)>=len(src){return ErrInvalidSession}
 return s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil||x.ProviderRun.ID!=runID||x.ProviderRun.Phase!="sending"||x.Status!="requesting_ai"||x.ProviderRun.PayloadSHA256!=ProviderPayloadDigest(original){return ErrStaleRevision}
  audit,e:=s.readProviderAttemptsLocked(id);if e!=nil{return e}
  if audit.RunID!=runID||audit.Total!=attempt||len(audit.Attempts)<2{return ErrStaleRevision}
  last:=audit.Attempts[len(audit.Attempts)-1]
  if last.Outcome!=AttemptResponse||last.PayloadSHA256!=ProviderPayloadDigest(accepted)||last.RecoveryGeneration==0{return ErrInvalidSession}
  confirmed:=false
  for _,a:=range audit.Attempts[:len(audit.Attempts)-1]{
   if a.Outcome==AttemptContextRejected&&a.HTTPStatus==400&&a.DefiniteRejection&&a.PayloadSHA256==ProviderPayloadDigest(rejected){confirmed=true;break}
  }
  if !confirmed{return ErrInvalidSession}
  w,ok:=makeRecoveryWindow(source,visible,scope,cacheEpochBinding(x));if !ok{return ErrInvalidSession}
  // If the original staged payload was an applied accepted window,
  // compose back to its full source coordinates. If a matching pending
  // mapping is damaged, preserve the previous accepted recipe.
  if old,e:=s.readRecoveryWindowLocked(x,scope);e==nil&&old.Pending!=nil&&old.Pending.PayloadSHA256==ProviderPayloadDigest(original){
   composed,ok:=composeRecoveryWindow(old,w,original)
   if !ok{return ErrInvalidSession}
   w=composed
  }
  return s.writeRecoveryWindowLocked(id,w)
 })
}

// New full request is serialized/validated first. Only a strictly appended
// identical source prefix can reuse the previously accepted window; all new
// items and current envelope are retained. This never creates a new compact
// window or initiates egress. Missing/stale/corrupt state falls back to full.
func(s *Store)ApplyContextRecoveryWindow(id,owner string,revision uint64,p ProviderConfig,key string,full []byte)([]byte,bool){
 req,input,scope,ok:=recoveryWindowInput(p,key,full);if !ok{return full,false}
 var candidate []byte
 e:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.Revision!=revision{return ErrStaleRevision}
  if x.RetryMode!=RetryLimited&&x.RetryMode!=RetryUnlimited{return ErrInvalidSession}
  w,e:=s.readRecoveryWindowLocked(x,scope);if e!=nil{return e}
  if w.SourceCount>=len(input)||w.SourceDigest!=recoveryInputDigest(input[:w.SourceCount]){return ErrInvalidSession}
  retained:=make([]json.RawMessage,0,len(w.Items)+len(input)-w.SourceCount)
  prev:=-1
  for _,item:=range w.Items{
   if item.Index==-1&&recoverySummary(item.Summary){retained=append(retained,item.Summary);continue}
   if item.Index<=prev||item.Index>=w.SourceCount||len(item.Summary)!=0{return ErrInvalidSession}
   retained=append(retained,input[item.Index]);prev=item.Index
  }
  // Revalidate the recipe against the exact current source, not merely
  // its checksum. Keep every appended current instruction/receipt.
  if _,ok:=makeRecoveryWindow(input[:w.SourceCount],retained,scope,w.Binding);!ok{return ErrInvalidSession}
  retained=append(retained,input[w.SourceCount:]...)
  if len(retained)>MaxArchiveProjectionItems{return ErrInvalidSession}
  retainedHistory,ok:=recoveryHistory(retained);if !ok{return ErrInvalidSession}
  if pins,e:=s.readEvidencePinsLocked(x);e!=nil{return e}else if len(pins)>0{
   sourceHistory,ok:=recoveryHistory(input);if !ok{return ErrInvalidSession}
   for _,pin:=range pins{
    if EvidencePinPresent(sourceHistory,pin.Digest,pin.Alias)&&!EvidencePinPresent(retainedHistory,pin.Digest,pin.Alias){return ErrInvalidSession}
   }
  }
  req["input"],_=json.Marshal(retained)
  candidate,e=json.Marshal(req);if e!=nil{return e}
  if len(candidate)>=len(full){return ErrInvalidSession}
  if _,e=MeasureProviderPayload(p.APIType,candidate);e!=nil{return e}
  // Persist only indices/digests for this exact candidate before returning
  // it to the request builder. The accepted recipe itself stays unchanged.
  // A write failure falls back to full input; no unbound composition.
  mapping:=append([]recoveryWindowItem(nil),w.Items...)
  for i:=w.SourceCount;i<len(input);i++{mapping=append(mapping,recoveryWindowItem{Index:i})}
  w.Pending=&recoveryWindowProjection{PayloadSHA256:ProviderPayloadDigest(candidate),SourceCount:len(input),SourceDigest:recoveryInputDigest(input),Items:mapping}
  return s.writeRecoveryWindowLocked(id,w)
 })
 if e!=nil{return full,false}
 return candidate,true
}
