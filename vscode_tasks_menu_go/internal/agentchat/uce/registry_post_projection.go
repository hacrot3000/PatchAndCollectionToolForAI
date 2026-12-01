package uce

import (
 "errors"
 "time"
)

// RebindPostStateProjection preserves an exact previously verified post-state
// catalog through an internal wire serialization change. No new ref or
// coverage is created. The new binding remains pending until actual delivery.
// Never use it for source-bearing COLLECT observations.
func(r *Registry) RebindPostStateProjection(scope RegistryScope,receipt string,original,projected ObservationBinding)(int,error){
 if !original.valid()||!projected.valid()||original.CatalogSHA256!=projected.CatalogSHA256||receipt==""{
  return 0,errors.New("invalid post-state projection binding")
 }
 done,err:=r.begin();if err!=nil{return 0,err};defer done()
 protected:=r.protectedLocked(nil);now:=time.Now()
 count:=0;changed:=false
 for k,e:=range r.refs{
  if !sameScope(scope,e.Scope)||e.Ref.Kind!=RefFile||e.Origin!="native_post_state"||e.Receipt!=receipt||
   (!now.Before(e.ExpiresAt)&&!protected[k]){continue}
  matched,exists:=false,false
  for _,b:=range e.ObservationBindings{
   if b==original{matched=true}
   if b==projected{exists=true}
  }
  if !matched{continue}
  count++
  if exists{continue}
  e.ObservationBindings=append(e.ObservationBindings,projected)
  if len(e.ObservationBindings)>8{e.ObservationBindings=append([]ObservationBinding(nil),e.ObservationBindings[len(e.ObservationBindings)-8:]...)}
  r.refs[k]=e;changed=true
 }
 if changed{if err=r.saveLocked();err!=nil{return 0,err}}
 return count,nil
}
