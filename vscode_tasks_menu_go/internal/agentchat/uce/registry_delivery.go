package uce

import (
 "errors"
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
  if !sameScope(scope,entry.Scope)||entry.Delivery!=nil{continue}
  for _,e:=range evidence{
   for _,b:=range entry.ObservationBindings{
    if b==e.ObservationBinding{copy:=e;entry.Delivery=&copy;r.refs[k]=entry;count++;break}
   }
   if entry.Delivery!=nil{break}
  }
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
