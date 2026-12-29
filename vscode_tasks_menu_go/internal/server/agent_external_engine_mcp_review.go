package server

import (
 "context"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// A trusted resolver binds the private target fingerprint to the exact
// request and produces a human-readable target description. A request's
// model-supplied profile ID alone is never review evidence.
type ExternalMCPReviewResolver interface{
 ResolveMCPReview(context.Context,agentengine.SessionRef,agentengine.MCPRequest)(ExternalMCPReviewTarget,error)
}
type ExternalMCPReviewTarget struct{Label,Fingerprint string}
type externalMCPReviewRecord struct{
 Ref agentengine.SessionRef
 RunKey string
 Request agentengine.MCPRequest
 Target ExternalMCPReviewTarget
 Fingerprint,State string
 ExpiresAt int64
 CER *commandrequest.Ledger `json:",omitempty"`
 SSHSettled bool `json:",omitempty"`
 SSHReceipt *commandrequest.ExecutionReceipt `json:",omitempty"` // compatibility with batch 120
 SSHReceiptStartedAt *time.Time `json:",omitempty"`
 Task *externalTaskExecution `json:",omitempty"`
 DatabaseCommit *externalDatabaseCommitEvidence `json:",omitempty"`
 TransferSettlement *externalTransferSettlementEvidence `json:",omitempty"`
}
const externalMCPReviewTTL=5*time.Minute
const externalMCPReviewMax=4096
type ExternalMCPReviewStore struct{
 root string
 gate *ExternalRunGate
 resolver ExternalMCPReviewResolver
 // Optional authoritative remote settlement verifier, never an exit-code guess.
 SSHSettlement ExternalSSHSettlementVerifier
}
var _ mcpbridge.ReviewAdmission=(*ExternalMCPReviewStore)(nil)
var _ agentengine.MCPReviewController=(*ExternalMCPReviewStore)(nil)
func OpenExternalMCPReviews(root string,gate *ExternalRunGate,resolver ExternalMCPReviewResolver)(*ExternalMCPReviewStore,error){
 if gate==nil||resolver==nil||!filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,agentengine.ErrDisabled}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return nil,agentengine.ErrScope}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,agentengine.ErrScope}
 return &ExternalMCPReviewStore{root:root,gate:gate,resolver:resolver},nil
}
func reviewFingerprint(r externalMCPReviewRecord)(string,error){
 return operation.Digest(struct{Ref agentengine.SessionRef;RunKey string;Request agentengine.MCPRequest;Target ExternalMCPReviewTarget;ExpiresAt int64}{r.Ref,r.RunKey,r.Request,r.Target,r.ExpiresAt})
}
func validMCPReview(r externalMCPReviewRecord)bool{
 if r.Ref.Validate(r.Ref.Scope,agentengine.OpenCodeEngine)!=nil||r.Ref.ConversationID==""||
 !validAttemptHex(r.RunKey,32)||!validExternalEffectID(r.Request.OperationID)||len(r.Request.Tool)==0||len(r.Request.Tool)>64||
 len(r.Request.Arguments)>96<<10||!json.Valid(r.Request.Arguments)||len(r.Target.Label)==0||len(r.Target.Label)>1024||
 !validAttemptHex(r.Target.Fingerprint,32)||r.ExpiresAt<=0{return false}
 switch r.State{case "pending","approved","rejected","consumed":default:return false}
 if r.CER!=nil{
  if r.Request.Tool!="ssh_execute"||r.State!="consumed"||len(r.CER.Entries)!=1{return false}
  entry:=r.CER.Entries[0]
  id,script,e:=externalMCPSSHArguments(r.Request.Arguments);if e!=nil{return false}
  block,e:=externalSSHBlock(r.Request.OperationID,id,script);if e!=nil||entry.Block!=block||entry.Original!=block{return false}
  digest,e:=commandrequest.ApprovalDigest(entry.Scope,block);if e!=nil||entry.ApprovalDigest!=digest{return false}
  pin,e:=sshReviewTargetPin(ExternalSSHReviewBinding{OperationID:r.Request.OperationID,ApprovalDigest:digest,Scope:entry.Scope,Block:block})
  if e!=nil||pin!=r.Target.Fingerprint{return false}
  switch entry.Status{case commandrequest.Running,commandrequest.Unknown,commandrequest.Cancelled,commandrequest.NotStarted,commandrequest.Success,commandrequest.Failed:default:return false}
  if r.SSHSettled&&entry.Status!=commandrequest.NotStarted&&entry.Status!=commandrequest.Success&&entry.Status!=commandrequest.Failed{return false}
  if r.SSHReceiptStartedAt!=nil&&(r.SSHReceipt!=nil||entry.Status!=commandrequest.Success&&entry.Status!=commandrequest.Failed||entry.Archive==nil||entry.Console==nil){return false}
  if r.SSHReceipt!=nil{
   v:=r.SSHReceipt
   if entry.Status!=v.Status||entry.ExitCode==nil||v.ExitCode==nil||*entry.ExitCode!=*v.ExitCode||entry.Archive==nil||entry.Console==nil||!entry.EndedAt.Equal(v.EndedAt){return false}
   if entry.Status!=commandrequest.Success&&entry.Status!=commandrequest.Failed{return false}
   left,e:=operation.Digest(entry.Archive);if e!=nil{return false};right,e:=operation.Digest(v.Archive);if e!=nil||left!=right||*entry.Console!=v.Console{return false}
  }
 }else if r.SSHSettled||r.SSHReceipt!=nil||r.SSHReceiptStartedAt!=nil{return false}
 if r.Task!=nil&&!validExternalTaskExecution(r){return false}
 if r.DatabaseCommit!=nil&&!validExternalDatabaseCommit(r){return false}
 if r.TransferSettlement!=nil&&!validExternalTransferSettlement(r){return false}
 d,e:=reviewFingerprint(r);return e==nil&&d==r.Fingerprint
}
func(s *ExternalMCPReviewStore) path(id string)(string,error){if !validExternalEffectID(id){return "",agentengine.ErrScope};return filepath.Join(s.root,id+".json"),nil}
func(s *ExternalMCPReviewStore) read(id string)(externalMCPReviewRecord,error){
 var r externalMCPReviewRecord;path,e:=s.path(id);if e!=nil{return r,e}
 st,e:=os.Lstat(path);if e!=nil{return r,e}
 if !st.Mode().IsRegular()||st.Mode().Perm()!=0600||st.Size()>2<<20{return r,operation.ErrStorage}
 f,e:=os.Open(path);if e!=nil{return r,e};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return r,operation.ErrStorage}
 raw,e:=io.ReadAll(io.LimitReader(f,(2<<20)+1))
 if e!=nil||len(raw)>2<<20||json.Unmarshal(raw,&r)!=nil||!validMCPReview(r)||r.Request.OperationID!=id{return externalMCPReviewRecord{},operation.ErrStorage}
 return r,nil
}
func(s *ExternalMCPReviewStore) write(r externalMCPReviewRecord)error{
 if !validMCPReview(r){return operation.ErrStorage}
 path,e:=s.path(r.Request.OperationID);if e!=nil{return e}
 raw,e:=json.Marshal(r);if e!=nil||len(raw)>2<<20{return operation.ErrStorage}
 f,e:=os.CreateTemp(s.root,".review-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),path);e!=nil{return e};d,e:=os.Open(s.root);if e!=nil{return e};defer d.Close();return d.Sync()
}
// All review state transitions share the run gate mutex. No browser decision
// can race terminal settlement and grant a later primary run.
func(s *ExternalMCPReviewStore) activeLocked(ctx context.Context,ref agentengine.SessionRef)(string,error){
 g:=s.gate;if g.closed||g.poisoned{return "",operation.ErrStorage}
 key:="";for id,r:=range g.records{if r.Settled||r.Ref!=ref{continue};h:=g.holds[id];if key!=""||h==nil||h.settling{return "",operation.ErrUnknown};key=id}
 if key==""||!externalMCPCallerMatches(ctx,ref,key){return "",agentengine.ErrScope};return key,nil
}
func(s *ExternalMCPReviewStore) resolve(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPReviewTarget,error){
 if s==nil||ctx==nil||ctx.Err()!=nil||s.gate.authorizeEffect(ctx,ref)!=nil||!validExternalEffectID(req.OperationID)||len(req.Arguments)>96<<10||inspectExternalJSON(ctx,req.Arguments)!=nil{return ExternalMCPReviewTarget{},agentengine.ErrScope}
 target,e:=s.resolver.ResolveMCPReview(ctx,ref,req);raw,enc:=json.Marshal(target.Label)
 if e!=nil||enc!=nil||len(target.Label)==0||len(target.Label)>1024||!validAttemptHex(target.Fingerprint,32)||inspectExternalJSON(ctx,raw)!=nil{return ExternalMCPReviewTarget{},agentengine.ErrScope};return target,nil
}
func(s *ExternalMCPReviewStore) prepare(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)error{
 target,e:=s.resolve(ctx,ref,req);if e!=nil{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 key,e:=s.activeLocked(ctx,ref);if e!=nil{return e}
 r,e:=s.read(req.OperationID)
 if os.IsNotExist(e){
  entries,e:=os.ReadDir(s.root);if e!=nil||len(entries)>=externalMCPReviewMax{return operation.ErrStorage}
  r=externalMCPReviewRecord{Ref:ref,RunKey:key,Request:req,Target:target,State:"pending",ExpiresAt:time.Now().Add(externalMCPReviewTTL).Unix()}
  r.Fingerprint,e=reviewFingerprint(r);if e!=nil{return e}
  if e=s.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage}
 }else if e!=nil{return e}
 candidate:=r;candidate.Ref=ref;candidate.RunKey=key;candidate.Request=req;candidate.Target=target
 digest,e:=reviewFingerprint(candidate);if e!=nil||digest!=r.Fingerprint||r.ExpiresAt<=time.Now().Unix(){return agentengine.ErrConflict}
 switch r.State{case "approved":return nil;case "pending":return mcpbridge.ErrReviewRequired;case "rejected":return agentengine.ErrScope;default:return operation.ErrUnknown}
}
func(s *ExternalMCPReviewStore) PrepareReview(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)error{
 // Bound wait to leave time for the existing 60-second MCP request.
 // No journal/effect intent is created while waiting for review. On
 // timeout only the identical pre-dispatch request can be reconsidered.
 wait,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
 tick:=time.NewTicker(250*time.Millisecond);defer tick.Stop()
 for{e:=s.prepare(wait,ref,req);if e!=mcpbridge.ErrReviewRequired{return e};select{case <-wait.Done():return mcpbridge.ErrReviewRequired;case <-tick.C:}}
}
func(s *ExternalMCPReviewStore) ConsumeReview(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)error{
 target,e:=s.resolve(ctx,ref,req);if e!=nil{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 key,e:=s.activeLocked(ctx,ref);if e!=nil{return e}
 r,e:=s.read(req.OperationID);if e!=nil{return e}
 candidate:=r;candidate.Ref=ref;candidate.RunKey=key;candidate.Request=req;candidate.Target=target
 digest,e:=reviewFingerprint(candidate);effect,ok:=g.effects[req.OperationID];reqDigest,hashErr:=operation.Digest(req)
 if e!=nil||hashErr!=nil||digest!=r.Fingerprint||r.State!="approved"||r.ExpiresAt<=time.Now().Unix()||
 !ok||effect.RunKey!=key||effect.Tool!=req.Tool||effect.Digest!=reqDigest||effect.Receipt.Certainty!=agentengine.Unknown{return operation.ErrUnknown}
 r.State="consumed";if e=s.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
func(s *ExternalMCPReviewStore) ListReviews(ctx context.Context,ref agentengine.SessionRef)([]agentengine.MCPReviewView,error){
 if s==nil||ctx==nil||s.gate.auth.Authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID)!=nil{return nil,agentengine.ErrScope}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 out:=[]agentengine.MCPReviewView{}
 key,e:=s.activeLocked(ctx,ref);if e!=nil{return out,nil}
 entries,e:=os.ReadDir(s.root);if e!=nil||len(entries)>externalMCPReviewMax{return nil,operation.ErrStorage}
 for _,entry:=range entries{
  name:=entry.Name();if filepath.Ext(name)!=".json"{continue}
  id:=name[:len(name)-5];r,e:=s.read(id);if e!=nil{return nil,e}
  if r.Ref!=ref||r.RunKey!=key||r.ExpiresAt<=time.Now().Unix()||r.State!="pending"{continue}
  out=append(out,agentengine.MCPReviewView{ID:id,Tool:r.Request.Tool,Target:r.Target.Label,Arguments:string(r.Request.Arguments),Fingerprint:r.Fingerprint,State:r.State,ExpiresAt:r.ExpiresAt})
  if len(out)>=16{break}
 }
 return out,nil
}
func(s *ExternalMCPReviewStore) DecideReview(ctx context.Context,ref agentengine.SessionRef,d agentengine.MCPReviewDecision)error{
 if s==nil||ctx==nil||ctx.Err()!=nil||d.Allow==nil||*d.Allow&&!d.ConfirmResult||s.gate.auth.Authorize(ctx,ref.Scope,agentengine.ActionPermission,ref.ConversationID)!=nil{return agentengine.ErrScope}
 // Re-resolve the saved request outside the gate lock before approval.
 r,e:=s.read(d.ID);if e!=nil||r.Ref!=ref||r.Fingerprint!=d.Fingerprint{return agentengine.ErrScope}
 target,e:=s.resolve(ctx,ref,r.Request);if e!=nil&&*d.Allow{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 key,e:=s.activeLocked(ctx,ref);if e!=nil{return e}
 current,e:=s.read(d.ID);if e!=nil||current.Ref!=ref||current.RunKey!=key||current.Fingerprint!=d.Fingerprint||
 current.State!="pending"||current.ExpiresAt<=time.Now().Unix(){return agentengine.ErrConflict}
 if *d.Allow{if current.Target!=target{return agentengine.ErrConflict};current.State="approved"}else{current.State="rejected"}
 if e=s.write(current);e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
