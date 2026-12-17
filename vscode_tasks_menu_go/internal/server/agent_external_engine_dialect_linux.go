//go:build linux && (amd64 || arm64)

package server

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "os"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

// externalDialectReport is an administrator attestation from a controlled
// real-host smoke against the exact binary and captured schema. A schema
// alone, a version string, or a fake-server test does not qualify.
// This is a deployment trust input, not independently generated test evidence.
type externalDialectReport struct {
 Version int
 NativeVersion, BinarySHA256, SchemaSHA256 string
 WorkspaceRoot, NativeProjectID string
 Passed []string
 ChildActiveLimit int
}

type pinnedExternalDialect struct {
 profile LocalExternalProfile
 profilePin string
}

var _ opencode.DialectAdmission = (*pinnedExternalDialect)(nil)

func readPinnedDialectArtifact(path, pin string, max int64) ([]byte, error) {
 if len(pin)!=64 || localRootOwnedPath(path,true)!=nil { return nil,agentengine.ErrScope }
 st,e:=os.Lstat(path)
 if e!=nil || st.Size()<=0 || st.Size()>max { return nil,agentengine.ErrScope }
 f,e:=os.Open(path)
 if e!=nil { return nil,agentengine.ErrScope }
 defer f.Close()
 opened,e:=f.Stat()
 if e!=nil || !os.SameFile(st,opened) { return nil,agentengine.ErrScope }
 raw,e:=io.ReadAll(io.LimitReader(f,max+1))
 if e!=nil || int64(len(raw))>max || localProfileDigest(raw)!=pin { return nil,agentengine.ErrScope }
 return raw,nil
}

// Normalize parameter names only, not literal paths or versions. The
// adapter uses the V2 endpoints below, not arbitrary operations from schema.
func dialectRoute(path string) string {
 parts:=strings.Split(path,"/")
 for i,p:=range parts {
  if len(p)>2 && p[0]=='{' && p[len(p)-1]=='}' { parts[i]="{}" }
 }
 return strings.Join(parts,"/")
}

func validatePinnedDialect(p LocalExternalProfile, schema, report []byte) (v2.SessionLocation,bool,error) {
 var none v2.SessionLocation
 if p.NativeVersion=="" || !strings.HasPrefix(p.NativeVersion,"2.") || len(p.BinarySHA256)!=64 ||
    localProfileDigest(schema)!=p.DialectSchemaSHA256 || localProfileDigest(report)!=p.DialectReportSHA256 {
  return none,false,agentengine.ErrScope
 }
 var evidence externalDialectReport
 decoder:=json.NewDecoder(bytes.NewReader(report));decoder.DisallowUnknownFields()
 var extra any
 if decoder.Decode(&evidence)!=nil || decoder.Decode(&extra)!=io.EOF || evidence.Version!=1 ||
    evidence.NativeVersion!=p.NativeVersion || evidence.BinarySHA256!=p.BinarySHA256 ||
    evidence.SchemaSHA256!=p.DialectSchemaSHA256 || evidence.WorkspaceRoot!=p.WorkspaceRoot ||
    strings.TrimSpace(evidence.NativeProjectID)!=evidence.NativeProjectID ||
    evidence.NativeProjectID=="" || len(evidence.NativeProjectID)>256 {
  return none,false,agentengine.ErrScope
 }
 // Each named check is an explicit result from the pinned native smoke.
 // No claim about optional capabilities is inferred from core acceptance.
 passed:=map[string]bool{}
 for _,check:=range evidence.Passed {
  switch check {
  case "private-runtime-identity","session-location","fresh-prompt-queue","message-inbox-correlation",
       "snapshot-pagination","interrupt","selection-readback-default","sse-session-events",
       "terminal-history","terminal-interactions-and-lineage","terminal-no-deferred-dispatch",
       "managed-config-no-external-effects","exclusive-runtime-dispatch",
       "permission-once-reject","form-native-answer","selection-native-readback","selection-no-dispatch",
       "child-permission-boundary","child-budget-enforced","child-terminal-lineage",
       "native-text-file-uri","native-attachment-readonly":
  default: return none,false,agentengine.ErrScope
  }
  if passed[check] { return none,false,agentengine.ErrScope }
  passed[check]=true
 }
 for _,required:=range []string{"private-runtime-identity","session-location","fresh-prompt-queue",
  "message-inbox-correlation","snapshot-pagination","interrupt","selection-readback-default"} {
  if !passed[required] { return none,false,agentengine.ErrDisabled }
 }
 var doc struct {
  OpenAPI string `json:"openapi"`
  Paths map[string]map[string]json.RawMessage `json:"paths"`
 }
 if json.Unmarshal(schema,&doc)!=nil || !strings.HasPrefix(doc.OpenAPI,"3.") || len(doc.Paths)==0 {
  return none,false,agentengine.ErrScope
 }
 routes:=map[string]map[string]json.RawMessage{}
 for path,methods:=range doc.Paths {
  key:=dialectRoute(path)
  if _,exists:=routes[key];exists { return none,false,agentengine.ErrScope }
  routes[key]=methods
 }
 has:=func(path,method string)bool {
  raw:=routes[path][method]
  var operation map[string]json.RawMessage
  return len(raw)>0 && json.Unmarshal(raw,&operation)==nil && len(operation)>0
 }
 required:=[][2]string{
  {"/api/info","get"},{"/api/session","post"},{"/api/session/{}","get"},
  {"/api/session/active","get"},{"/api/session/{}/message","get"},
  {"/api/session/{}/message/{}","get"},{"/api/session/{}/inbox","get"},
  {"/api/session/{}/prompt","post"},{"/api/session/{}/interrupt","post"},
 }
 for _,route:=range required { if !has(route[0],route[1]) { return none,false,agentengine.ErrDisabled } }
 if passed["sse-session-events"] && !has("/api/event","get") { return none,false,agentengine.ErrDisabled }
 return v2.SessionLocation{ProjectID:evidence.NativeProjectID,Directory:evidence.WorkspaceRoot},passed["sse-session-events"],nil
}

func(d *pinnedExternalDialect) load()(v2.SessionLocation,bool,error){
 var none v2.SessionLocation
 if d==nil || d.profile.scope(d.profilePin).Validate()!=nil { return none,false,agentengine.ErrScope }
 p:=d.profile
 if localStartupOverlap(p.DialectSchemaPath,p.WorkspaceRoot)||localStartupOverlap(p.DialectReportPath,p.WorkspaceRoot) {
  return none,false,agentengine.ErrScope
 }
 schema,e:=readPinnedDialectArtifact(p.DialectSchemaPath,p.DialectSchemaSHA256,8<<20)
 if e!=nil { return none,false,e }
 report,e:=readPinnedDialectArtifact(p.DialectReportPath,p.DialectReportSHA256,64<<10)
 if e!=nil { return none,false,e }
 return validatePinnedDialect(p,schema,report)
}

func openPinnedExternalDialect(p LocalExternalProfile,pin string)(*pinnedExternalDialect,error){
 d:=&pinnedExternalDialect{profile:p,profilePin:pin}
 if _,_,e:=d.load();e!=nil{return nil,e}
 return d,nil
}

func(d *pinnedExternalDialect) Verify(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)(v2.SessionLocation,bool,error){
 var none v2.SessionLocation
 if d==nil || ctx==nil || ctx.Err()!=nil || s!=d.profile.scope(d.profilePin) || r.Client==nil {
  return none,false,agentengine.ErrScope
 }
 p:=d.profile
 key,e:=runtimehost.RuntimeKey(s)
 if e!=nil || r.Intent.Key!=key || r.Intent.RuntimeID!=p.RuntimeID ||
    r.Intent.Generation!=p.RuntimeGeneration || r.Intent.Version!=p.NativeVersion ||
    r.Intent.BinarySHA256!=p.BinarySHA256 || r.Process.Version!=p.NativeVersion ||
    r.Process.BinarySHA256!=p.BinarySHA256 {
  return none,false,agentengine.ErrScope
 }
 loc,stream,e:=d.load()
 if e!=nil{return none,false,e}
 // RuntimeGuard performs the actual live process/transport/policy checks.
 if e=r.Client.Probe(ctx);e!=nil{return none,false,e}
 return loc,stream,nil
}

// terminalEvidence requires additional real-host attestation. Core chat
// compatibility alone does not establish terminal semantics or that the
// managed config disables unaccounted external effects. The administrator
// must attest effective policy (including project overrides), no deferred
// tool or internal continuation after terminal, and exclusive API dispatch.
func validateTerminalEvidence(p LocalExternalProfile,schema,report []byte)error{
 if _,_,e:=validatePinnedDialect(p,schema,report);e!=nil{return e}
 var evidence externalDialectReport
 if json.Unmarshal(report,&evidence)!=nil{return agentengine.ErrScope}
 checks:=map[string]bool{};for _,v:=range evidence.Passed{checks[v]=true}
 for _,v:=range []string{"terminal-history","terminal-interactions-and-lineage","terminal-no-deferred-dispatch","managed-config-no-external-effects","exclusive-runtime-dispatch"}{
  if !checks[v]{return agentengine.ErrDisabled}
 }
 var doc struct{Paths map[string]map[string]json.RawMessage}
 if json.Unmarshal(schema,&doc)!=nil{return agentengine.ErrScope}
 routes:=map[string]map[string]json.RawMessage{}
 for path,methods:=range doc.Paths{routes[dialectRoute(path)]=methods}
 for _,path:=range []string{"/api/session","/api/session/{}/permission","/api/session/{}/form"}{
  var op map[string]json.RawMessage
  if json.Unmarshal(routes[path]["get"],&op)!=nil||len(op)==0{return agentengine.ErrDisabled}
 }
 return nil
}
func(d *pinnedExternalDialect) terminalEvidence()error{
 if _,_,e:=d.load();e!=nil{return e}
 p:=d.profile
 schema,e:=readPinnedDialectArtifact(p.DialectSchemaPath,p.DialectSchemaSHA256,8<<20);if e!=nil{return e}
 report,e:=readPinnedDialectArtifact(p.DialectReportPath,p.DialectReportSHA256,64<<10);if e!=nil{return e}
 return validateTerminalEvidence(p,schema,report)
}

func validateLocalControlEvidence(p LocalExternalProfile,schema,report []byte,capability string)error{
 if e:=validateTerminalEvidence(p,schema,report);e!=nil{return e}
 var evidence externalDialectReport
 if json.Unmarshal(report,&evidence)!=nil{return agentengine.ErrScope}
 checks:=map[string]bool{};for _,v:=range evidence.Passed{checks[v]=true}
 var required []string;var routes [][2]string
 switch capability{
 case "permission":
  required=[]string{"permission-once-reject"};routes=[][2]string{{"/api/session/{}/permission/{}/reply","post"}}
 case "form":
  required=[]string{"form-native-answer"};routes=[][2]string{{"/api/session/{}/form/{}/reply","post"}}
 case "selection":
  required=[]string{"selection-native-readback","selection-no-dispatch"};routes=[][2]string{{"/api/session/{}/model","post"},{"/api/session/{}/agent","post"}}
 case "children":
  if p.ChildActiveLimit<1||p.ChildActiveLimit>16||evidence.ChildActiveLimit!=p.ChildActiveLimit{return agentengine.ErrScope}
  required=[]string{"child-permission-boundary","child-budget-enforced","child-terminal-lineage"};routes=[][2]string{{"/api/session","get"}}
 case "attachments":
  required=[]string{"native-text-file-uri","native-attachment-readonly"};routes=[][2]string{{"/api/session/{}/prompt","post"}}
 default:return agentengine.ErrUnsupported
 }
 for _,v:=range required{if !checks[v]{return agentengine.ErrDisabled}}
 var doc struct{Paths map[string]map[string]json.RawMessage}
 if json.Unmarshal(schema,&doc)!=nil{return agentengine.ErrScope}
 normalized:=map[string]map[string]json.RawMessage{};for path,methods:=range doc.Paths{normalized[dialectRoute(path)]=methods}
 for _,route:=range routes{var op map[string]json.RawMessage;if json.Unmarshal(normalized[route[0]][route[1]],&op)!=nil||len(op)==0{return agentengine.ErrDisabled}}
 return nil
}
func(d *pinnedExternalDialect) controlEvidence(capability string)error{
 if d==nil{return agentengine.ErrDisabled};p:=d.profile
 if _,_,e:=d.load();e!=nil{return e}
 schema,e:=readPinnedDialectArtifact(p.DialectSchemaPath,p.DialectSchemaSHA256,8<<20);if e!=nil{return e}
 report,e:=readPinnedDialectArtifact(p.DialectReportPath,p.DialectReportSHA256,64<<10);if e!=nil{return e}
 return validateLocalControlEvidence(p,schema,report,capability)
}
