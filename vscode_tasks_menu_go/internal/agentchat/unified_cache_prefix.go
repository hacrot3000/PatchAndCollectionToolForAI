package agentchat

import (
 "sync"
 "time"
)

// Unified attempts can overlap. Store bounded process-local hashes only.
// Capture the baseline at send, not completion; a later-completing old
// attempt must never replace a newer successful attempt's prefix.
const unifiedPrefixMaxScopes=32
const unifiedPrefixTTL=30*time.Minute

type unifiedPrefixEntry struct{
 sequence uint64
 at time.Time
 snapshot cachePrefixSnapshot
}
type unifiedPrefixAttempt struct{
 scope string
 sequence uint64
 snapshot cachePrefixSnapshot
 previous *cachePrefixSnapshot
}
type unifiedPrefixBaselines struct{
 mu sync.Mutex
 sequence uint64
 entries map[string]unifiedPrefixEntry
}
var sharedUnifiedPrefixBaselines unifiedPrefixBaselines

func(b *unifiedPrefixBaselines)begin(scope,api string,payload []byte,at time.Time)*unifiedPrefixAttempt{
 if !validAffinityKey(scope)||(api!="responses"&&api!="chat_completions"){return nil}
 snap,e:=cacheSnapshot(api,payload);if e!=nil||snap.Stateful{return nil}
 b.mu.Lock();defer b.mu.Unlock()
 b.prune(at)
 b.sequence++
 a:=&unifiedPrefixAttempt{scope:scope,sequence:b.sequence,snapshot:snap}
 if old,ok:=b.entries[scope];ok{v:=old.snapshot;a.previous=&v}
 return a
}
func(b *unifiedPrefixBaselines)prune(at time.Time){
 for k,v:=range b.entries{if at.Before(v.at)||at.Sub(v.at)>unifiedPrefixTTL{delete(b.entries,k)}}
}
func(b *unifiedPrefixBaselines)finish(a *unifiedPrefixAttempt,at time.Time,input int,usage ProviderCacheUsage,success bool)string{
 b.mu.Lock();defer b.mu.Unlock()
 b.prune(at)
 // Compare against the success visible at admission. Failed attempts and
 // late completions cannot contaminate the next successful baseline.
 common:=0;reason:="cold_or_scope_changed"
 if a.previous!=nil{common,_,reason=compareCacheSnapshots(*a.previous,a.snapshot)}
 if success{
  if b.entries==nil{b.entries=make(map[string]unifiedPrefixEntry)}
  if old,ok:=b.entries[a.scope];!ok||old.sequence<a.sequence{
   if !ok&&len(b.entries)>=unifiedPrefixMaxScopes{
    oldest:="";var oldestAt time.Time
    for key,v:=range b.entries{if oldest==""||v.at.Before(oldestAt){oldest,oldestAt=key,v.at}}
    delete(b.entries,oldest)
   }
   b.entries[a.scope]=unifiedPrefixEntry{sequence:a.sequence,at:at,snapshot:a.snapshot}
  }
 }
 return cachePrefixQuality(a.previous,&a.snapshot,common,reason,input,usage,success)
}
