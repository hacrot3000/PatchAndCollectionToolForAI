package uce

import (
 "errors"
 "sort"
 "time"
)

// A native observation binding is written before provider egress. It is not
// evidence that a model saw the observation. Receipt IDs are scoped by the
// registry key, not provider conversation IDs.
// A canonical 256-item journal can hold up to 128 complete tool pairs.
// Match the provider projection and durable checkpoint admission limits.
const MaxWireDeliveryReceipts = 128

type ObservationBinding struct {
 ObservationSHA256 string `json:"observation_sha256"`
 CatalogSHA256 string `json:"catalog_sha256"`
}
type DeliveryEvidence struct {
 ObservationBinding
 RunID string `json:"run_id"`
 Attempt uint64 `json:"attempt"`
 PayloadSHA256 string `json:"payload_sha256"`
 At time.Time `json:"at"`
}

func(b ObservationBinding) valid()bool{return validDigest(b.ObservationSHA256)&&validDigest(b.CatalogSHA256)}
func(e DeliveryEvidence) valid()bool{return e.ObservationBinding.valid()&&validDigest(e.PayloadSHA256)&&e.RunID!=""&&len(e.RunID)<=128&&e.Attempt>0&&!e.At.IsZero()}

// Bind only the exact set of references actually inserted into the native
// catalog by the trusted projection producer. All-or-nothing metadata commit.
func(r *Registry) BindNativeObservation(scope RegistryScope,receipt string,refs []Ref,binding ObservationBinding)error{
 if !binding.valid()||receipt==""||len(refs)==0||len(refs)>1024{return errors.New("invalid UCE observation binding")}
 done,err:=r.begin();if err!=nil{return err};defer done()
 seen:=map[Ref]bool{}
 for _,ref:=range refs{
  k:=keyFor(scope,ref);entry,ok:=r.refs[k]
  if !ok||seen[ref]||entry.Receipt!=receipt||(entry.Origin!="native_collect"&&entry.Origin!="native_collect_search"&&entry.Origin!="native_collect_symbol"&&entry.Origin!="native_post_state"){return errors.New("UCE observation reference scope mismatch")}
  seen[ref]=true
  exists:=false
  for _,b:=range entry.ObservationBindings{if b==binding{exists=true;break}}
  if !exists{
   // Keep bounded pending projections. Dropping an unconfirmed old binding
   // loses authority only; it must never accidentally confer delivery.
   entry.ObservationBindings=append(entry.ObservationBindings,binding)
   if len(entry.ObservationBindings)>8{entry.ObservationBindings=append([]ObservationBinding(nil),entry.ObservationBindings[len(entry.ObservationBindings)-8:]...)}
   r.refs[k]=entry
  }
 }
 return r.saveLocked()
}

// ConfirmHistoricalDelivery is called only after a complete successful
// response to the actual wire payload. It never acknowledges a native PATCH
// or commits a provider response. It retains the first historical delivery
// per reference; later compaction does not widen historical line authority.
func(r *Registry) ConfirmHistoricalDelivery(scope RegistryScope,evidence []DeliveryEvidence)(int,error){
 if len(evidence)==0{return 0,nil}
 if len(evidence)>MaxWireDeliveryReceipts{return 0,errors.New("UCE wire delivery batch exceeds limit")}
 for _,e:=range evidence{if !e.valid(){return 0,errors.New("invalid UCE wire delivery evidence")}}
 done,err:=r.begin();if err!=nil{return 0,err};defer done()
 count:=r.confirmHistoricalDeliveryLocked(scope,evidence)
 if count==0{return 0,nil}
 if err=r.saveLocked();err!=nil{return 0,err}
 return count,nil
}

func(r *Registry) confirmHistoricalDeliveryLocked(scope RegistryScope,evidence []DeliveryEvidence)int{
 count:=0
 now:=time.Now();protected:=r.protectedLocked(nil)
 for k,entry:=range r.refs{
  if !sameScope(scope,entry.Scope)||(!now.Before(entry.ExpiresAt)&&!protected[k]){continue}
  changed:=false
  for _,e:=range evidence{
   matched:=false
   for _,binding:=range entry.ObservationBindings{if binding==e.ObservationBinding{matched=true;break}}
   if !matched&&entry.Delivery!=nil&&entry.Delivery.ObservationBinding==e.ObservationBinding{matched=true}
   if !matched{continue}
   if entry.Delivery==nil{copy:=e;entry.Delivery=&copy;changed=true}
   duplicate:=false
   for _,prior:=range entry.WireDeliveries{
    if prior.RunID==e.RunID&&prior.Attempt==e.Attempt&&prior.PayloadSHA256==e.PayloadSHA256&&prior.ObservationBinding==e.ObservationBinding{duplicate=true;break}
   }
   if !duplicate{
    entry.WireDeliveries=append(entry.WireDeliveries,e)
    if len(entry.WireDeliveries)>8{entry.WireDeliveries=append([]DeliveryEvidence(nil),entry.WireDeliveries[len(entry.WireDeliveries)-8:]...)}
    changed=true
   }
  }
  if changed{r.refs[k]=entry;count++}
 }
 return count
}

func(e RegisteredRef) HasHistoricalDelivery()bool{
 if e.Delivery==nil||!e.Delivery.valid(){return false}
 // Historical delivery is bound even if an old pending observation binding
 // was dropped from the bounded pending list. Registry is private storage.
 return true
}


// CoverageForWire returns ONLY coverage proven physically present in the
// explicitly named successful input. It is not remote context retention;
// never fall back to another run, earlier attempt, or historical coverage.
// Both Legacy and Unified store this index. Consumers must bind the query
// to the current canonical request (and its own durable response fence).
func(r *Registry) CoverageForWire(scope RegistryScope,runID string,attempt uint64,payloadSHA256 string)([]RegisteredRef,error){
 if runID==""||attempt==0||!validDigest(payloadSHA256){return nil,errors.New("invalid UCE active wire identity")}
 done,err:=r.begin();if err!=nil{return nil,err};defer done()
 now:=time.Now()
 protected:=r.protectedLocked(nil)
 // A post-state catalog contains only coordinates and hashes. It can
 // convey a new historical handle, never prove its raw lines are in this
 // payload. Require direct native collection evidence for all active rows.
 present:=map[registryKey]RegisteredRef{}
 for k,e:=range r.refs{
  if !sameScope(scope,e.Scope)||!e.HasHistoricalDelivery()||(!now.Before(e.ExpiresAt)&&!protected[k]){continue}
  if e.Origin!="native_collect"&&e.Origin!="native_collect_search"&&e.Origin!="native_collect_symbol"{continue}
  for _,proof:=range e.WireDeliveries{
   if proof.valid()&&proof.RunID==runID&&proof.Attempt==attempt&&proof.PayloadSHA256==payloadSHA256{
    present[k]=e;break
   }
  }
 }
 // Deterministic bounded verification of the actual CAS bytes. Metadata
 // alone is not proof of source integrity; missing/corrupt/over-budget
 // files and dependent handles are omitted, not treated as active.
 keys:=make([]registryKey,0,len(present))
 for k:=range present{keys=append(keys,k)}
 sort.Slice(keys,func(i,j int)bool{return registryKeyLess(keys[i],keys[j])})
 snapshots:=map[registryKey]*Snapshot{}
 budget:=16<<20
 var entries []RegisteredRef
 for _,k:=range keys{
  e:=present[k]
  if e.Ref.Kind!=RefFile||e.Origin!="native_collect"||e.Bytes<0||e.Bytes>budget{continue}
  budget-=e.Bytes
  raw,err:=r.readArtifactLocked(e.FullSHA256);if err!=nil{continue}
  s,err:=DeliveredSnapshot(e,raw);if err!=nil{continue}
  snapshots[k]=s
  entries=append(entries,e)
 }
 // Each derived ref and all parents must be in the SAME exact native
 // observation, not merely unrelated receipts in one request.
 for _,k:=range keys{
  e:=present[k]
  if e.Ref.Kind!=RefHandle&&e.Ref.Kind!=RefSearch{continue}
  deps:=r.dependencies(e);if len(deps)==0{continue}
  common:=false
  for _,d:=range e.WireDeliveries{
   if !d.valid()||d.RunID!=runID||d.Attempt!=attempt||d.PayloadSHA256!=payloadSHA256{continue}
   valid:=true
   for _,dep:=range deps{
    parent:=present[dep]
    if snapshots[dep]==nil||parent.Receipt!=e.Receipt{valid=false;break}
    found:=false
    for _,pd:=range parent.WireDeliveries{
     if pd.valid()&&pd.RunID==runID&&pd.Attempt==attempt&&pd.PayloadSHA256==payloadSHA256&&pd.ObservationBinding==d.ObservationBinding{found=true;break}
    }
    if !found{valid=false;break}
   }
   if valid{common=true;break}
  }
  if !common{continue}
  valid:=false
  if e.Ref.Kind==RefHandle{
   ref,ok:=ParseRef(e.ProfileID)
   parent:=snapshots[keyFor(scope,ref)]
   valid=ok&&parent!=nil&&parent.Path==e.Path&&parent.SHA256==e.FullSHA256&&len(e.Matches)==1&&len(e.Matches[e.Path])==1&&derivedCoverageValid(parent,e.Matches[e.Path])
  }else{
   valid=e.Complete&&len(e.SourceRefs)>0&&len(e.SourceRefs)==len(e.Matches)
   for path,ref:=range e.SourceRefs{
    parent:=snapshots[keyFor(scope,ref)]
    if parent==nil||parent.Path!=path||!derivedCoverageValid(parent,e.Matches[path]){valid=false;break}
   }
  }
  if valid{entries=append(entries,e)}
 }
 sort.Slice(entries,func(i,j int)bool{return entries[i].Ref.String()<entries[j].Ref.String()})
 return entries,nil
}
