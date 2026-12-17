//go:build linux && (amd64 || arm64)

package server

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestPinnedExternalDialectEvidence(t *testing.T){
 paths:=map[string]map[string]any{}
 for _,r:=range [][2]string{
  {"/api/info","get"},{"/api/session","post"},{"/api/session/{sessionID}","get"},
  {"/api/session/active","get"},{"/api/session/{sessionID}/message","get"},
  {"/api/session/{sessionID}/message/{messageID}","get"},{"/api/session/{sessionID}/inbox","get"},
  {"/api/session/{sessionID}/prompt","post"},{"/api/session/{sessionID}/interrupt","post"},
  {"/api/event","get"},
 }{paths[r[0]]=map[string]any{r[1]:map[string]any{"responses":map[string]any{"200":map[string]any{"description":"fixture"}}}}}
 schema:=func()[]byte{raw,e:=json.Marshal(map[string]any{"openapi":"3.1.0","paths":paths});if e!=nil{t.Fatal(e)};return raw}
 p:=LocalExternalProfile{NativeVersion:"2.5.1",BinarySHA256:strings.Repeat("a",64),WorkspaceRoot:"/workspace"}
 report:=externalDialectReport{Version:1,NativeVersion:p.NativeVersion,BinarySHA256:p.BinarySHA256,WorkspaceRoot:p.WorkspaceRoot,NativeProjectID:"native-project",Passed:[]string{
 "private-runtime-identity","session-location","fresh-prompt-queue","message-inbox-correlation","snapshot-pagination","interrupt","selection-readback-default",
 }}
 encode:=func()([]byte,[]byte){s:=schema();p.DialectSchemaSHA256=localProfileDigest(s);report.SchemaSHA256=p.DialectSchemaSHA256;r,e:=json.Marshal(report);if e!=nil{t.Fatal(e)};p.DialectReportSHA256=localProfileDigest(r);return s,r}
 s,r:=encode();loc,stream,e:=validatePinnedDialect(p,s,r);if e!=nil||stream||loc.ProjectID!="native-project"||loc.Directory!="/workspace"{t.Fatal(loc,stream,e)}
 report.Passed=append(report.Passed,"sse-session-events");s,r=encode();if _,stream,e=validatePinnedDialect(p,s,r);e!=nil||!stream{t.Fatal(stream,e)}
 if _,_,e=validatePinnedDialect(p,append(append([]byte{},s...),' '),r);e==nil{t.Fatal("changed schema accepted")}
 report.NativeVersion="2.5.2";s,r=encode();if _,_,e=validatePinnedDialect(p,s,r);e==nil{t.Fatal("wrong native binary version accepted")}
 report.NativeVersion=p.NativeVersion;report.WorkspaceRoot="/other";s,r=encode();if _,_,e=validatePinnedDialect(p,s,r);e==nil{t.Fatal("wrong location accepted")}
 report.WorkspaceRoot=p.WorkspaceRoot
 delete(paths,"/api/event");s,r=encode();if _,_,e=validatePinnedDialect(p,s,r);e==nil{t.Fatal("claimed unsupported stream")}
 report.Passed=report.Passed[:len(report.Passed)-1];s,r=encode();if _,stream,e=validatePinnedDialect(p,s,r);e!=nil||stream{t.Fatal(stream,e)}
 delete(paths,"/api/session/{sessionID}/inbox");s,r=encode();if _,_,e=validatePinnedDialect(p,s,r);e==nil{t.Fatal("missing core route accepted")}
}
