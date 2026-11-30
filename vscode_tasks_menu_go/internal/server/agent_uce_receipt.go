package server

import (
 "encoding/json"
 "net/http"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Local owner-only read of a successful native UCE receipt. No provider
// send, native action, new ref, or approval. Scope is intentionally limited
// to the current execution workspace; a separate worktree must be opened
// through its existing authorized execution context.
func(s *Server) agentUCEReceiptAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 w.Header().Set("Cache-Control","no-store")
 if r.Method!=http.MethodGet{http.Error(w,"method not allowed",405);return}
 owner:=aiPlanOwner(r)
 if owner!="local"||s.Config.SharedServerEnabled{http.Error(w,"local receipt access required",403);return}
 ref,ok:=uce.ParseRef(r.URL.Query().Get("p"))
 if !ok||ref.Kind!=uce.RefProposal||len(callID)>256{http.Error(w,"exact proposal and call required",400);return}
 target:=r.URL.Query().Get("path")
 if target!=""&&!ucePostPath(target){http.Error(w,"invalid target path",400);return}
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"journal unavailable",503);return}
 x,err:=store.Get(id,owner)
 if err!=nil||x.Workspace!=s.agentOwnerWorkspace(){http.Error(w,"receipt unavailable",404);return}
 reg,scope,err:=s.agentUCERegistry(owner,id)
 if err!=nil||scope.ProjectID!=x.ProjectID{http.Error(w,"receipt scope unavailable",404);return}
 p,err:=reg.LoadProposal(scope,ref)
 if err!=nil||p.ValidateIdentity()!=nil||p.InvocationID!=callID{http.Error(w,"proposal unavailable",404);return}
 call,ok:=agentFindUCEReceiptCall(store,x,callID)
 if !ok||!agentUCEReceiptCallMatches(call,p){http.Error(w,"receipt binding unavailable",404);return}
 raw,proof,ok:=s.agentReadUCEPostState(call)
 if !ok{http.Error(w,"exact native post-state unavailable",409);return}
 // Derive result only from the trusted reader; preserve native result fields
 // while keeping full proof in its own explicitly requested response.
 view,ok:=agentUCEReceiptView(raw,proof,target)
 if !ok{http.Error(w,"target not in verified receipt",404);return}
 view["proposal"]=ref.String()
 view["call_id"]=callID
 view["run_id"]=call.RunID
 view["package_sha256"]=call.PackageSHA256
 view["feedback_status"]=call.FeedbackStatus
 view["execution_enabled"]=false
 writeJSON(w,200,view)
}

func agentFindUCEReceiptCall(store *agentchat.Store,x agentchat.Session,callID string)(agentchat.ToolCallRecord,bool){
 var call agentchat.ToolCallRecord
 count:=0
 for _,v:=range x.ToolCalls{if v.CallID==callID{call=v;count++}}
 // Scan complete bounded archive for uniqueness. Never choose latest
 // matching call or infer a result from an archived summary.
 if x.PatchArchiveParts>agentFailureArchivePartsLimit{return call,false}
 for n:=x.PatchArchiveParts;n>0;n--{
  entries,e:=store.ArchivedPatchHistory(x.ID,x.Owner,n);if e!=nil{return call,false}
  for _,v:=range entries{if v.Call.CallID==callID{call=v.Call;count++}}
  if count>1{return call,false}
 }
 return call,count==1
}

func agentUCEReceiptCallMatches(call agentchat.ToolCallRecord,p *uce.StoredProposal)bool{
 return p!=nil&&call.CallID!=""&&call.CallID==p.InvocationID&&call.Name=="taskdeck_submit_patch"&&
  call.Status=="done"&&!call.TextFallback&&call.RunID!=""&&
  call.PackageSize>0&&call.QueuePath!=""&&ucePostDigest(p.PackageDigest)&&call.PackageSHA256==p.PackageDigest&&
  ucePostDigest(p.NormalizedArgumentsSHA)&&call.ArgumentsSHA256==p.NormalizedArgumentsSHA&&
  (p.NativeRunID==""||p.NativeRunID==call.RunID)
}

func agentUCEReceiptView(raw string,proof *ucePostState,target string)(map[string]any,bool){
 if proof==nil||len(proof.Files)==0||len(proof.Files)>64{return nil,false}
 var receipt map[string]json.RawMessage
 if json.Unmarshal([]byte(raw),&receipt)!=nil||receipt==nil{return nil,false}
 delete(receipt,"uce_post_state")
 view:=map[string]any{"native_receipt":receipt,"verified_post_state":true,"scope":proof.Scope,
  "file_count":len(proof.Files),"receipt_sha256":agentchat.ProviderPayloadDigest([]byte(raw))}
 if target!=""{
  for _,row:=range proof.Files{if row.Path==target{view["target"]=row;return view,true}}
  return nil,false
 }
 view["post_state"]=proof
 return view,true
}
