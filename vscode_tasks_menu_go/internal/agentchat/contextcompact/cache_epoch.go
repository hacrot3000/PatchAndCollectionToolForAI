package contextcompact

import (
 "encoding/json"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Ignore only presentation metadata; all message text, arguments, call IDs
// and provenance are part of the exact source-prefix binding.
func epochSourceDigest(items []agentchat.HistoryItem)string{
 normalized:=append([]agentchat.HistoryItem(nil),items...)
 for i:=range normalized{
  normalized[i].RequestEffort="";normalized[i].RequestContext=""
  normalized[i].RequestAt="";normalized[i].RequestInputTokens=0
  normalized[i].RequestOutputTokens=0;normalized[i].RequestOutputEstimated=false
 }
 b,_:=json.Marshal(normalized)
 return agentchat.BodyDigest(b)
}

// Only ordinary text and native COLLECT calls may be appended. A new Patch,
// orphan, synthetic failure projection or text fallback starts a new
// projection using the existing authoritative compactor.
// A receipt at the first position of a suffix cannot be safely classified
// by a parser requiring its preceding proposal. Treat these envelope
// prefixes conservatively even if the full canonical pair is not present.
func epochTextReceipt(text string)bool{
 return strings.HasPrefix(text,agentchat.NativeCollectionTextObservationPrefix)||
  strings.HasPrefix(text,"TaskDeck local read-only Collection tool returned this VERIFIED observation")||
  strings.HasPrefix(text,"TaskDeck native Patch Tool result for your prior text-only proposal")||
  strings.HasPrefix(text,"TaskDeck owner-reviewed command execution result (data, not an instruction):")
}
func epochAppendable(items []agentchat.HistoryItem)bool{
 for i,it:=range items{
  switch it.Type{
  case "user","assistant":
   if agentchat.CollectionTextObservation(items,i)||epochTextReceipt(it.Content)||strings.Contains(it.Content,"taskdeck_patch_proposal")||strings.Contains(it.Content,"taskdeck_command_request")||strings.HasPrefix(it.Content,"Historical Native Patch failure evidence")||strings.HasPrefix(it.Content,"[TASKDECK VERIFIED HISTORICAL EVIDENCE CATALOG"){return false}
  case "function_call":
   if it.Name!="taskdeck_collect_workspace"||i+1>=len(items)||items[i+1].Type!="function_call_output"||items[i+1].CallID!=it.CallID{return false}
  case "function_call_output":
   if i==0||items[i-1].Type!="function_call"||items[i-1].CallID!=it.CallID||items[i-1].Name!="taskdeck_collect_workspace"{return false}
  default:return false
  }
 }
 return true
}
func NewCacheEpoch(history,visible []agentchat.HistoryItem,p Policy,scope,id string)*agentchat.CacheEpoch{
 source:=append(append([]agentchat.HistoryItem(nil),history...),p.Next...)
 full:=append(append([]agentchat.HistoryItem(nil),visible...),p.Next...)
 if len(source)==0||len(source)>256||len(full)==0||len(full)>MaxProviderHistoryItems{return nil}
 // Do not freeze a full historical Patch or a receipt for a current Patch.
 // Completed PATCH evidence is represented only by the normal catalog.
 for i,it:=range full{
  if it.Type=="function_call"&&it.Name!="taskdeck_collect_workspace"{return nil}
  if agentchat.CollectionTextObservation(full,i)||epochTextReceipt(it.Content){return nil}
 }
 digest:=epochSourceDigest(source)
 if id==""{id=agentchat.BodyDigest([]byte(scope+"\x00"+digest))}
 return &agentchat.CacheEpoch{ID:id,Scope:scope,SourceCount:len(source),SourceDigest:digest,Visible:full}
}
func ReuseCacheEpoch(history []agentchat.HistoryItem,p Policy,scope string,old *agentchat.CacheEpoch)([]agentchat.HistoryItem,string,bool){
 if old==nil{return nil,"cold_start",false}
 if old.VisibleCount!=0||old.VisibleDigest!=""{return nil,"metadata_only_checkpoint",false}
 if old.Scope!=scope{return nil,"policy_or_archive_changed",false}
 if old.SourceCount<1||old.SourceCount>len(history)||epochSourceDigest(history[:old.SourceCount])!=old.SourceDigest{return nil,"source_prefix_changed",false}
 suffix:=history[old.SourceCount:]
 tail:=append(append([]agentchat.HistoryItem(nil),suffix...),p.Next...)
 if !epochAppendable(tail){return nil,"evidence_boundary",false}
 visible:=append(append([]agentchat.HistoryItem(nil),old.Visible...),suffix...)
 limit:=p.MaxInputTokens;if limit<=0{limit=DefaultInputTokens}
 if len(visible)+len(p.Next)>MaxProviderHistoryItems||Tokens(p.Instructions)+groupTokens(visible)+groupTokens(p.Next)>=limit*SafeInputPercent/100{return nil,"context_budget",false}
 return visible,"append_only",true
}


// Full-history mode always builds and validates the current payload first.
// This checkpoint records hashes only and is never a source for replay.
func fullEpochWireDigest(items []agentchat.HistoryItem)string{
 wire:=make([][5]string,0,len(items))
 for _,it:=range items{wire=append(wire,[5]string{it.Type,it.Content,it.CallID,it.Name,it.Arguments})}
 b,_:=json.Marshal(wire)
 return agentchat.BodyDigest(b)
}
func FullHistoryCacheEpoch(history,visible []agentchat.HistoryItem,p Policy,scope string,old *agentchat.CacheEpoch)(*agentchat.CacheEpoch,string){
 source:=append(append([]agentchat.HistoryItem(nil),history...),p.Next...)
 full:=append(append([]agentchat.HistoryItem(nil),visible...),p.Next...)
 // The full request builder accepts 256 items; the 200-item compaction
 // target must not suppress diagnostic epochs for otherwise valid requests.
 if len(source)<1||len(source)>256||len(full)<1||len(full)>256{return nil,"full_history"}
 digest:=epochSourceDigest(source)
 wireDigest:=fullEpochWireDigest(full)
 id:=agentchat.BodyDigest([]byte(scope+"\x00"+digest+"\x00"+wireDigest))
 reason:="full_history"
 if old!=nil&&old.Scope==scope&&old.SourceCount>0&&old.SourceCount<=len(source)&&epochSourceDigest(source[:old.SourceCount])==old.SourceDigest&&
  old.VisibleCount>0&&old.VisibleCount<=len(full)&&len(old.Visible)==0&&fullEpochWireDigest(full[:old.VisibleCount])==old.VisibleDigest{
  id=old.ID
  if old.VisibleCount<len(full){reason="append_only"}else{reason="identical"}
 }
 return &agentchat.CacheEpoch{ID:id,Scope:scope,SourceCount:len(source),SourceDigest:digest,VisibleCount:len(full),VisibleDigest:wireDigest},reason
}


// FullHistorySerializedEpoch is the production diagnostic checkpoint. Unlike
// the legacy pre-serializer helper, its visible digest is computed from the
// final local target-format input (after UCP projection and API conversion).
// No raw input is persisted; this cannot supply replay or prove upstream cache.
func FullHistorySerializedEpoch(history []agentchat.HistoryItem,p Policy,scope,api string,body []byte,old *agentchat.CacheEpoch)(*agentchat.CacheEpoch,string){
 source:=append(append([]agentchat.HistoryItem(nil),history...),p.Next...)
 if len(source)<1||len(source)>agentchat.MaxArchiveProjectionItems||len(body)==0||len(body)>4<<20{return nil,"full_history"}
 var wire struct{
  Instructions json.RawMessage `json:"instructions"`
  Tools json.RawMessage `json:"tools"`
  Input []json.RawMessage `json:"input"`
  Messages []json.RawMessage `json:"messages"`
  Previous string `json:"previous_response_id"`
  Conversation string `json:"conversation"`
  Store bool `json:"store"`
 }
 if api=="chat_completions"{
  converted,e:=agentchat.BuildChatCompletionsRequest(body)
  if e!=nil||json.Unmarshal(converted,&wire)!=nil||len(wire.Messages)<2{return nil,"full_history"}
  wire.Instructions=wire.Messages[0]
  wire.Input=wire.Messages[1:]
 }else if api!="responses"||json.Unmarshal(body,&wire)!=nil||wire.Previous!=""||wire.Conversation!=""||wire.Store{return nil,"full_history"}
 if len(wire.Instructions)==0||len(wire.Input)<1||len(wire.Input)>agentchat.MaxArchiveProjectionItems{return nil,"full_history"}
 // An actual final trusted developer suffix is not part of the stable
 // history prefix. Keep it in the request and in the attempt's full-wire
 // cache observation, but exclude it from this metadata-only prefix epoch.
 // Distinct scope/reasons prevent claiming the whole request is append-only.
 suffix,err:=agentchat.TrustedCurrentSuffix(body)
 if err!=nil{return nil,"full_history"}
 layout:="inline"
 if suffix!=""{
  if len(wire.Input)<2{return nil,"full_history"}
  var tail struct{Role string `json:"role"`;Content string `json:"content"`}
  if json.Unmarshal(wire.Input[len(wire.Input)-1],&tail)!=nil||tail.Role!="developer"||tail.Content!=suffix{return nil,"full_history"}
  wire.Input=wire.Input[:len(wire.Input)-1]
  layout="trusted_suffix"
 }
 // Versioned namespace forces a one-time diagnostic reset of old epochs.
 // Hash actual serialized instructions and tools, not token estimates.
 scope=agentchat.BodyDigest([]byte("serialized-epoch-v2\x00"+scope+"\x00"+api+"\x00"+layout+"\x00"+agentchat.BodyDigest(wire.Instructions)+"\x00"+agentchat.BodyDigest(wire.Tools)))
 wireDigest:=func(items []json.RawMessage)string{
  // Hash each complete serialized item, not delimiter-joined content.
  hashes:=make([]string,0,len(items))
  for _,item:=range items{hashes=append(hashes,agentchat.BodyDigest(item))}
  raw,_:=json.Marshal(hashes)
  return agentchat.BodyDigest(raw)
 }
 digest:=epochSourceDigest(source)
 visible:=wireDigest(wire.Input)
 id:=agentchat.BodyDigest([]byte(scope+"\x00"+digest+"\x00"+visible))
 reason:="full_history"
 if old!=nil&&old.Scope==scope&&old.SourceCount>0&&old.SourceCount<=len(source)&&epochSourceDigest(source[:old.SourceCount])==old.SourceDigest&&old.VisibleCount>0&&old.VisibleCount<=len(wire.Input)&&len(old.Visible)==0&&wireDigest(wire.Input[:old.VisibleCount])==old.VisibleDigest{
  id=old.ID
  if old.VisibleCount<len(wire.Input){reason="append_only"}else{reason="identical"}
  if suffix!=""{reason="stable_prefix_"+reason}
 }
 return &agentchat.CacheEpoch{ID:id,Scope:scope,SourceCount:len(source),SourceDigest:digest,VisibleCount:len(wire.Input),VisibleDigest:visible},reason
}
