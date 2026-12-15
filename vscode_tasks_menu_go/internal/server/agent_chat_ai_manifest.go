package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentUCPCapabilityHelp(workspace, name string) (patchtool.AIPackDocResponse, bool) {
	var content string
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "UCC":
		content = ucc.CompactCatalog()
	case "UCE":
		content = uce.CompactCatalog(uce.DefaultCapabilities())
	default:
		return patchtool.AIPackDocResponse{}, false
	}
	contract := agentInstalledCollectionContract(workspace)
	sum := sha256.Sum256([]byte(contract))
	content += " native_schema_sha256=" + hex.EncodeToString(sum[:])
	return patchtool.AIPackDocResponse{Status: "help", Name: strings.ToUpper(strings.TrimSpace(name)), Fingerprint: hex.EncodeToString(sum[:]), Content: content}, true
}

func parseAIManifestRequest(raw string) (name string, part int, err error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	var req struct {
		Name string `json:"name"`
		Part int    `json:"part"`
	}
	dec.DisallowUnknownFields()
	if err = dec.Decode(&req); err != nil {
		return "", 0, fmt.Errorf("invalid taskdeck_ai_manifest arguments: %w", err)
	}
	var trailing any
	if err = dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", 0, errors.New("taskdeck_ai_manifest arguments must contain exactly one JSON object")
	}
	name = strings.TrimSpace(req.Name)
	if name == "" {
		return "", 0, errors.New("taskdeck_ai_manifest requires non-empty name")
	}
	if len(name) > 160 || strings.ContainsAny(name, "\x00\r\n") {
		return "", 0, errors.New("taskdeck_ai_manifest name is invalid")
	}
	if req.Part < 0 {
		return "", 0, errors.New("taskdeck_ai_manifest part must be >= 0")
	}
	return name, req.Part, nil
}

// Shared read-only manifest resolver; both legacy and Run Manager use it.
// Invalid arguments are ordinary repairable observations, not provider errors.
func agentManifestObservation(workspace, arguments string, databaseAvailable ...bool) (string, patchtool.AIPackDocResponse, string, bool, error) {
 name,part,err:=parseAIManifestRequest(arguments)
 if err!=nil {
  return runCollectionDiagnostic("AI_MANIFEST_INVALID", scrubAIContext(err.Error(),240)+"; use {\"name\":\"UCC\"} or catalog, exact name + part",true),patchtool.AIPackDocResponse{},"",true,nil
 }
 if strings.EqualFold(name,"DATABASE"){
  if len(databaseAvailable)!=1||!databaseAvailable[0] {
   return runCollectionDiagnostic("DB_TOOL_UNAVAILABLE","Database write tools are not available in this Agent Chat mode. Do not retry DATABASE help or bypass permission; use native read-only SELECT if sufficient, otherwise report the unavailable capability.",false),patchtool.AIPackDocResponse{},name,false,nil
  }
  if part>1{return runCollectionDiagnostic("AI_MANIFEST_INVALID","DATABASE grammar has one part; omit part or use part=1.",true),patchtool.AIPackDocResponse{},name,true,nil}
  sum:=sha256.Sum256([]byte(agentdb.Help))
  payload:=patchtool.AIPackDocResponse{Status:"help",Name:"DATABASE",Fingerprint:hex.EncodeToString(sum[:]),Content:agentdb.Help}
  observed,err:=json.Marshal(payload)
  return string(observed),payload,"DATABASE",false,err
 }
 executable,err:=os.Executable()
 if err!=nil{return "",patchtool.AIPackDocResponse{},"",false,err}
 payload,ok:=agentUCPCapabilityHelp(workspace,name)
 if ok&&part>1 {return runCollectionDiagnostic("AI_MANIFEST_INVALID","Grammar help has one part; omit part or use part=1.",true),patchtool.AIPackDocResponse{},name,true,nil}
 if !ok {
  payload,err=patchtool.ReadAIDoc(workspace,executable,name,part)
  if err!=nil{return runCollectionDiagnostic("AI_MANIFEST_UNAVAILABLE","Document unavailable; request catalog and exact part. No document delivered.",true),payload,name,true,nil}
 }
 // The doc reader returns explicit semantic denials as values, not Go errors.
 // They are not delivered documents and must consume the repair budget.
 if payload.Status=="not_found"||payload.Status=="exhausted" {return runCollectionDiagnostic("AI_MANIFEST_INVALID",scrubAIContext(payload.Message,240),true),payload,name,true,nil}
 observed,err:=json.Marshal(payload)
 if err!=nil{return "",payload,name,false,err}
 if name=="full_sync"&&payload.Name!=""{name=payload.Name}
 return string(observed),payload,name,false,nil
}

// Note only the actual prepared document; this ledger never grants execution
// or replaces the authoritative provider journal. Unknown egress stays unknown.
func agentNoteManifest(workspace,sessionID,providerID,modelID string,identity patchtool.ProjectIdentity,name,status string,payload patchtool.AIPackDocResponse) {
 if name==""||!agentManifestDeliveryStatus(payload.Status){return}
 scope:=ucm.Scope{Workspace:workspace,ProjectKey:identity.Key,ProjectID:identity.ID,SessionID:sessionID,ProviderID:providerID+":"+modelID}
 if ledger,err:=ucm.OpenDocSync(workspace);err==nil{
  _=ledger.Note(scope,ucm.DocSyncState{Name:name,Status:status,Part:payload.Part,Parts:payload.Parts,SyncPart:payload.SyncPart,SyncParts:payload.SyncParts,Fingerprint:payload.Fingerprint,ContentSHA256:payload.ContentSHA256})
 }
}

func agentManifestDeliveryStatus(status string)bool{
 switch status{case "help","catalog","delivered_part":return true};return false
}


// Match only the current manifest continuation's canonical call/output and
// its actual serialized provider input (including the deterministic compact
// projection). Historical text, an unrelated receipt, or a dropped output
// cannot become document delivery evidence.
func agentManifestWireObservation(x agentchat.Session, runID string, wire []byte)(patchtool.AIPackDocResponse,string,bool){
 var doc patchtool.AIPackDocResponse
 run:=x.ProviderRun
 if run==nil||run.ID!=runID||run.Kind!="ai_manifest"||run.Phase!="sending"||run.CallID==""{return doc,"",false}
 var call,output *agentchat.HistoryItem
 for i:=range x.History{
  it:=&x.History[i]
  if it.CallID!=run.CallID{continue}
  if it.Type=="function_call"&&it.Name==agentchat.AIManifestToolName&&call==nil&&output==nil{call=it;continue}
  if it.Type=="function_call_output"&&call!=nil&&output==nil{output=it;continue}
  return doc,"",false
 }
 if call==nil||output==nil||output!=&x.History[len(x.History)-1]{return doc,"",false}
 name,part,err:=parseAIManifestRequest(call.Arguments)
 if err!=nil||json.Unmarshal([]byte(output.Content),&doc)!=nil||!agentManifestDeliveryStatus(doc.Status){return doc,"",false}
 if part==0{part=1}
 switch doc.Status{
 case "catalog":
  if name!="catalog"||len(doc.Catalog)==0{return doc,"",false}
 case "help":
  grammar:=strings.ToUpper(name)
  if (grammar!="UCC"&&grammar!="UCE"&&grammar!="DATABASE")||part!=1||doc.Name!=grammar||doc.Content==""{return doc,"",false}
 case "delivered_part":
  sum:=sha256.Sum256([]byte(doc.Content))
  if doc.Name==""||doc.Part<1||doc.Part>doc.Parts||hex.EncodeToString(sum[:])!=doc.ContentSHA256{return doc,"",false}
  if name=="full_sync"{
   if doc.SyncPart!=part||doc.SyncPart>doc.SyncParts{return doc,"",false}
  }else if doc.Name!=name||doc.Part!=part||doc.SyncPart!=doc.Part||doc.SyncParts!=doc.Parts{return doc,"",false}
 }
 var req struct{Input []struct{Type string;CallID string `json:"call_id"`;Output string}}
 if json.Unmarshal(wire,&req)!=nil{return doc,"",false}
 compact,_:=agentchat.CompactAIDocumentObservation(output.Content)
 count:=0
 for _,it:=range req.Input{
  if it.Type!="function_call_output"||it.CallID!=run.CallID{continue}
  if it.Output!=output.Content&&(compact==""||it.Output!=compact){return doc,"",false}
  count++
 }
 if count!=1{return doc,"",false}
 if doc.Name!=""{name=doc.Name}
 return doc,name,true
}

func (s *Server) agentNoteManifestAttempt(store *agentchat.Store,owner,id,runID,providerID string,wire []byte,status string){
 if store==nil{return}
 x,err:=store.Get(id,owner)
 if err!=nil||x.ProviderID!=providerID||x.ModelID!=modelFromAgentPayload(wire){return}
 doc,name,ok:=agentManifestWireObservation(x,runID,wire)
 if !ok{return}
 identity,err:=s.agentOwnerJournalProjectIdentity()
 if err!=nil||identity.ID!=x.ProjectID{return}
 agentNoteManifest(s.agentOwnerWorkspace(),id,providerID,x.ModelID,identity,name,status,doc)
}


// Unified attempts are bound to their immutable run spec and verified
// snapshot history. Reuse the exact same receipt matcher as Legacy.
func agentRunManifestWireObservation(spec agentchat.RunSpec,history []agentchat.HistoryItem,wire []byte)(patchtool.AIPackDocResponse,string,bool){
 var empty patchtool.AIPackDocResponse
 if len(history)<2{return empty,"",false}
 last:=history[len(history)-1]
 if last.Type!="function_call_output"||last.OriginRunID!=spec.RunID||last.ProviderID!=spec.ProviderID||last.ModelID!=spec.ModelID||last.ParentTurnID!=spec.ParentTurnID{return empty,"",false}
 for _,item:=range history{
  if item.Type=="function_call"&&item.CallID==last.CallID{
   if item.Name!=agentchat.AIManifestToolName||item.OriginRunID!=spec.RunID||item.ProviderID!=spec.ProviderID||item.ModelID!=spec.ModelID||item.ParentTurnID!=spec.ParentTurnID{return empty,"",false}
  }
 }
 x:=agentchat.Session{History:history,ProviderRun:&agentchat.ProviderRun{ID:spec.RunID,Kind:"ai_manifest",Phase:"sending",CallID:last.CallID}}
 return agentManifestWireObservation(x,spec.RunID,wire)
}
