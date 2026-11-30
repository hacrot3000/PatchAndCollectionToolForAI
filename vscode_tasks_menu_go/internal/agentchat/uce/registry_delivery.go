package uce

import (
 "errors"
 "sort"
 "time"
)

// A native observation binding is written before provider egress. It is not
// evidence that a model saw the observation. Receipt IDs are scoped by the
// registry key, not provider conversation IDs.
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
 if len(evidence)==0||len(evidence)>32{return 0,nil}
 for _,e:=range evidence{if !e.valid(){return 0,errors.New("invalid UCE wire delivery evidence")}}
 done,err:=r.begin();if err!=nil{return 0,err};defer done()
 count:=0
 for k,entry:=range r.refs{
  if !sameScope(scope,entry.Scope){continue}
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
 if count==0{return 0,nil}
 if err=r.saveLocked();err!=nil{return 0,err}
 return count,nil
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
 var entries []RegisteredRef
 for _,e:=range present{
  if e.Ref.Kind==RefFile{
   if e.Coverage.ProofVersion!=1{continue}
  }else{
   deps:=r.dependencies(e)
   if len(deps)==0{continue}
   valid:=true
   for _,k:=range deps{
    parent,ok:=present[k]
    if !ok||parent.Ref.Kind!=RefFile||parent.Origin!="native_collect"||parent.Coverage.ProofVersion!=1||parent.Receipt!=e.Receipt{valid=false;break}
   }
   if !valid{continue}
  }
  entries=append(entries,e)
 }
 sort.Slice(entries,func(i,j int)bool{return entries[i].Ref.String()<entries[j].Ref.String()})
 return entries,nil
}
