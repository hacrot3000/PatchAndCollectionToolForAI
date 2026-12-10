package server

import (
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/session"
)

// A terminal observation is a private durable projection of the broker's
// exact native item, NOT a reconstructed History report or execution grant.
// The package bytes were independently verified before publication.
type sharedAgentPatchFinal struct {
 Version int
 Intent sharedAgentPatchIntent
 RunID,Status,Result string
 ObservedAt time.Time
}

func(s *Server) sharedAgentPatchFinalMetadataMatches(meta session.Metadata,i sharedAgentPatchIntent)bool{
 return sharedAgentNativePatch(meta)&&meta.ID==i.NativeID&&
 meta.ProjectID==string(i.ProjectID)&&meta.OwnerUserID==string(i.UserID)&&
 s.agentNativePatchEvidenceMetadataAllowed(i.Owner,i.NativeID,meta)&&
 (meta.Status=="running"||meta.Status=="exited"||meta.Status=="stopped")
}

func(f sharedAgentPatchFinal) valid(i sharedAgentPatchIntent)bool{
 if f.Version!=1||f.Intent!=i||f.RunID==""||len(f.RunID)>128||
 f.ObservedAt.IsZero()||len(f.Result)==0||len(f.Result)>agentPatchFeedbackLimit{return false}
 var result struct{
  Status string `json:"status"`
  Name string `json:"name"`
  RunID string `json:"run_id"`
  RC *int `json:"rc"`
 }
 if json.Unmarshal([]byte(f.Result),&result)!=nil||result.RunID!=f.RunID||result.Name!=filepath.Base(i.QueuePath){return false}
 switch result.Status{
 case "PASS":return f.Status=="done"&&result.RC!=nil&&*result.RC==0
 case "FAIL","PREFLIGHT_FAIL","INCOMPLETE":
  return f.Status=="error"&&(result.RC==nil||*result.RC!=0)
 }
 return false
}

func(s *Server) readSharedAgentPatchFinal(i sharedAgentPatchIntent)(sharedAgentPatchFinal,bool){
 var f sharedAgentPatchFinal
 path,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false)
 if e!=nil||!i.valid(scope,s.Workspace,i.NativeID){return f,false}
 path+=".final.json"
 info,e:=os.Lstat(path)
 if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()>32768{return f,false}
 file,e:=os.Open(path);if e!=nil{return f,false};defer file.Close()
 opened,e:=file.Stat()
 if e!=nil||!os.SameFile(info,opened)||opened.Size()!=info.Size(){return f,false}
 raw,e:=io.ReadAll(io.LimitReader(file,32769))
 if e!=nil||int64(len(raw))!=info.Size()||json.Unmarshal(raw,&f)!=nil||!f.valid(i){return sharedAgentPatchFinal{},false}
 return f,true
}

// Recover a broker-written observation without trusting raw workspace
// History, mutable command journals or the current queue/archive contents.
func(s *Server) captureBrokerSharedAgentPatchFinal(i sharedAgentPatchIntent)bool{
 stored,ok:=s.readSharedAgentPatchIntent(i.NativeID)
 if !ok||stored!=i{return false}
 if _,ok:=s.readSharedAgentPatchFinal(i);ok{return true}
 observed,e:=session.ReadPrivateNativeFinal(i.Workspace,string(i.ProjectID),string(i.UserID),i.NativeID)
 if e!=nil||observed.Name!=filepath.Base(i.QueuePath)||observed.SHA256!=i.SHA256||
 observed.Size!=i.Size||observed.PromptID!=i.PromptID||observed.Item.Index!=i.Index{return false}
 state:=session.ProtocolState{Items:[]session.ProtocolItemState{observed.Item}}
 status,result,runID,ok:=agentPatchResultFromProtocol(state,agentPatchExpectation{Name:observed.Name,PromptID:i.PromptID,ItemIndex:i.Index})
 if !ok{return false}
 f:=sharedAgentPatchFinal{Version:1,Intent:i,RunID:runID,Status:status,Result:result,ObservedAt:observed.ObservedAt}
 return s.publishSharedAgentPatchFinal(i,f)
}

func(s *Server) captureSharedAgentPatchFinal(i sharedAgentPatchIntent)bool{
 if !s.Config.SharedServerEnabled||s.Sessions==nil{return false}
 stored,ok:=s.readSharedAgentPatchIntent(i.NativeID)
 if !ok||stored!=i{return false}
 if _,ok:=s.readSharedAgentPatchFinal(i);ok{return true}
 // v3 requires the broker-persisted exact terminal observation. Live
 // protocol state alone cannot bypass a failed durable broker publication.
 if agentPrivatePackageRuntimeName(filepath.Base(i.QueuePath)){return s.captureBrokerSharedAgentPatchFinal(i)}
 meta,ok:=s.Sessions.Metadata(i.NativeID)
 if !ok||!s.sharedAgentPatchFinalMetadataMatches(meta,i){return false}
 provider,ok:=s.Sessions.(session.ProtocolStateProvider);if !ok{return false}
 state,e:=provider.ProtocolState(i.NativeID)
 if e!=nil||len(state.Items)!=1{return false} // exact worker, not a mixed batch
 item:=state.Items[0]
 if item.Name!=filepath.Base(i.QueuePath)||!strings.EqualFold(item.Kind,"PATCH")||
 item.Index!=i.Index||item.RunID==""||len(item.RunID)>128{return false}
 status,result,runID,ok:=agentPatchResultFromProtocol(state,agentPatchExpectation{Name:item.Name,PromptID:i.PromptID,ItemIndex:i.Index})
 if !ok||runID!=item.RunID{return false}
 f:=sharedAgentPatchFinal{Version:1,Intent:i,RunID:runID,Status:status,Result:result,ObservedAt:time.Now().UTC()}
 if !f.valid(i){return false}
 record:=i.record();record.Status=status
 // Read and hash the very bytes obtained from an approved candidate.
 // No arbitrary ignore alias, old digest-only duplicate or global History.
 if agentPrivatePackageRuntimeName(item.Name){
  if e=session.VerifyPrivateNativeRuntimePackage(i.Workspace,string(i.ProjectID),string(i.UserID),item.Name,i.SHA256,i.Size,status=="done");e!=nil{return false}
 }else if _,_,e=s.agentReadDownloadPackage(record);e!=nil{return false}
 fresh,ok:=s.Sessions.Metadata(i.NativeID)
 if !ok||!s.sharedAgentPatchFinalMetadataMatches(fresh,i){return false}
 return s.publishSharedAgentPatchFinal(i,f)
}

func(s *Server) publishSharedAgentPatchFinal(i sharedAgentPatchIntent,f sharedAgentPatchFinal)bool{
 if !f.valid(i){return false}
 path,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false)
 if e!=nil||scope!=i.Scope{return false}
 raw,e:=json.Marshal(f);if e!=nil||len(raw)>32768{return false}
 tmp,e:=os.CreateTemp(filepath.Dir(path),".native-final-");if e!=nil{return false}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(raw);e!=nil{tmp.Close();return false}
 if e=tmp.Sync();e!=nil{tmp.Close();return false}
 if e=tmp.Close();e!=nil{return false}
 // No overwrite: concurrent observation may publish the same immutable
 // outcome but must never replace an earlier run or alter its evidence.
 if e=os.Link(tmp.Name(),path+".final.json");e!=nil{
  prior,ok:=s.readSharedAgentPatchFinal(i)
  return ok&&prior.RunID==f.RunID&&prior.Status==f.Status
 }
 dir,e:=os.Open(filepath.Dir(path));if e!=nil{return false}
 e=dir.Sync();dir.Close()
 return e==nil
}
