package server

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Private server-owned selection intent, written BEFORE the broker command.
// No bearer, password, model input, tool arguments or approval grant.
type sharedAgentPatchIntent struct {
 Version int
 Scope, Workspace, Owner, Conversation, CallID, ToolName string
 ProjectID, UserID identity.ID
 NativeID, QueuePath, SHA256, PromptID string
 Size int64
 Index int
}

func (i sharedAgentPatchIntent) record() agentchat.ToolCallRecord {
 return agentchat.ToolCallRecord{CallID:i.CallID,Name:i.ToolName,PatchSessionID:i.NativeID,QueuePath:i.QueuePath,PackageSHA256:i.SHA256,PackageSize:i.Size,PromptID:i.PromptID,SelectedIndex:i.Index}
}
func (i sharedAgentPatchIntent) matches(owner,conversation string,c agentchat.ToolCallRecord)bool{
 return i.Owner==owner&&i.Conversation==conversation&&i.CallID==c.CallID&&i.ToolName==c.Name&&i.NativeID==c.PatchSessionID&&i.QueuePath==c.QueuePath&&i.SHA256==c.PackageSHA256&&i.Size==c.PackageSize&&(c.PromptID==""||i.PromptID==c.PromptID)&&(c.SelectedIndex==0||i.Index==c.SelectedIndex)
}
func (i sharedAgentPatchIntent) valid(scope,workspace,nativeID string)bool{
 return i.Version==1&&i.Scope==scope&&i.Workspace==workspace&&nativeID!=""&&i.NativeID==nativeID&&i.ProjectID!=""&&i.UserID!=""&&i.Owner=="user:"+string(i.UserID)&&i.Conversation!=""&&i.CallID!=""&&i.PromptID!=""&&i.Index>0&&agentDownloadablePatchReceipt(i.record())&&isAgentPrivateQueueName(filepath.Base(i.QueuePath))
}
func sharedAgentPatchWatchID(nativeID string)string{
 h:=sha256.Sum256([]byte("shared-native-watch-v1\x00"+nativeID))
 return hex.EncodeToString(h[:16])
}

func(s *Server) sharedAgentPatchIntentPath(nativeID string,create bool)(string,string,error){
 if !s.Config.SharedServerEnabled||nativeID==""{return "","",errors.New("shared Patch intent unavailable")}
 scope,err:=s.agentProviderProjectScope();if err!=nil{return "","",err}
 private,err:=aiPrivatePath(s.agentOwnerWorkspace());if err!=nil{return "","",err}
 dir:=filepath.Join(filepath.Dir(private),"agent-native-intents-"+scope)
 if create{
  if err=os.MkdirAll(dir,0700);err!=nil{return "","",err}
 }
 info,err:=os.Lstat(dir)
 if err!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "","",errors.New("unsafe shared Patch intent directory")}
 return filepath.Join(dir,sharedAgentPatchWatchID(nativeID)+".json"),scope,nil
}

func(s *Server) readSharedAgentPatchIntent(nativeID string)(sharedAgentPatchIntent,bool){
 var i sharedAgentPatchIntent
 path,scope,e:=s.sharedAgentPatchIntentPath(nativeID,false);if e!=nil{return i,false}
 info,e:=os.Lstat(path);if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()>16384{return i,false}
 f,e:=os.Open(path);if e!=nil{return i,false};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(info,opened)||opened.Size()!=info.Size(){return i,false}
 data,e:=io.ReadAll(io.LimitReader(f,16385));if e!=nil||int64(len(data))!=info.Size(){return i,false}
 if json.Unmarshal(data,&i)!=nil||!i.valid(scope,s.Workspace,nativeID){return sharedAgentPatchIntent{},false}
 return i,true
}

func(s *Server) prepareSharedAgentPatchWatch(request context.Context,owner,conversation string,call agentchat.ToolCallRecord,prompt string,index int)error{
 if !s.Config.SharedServerEnabled{return nil}
 if e:=s.agentNativeQueueAdmission(request,owner);e!=nil{return e}
 b,ok:=request.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok||s.Sessions==nil{return errors.New("verified Patch watch identity unavailable")}
 path,scope,e:=s.sharedAgentPatchIntentPath(call.PatchSessionID,true);if e!=nil{return e}
 i:=sharedAgentPatchIntent{Version:1,Scope:scope,Workspace:s.Workspace,Owner:owner,Conversation:conversation,CallID:call.CallID,ToolName:call.Name,ProjectID:b.projectID,UserID:b.userID,NativeID:call.PatchSessionID,QueuePath:call.QueuePath,SHA256:call.PackageSHA256,Size:call.PackageSize,PromptID:prompt,Index:index}
 if !i.valid(scope,s.Workspace,call.PatchSessionID){return errors.New("invalid shared Patch selection intent")}
 meta,exists:=s.Sessions.Metadata(i.NativeID)
 if !exists||!agentSharedPatchMetadataMatches(meta,b,s.Workspace,i.NativeID){return errors.New("native Patch owner identity unavailable")}
 // Distinct lock namespace from a conversation turn. Keep it for the
 // lifetime of the live watcher so another daemon cannot adopt this intent.
 release,e:=acquireAgentTurnOSLockInScope(s.agentOwnerWorkspace(),scope,sharedAgentPatchWatchID(i.NativeID));if e!=nil{return e}
 handed:=false
 defer func(){if !handed{release()}}()
 raw,e:=json.Marshal(i);if e!=nil||len(raw)>16384{return errors.New("shared Patch intent exceeds bound")}
 tmp,e:=os.CreateTemp(filepath.Dir(path),".native-intent-");if e!=nil{return e}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(raw);e!=nil{tmp.Close();return e}
 if e=tmp.Sync();e!=nil{tmp.Close();return e}
 if e=tmp.Close();e!=nil{return e}
 // Never overwrite an earlier intent for the same broker session.
 if e=os.Link(tmp.Name(),path);e!=nil{return e}
 dir,e:=os.Open(filepath.Dir(path));if e!=nil{return e}
 e=dir.Sync();dir.Close();if e!=nil{return e}
 ctx:=s.agentServerContextForRequest(request)
 handed=true
 go func(){
  defer release()
  bounded,cancel:=context.WithTimeout(ctx,identity.SessionLifetime+time.Minute);defer cancel()
  s.monitorSharedAgentNativePatch(bounded,b,owner,conversation,i.record(),agentLivePermissionPoll)
 }()
 return nil
}

// A daemon crash loses process-local approval authority. Never resume or
// select a package from these intents. Only request Stop on the exact still
// active item, after proving metadata and native protocol again. The receipt
// remains for owner-scoped reconciliation even when the broker disappears.
func(s *Server) recoverSharedAgentPatchWatches(ctx context.Context){
 if !s.Config.SharedServerEnabled||s.Sessions==nil{return}
 ticker:=time.NewTicker(agentLivePermissionPoll);defer ticker.Stop()
 requested:=map[string]bool{}
 captured:=map[string]bool{}
 for{
  if ctx.Err()!=nil{return}
  seen:=map[string]bool{}
  for _,meta:=range s.Sessions.List(){
   if ctx.Err()!=nil{return}
   if !sharedAgentNativePatch(meta){continue}
   seen[meta.ID]=true
   if captured[meta.ID]{continue}
   if meta.Status!="running"&&meta.Status!="exited"&&meta.Status!="stopped"{continue}
   i,ok:=s.readSharedAgentPatchIntent(meta.ID);if !ok{continue}
   b:=agentBrowserSessionBinding{projectID:i.ProjectID,userID:i.UserID}
   if !s.sharedAgentPatchFinalMetadataMatches(meta,i){continue}
   release,e:=acquireAgentTurnOSLockInScope(s.agentOwnerWorkspace(),i.Scope,sharedAgentPatchWatchID(i.NativeID));if e!=nil{continue}
   fresh,exists:=s.Sessions.Metadata(i.NativeID)
   current,scopeErr:=s.agentProviderProjectScope()
   if ctx.Err()==nil&&scopeErr==nil&&current==i.Scope&&exists&&s.sharedAgentPatchFinalMetadataMatches(fresh,i)&&s.captureSharedAgentPatchFinal(i){
    captured[meta.ID]=true
   }else if ctx.Err()==nil&&scopeErr==nil&&current==i.Scope&&exists&&!requested[meta.ID]&&agentSharedPatchMetadataMatches(fresh,b,s.Workspace,i.NativeID)&&s.agentNativeStopMatches(i.record()){
    if e=s.Sessions.Stop(i.NativeID);e==nil{
     requested[meta.ID]=true
     s.recordAgentDebugEvent(i.Owner,i.Conversation,i.CallID,"tool","tool.restart_stop_requested","NATIVE_AUTHORITY_LOST","Daemon lost live native approval; Stop requested for exact item. Outcome remains unconfirmed.")
    }
   }
   release()
  }
  for id:=range requested{if !seen[id]{delete(requested,id)}}
  for id:=range captured{if !seen[id]{delete(captured,id)}}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
