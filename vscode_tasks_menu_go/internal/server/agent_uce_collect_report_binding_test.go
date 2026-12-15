package server

import (
 "archive/zip"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

func TestUCENativeCompanionVisibleBodyBinding(t *testing.T) {
	const member = "source/main.go"
	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	body := []byte("package main\n")
	for _, tc := range []struct {
		name, excerpt, member string
		body                 []byte
		want                 bool
	}{
		{"exact compact body", "@source/main.go\npackage main\n", member, body, true},
		{"truncated compact body", "@source/main.go\npackage\n", member, body, false},
		{"changed compact body", "@source/main.go\npackage changed\n", member, body, false},
		{"wrong path", "@source/other.go\npackage main\n", member, body, false},
		{"marker embedded in body", "prefix @source/main.go\npackage main\n", member, body, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := uceNativeCompanionContains(tc.excerpt, tc.member, digest, tc.body); got != tc.want {
				t.Fatalf("visible evidence = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestUCECollectMatchSnapshotBinding(t *testing.T) {
	report := "Matches: 1\n\n=== MATCH DETAILS ===\n\n## a.go:2\n```text\n>     2: needle\n```\n"
	for _, tc := range []struct {
		name, snapshot string
		want bool
	}{
		{"last row", "other\nneedle\n", true},
		{"changed last row", "other\nchanged\n", false},
		{"unreported hit", "needle\nneedle\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spans, ok := verifyUCECollectMatches(report, "needle", false, map[string][]byte{"a.go": []byte(tc.snapshot)})
			if ok != tc.want { t.Fatalf("ok = %v; want %v", ok, tc.want) }
			if ok && (len(spans["a.go"]) != 1 || spans["a.go"][0].Start != 2) { t.Fatalf("wrong spans: %v", spans) }
		})
	}
}

func TestAgentUCEJavaConflictNativeProofRegistration(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 for _,tc:=range []struct{name string;missingSnapshot,changedReport,missingDelivery,literalMarkers bool;want string}{
  {name:"valid_range"},
  {name:"off_literal_markers",literalMarkers:true},
  {name:"off_literal_markers_wrong_snapshot",literalMarkers:true,changedReport:true,want:"REPORT_SNAPSHOT_ROWS_MISMATCH"},
  {name:"missing_snapshot",missingSnapshot:true,want:"SNAPSHOT_MISSING"},
  {name:"row_mismatch",changedReport:true,want:"REPORT_SNAPSHOT_ROWS_MISMATCH"},
  {name:"missing_delivery",missingDelivery:true,want:"REPORT_NOT_DELIVERED"},
 }{
  t.Run(tc.name,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
   const path="src/Example.java"
   // A form feed and Unicode line separator are part of the physical line;
   // LF/CRLF alone determine native UCE edit coordinates.
   source:="class Example {\r\n<<<<<<< HEAD\r\n  int x = 1;\f // \u2028 text\r\n=======\r\n  int x = 2;\r\n>>>>>>> develop\r\n}\r\n"
   row:="  int x = 1;\f // \u2028 text"
   if tc.literalMarkers{
    original:=row
    row+=` // "<REDACTED>" "[TRUNCATED]" "[REDACTED]"`
    source=strings.Replace(source,original,row,1)
   }
   if tc.changedReport{row="  int x = 7;"}
   body:="# range reader\n\nPath: `src/Example.java`\nTotal lines: 7\nSelected: 2-6\n\n```text\n2: <<<<<<< HEAD\n3: "+row+"\n4: =======\n5:   int x = 2;\n6: >>>>>>> develop\n```\n\n"
   proof:=nativeLineReadProof{Path:path,TotalLines:7,StartLine:2,EndLine:6,SourceRevisionSHA256:uce.DigestString(source),ReportSHA256:uce.DigestString(body)}
   if _,ok:=validateNativeLineReport([]byte(body),"range",proof,tc.literalMarkers);!ok{t.Fatal("fixture format rejected")}
   report:=map[string]any{"action":1,"type":"range","archive_path":"reports/001_range.md","truncated":false,"line_proof":proof}
   if tc.literalMarkers{report["source_masking"]="OFF"}
   if !tc.missingSnapshot{report["uce_snapshot"]=map[string]any{"archive_path":"uce_snapshots/001.raw","size":len(source),"sha256":uce.DigestString(source),"local_only":true}}
   manifest:=map[string]any{"format":"python-patch-tool-code-collection","format_version":3,"project_identity":identity,"collection_status":"PASS","action_count":1,"reports":[]any{report}}
   raw,_:=json.Marshal(manifest)
   const stem="CODE_COLLECTION_RESULT_java_conflict"
   dir:=filepath.Join(s.Workspace,"artifacts","patch_tool_code_collections")
   if err=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
   zipRel:="artifacts/patch_tool_code_collections/"+stem+".zip"
   txtRel:="artifacts/patch_tool_code_collections/"+stem+".txt"
   file,err:=os.Create(filepath.Join(s.Workspace,zipRel));if err!=nil{t.Fatal(err)}
   z:=zip.NewWriter(file)
   put:=func(name,value string){w,e:=z.Create(name);if e!=nil{t.Fatal(e)};if _,e=w.Write([]byte(value));e!=nil{t.Fatal(e)}}
   put("COLLECTION_MANIFEST.json",string(raw));put("reports/001_range.md",body)
   if !tc.missingSnapshot{put("uce_snapshots/001.raw",source)}
   if err=z.Close();err!=nil{t.Fatal(err)};if err=file.Close();err!=nil{t.Fatal(err)}
   visible:=body
   if tc.missingDelivery{visible=strings.Replace(body,"int x = 1","int x = 9",1)}
   companion:=fmt.Sprintf("[PTV CLEAR-TEXT ENTRY 00001]\nPath        : reports/001_range.md\nKind        : text\nSize        : %d bytes\nSHA-256     : %s\nEncoding    : utf-8; content copied verbatim\n%s\n[BEGIN TEXT CONTENT]\n%s\n[END TEXT CONTENT]\n",len(visible),uce.DigestString(visible),strings.Repeat("-",96),visible)
   if err=os.WriteFile(filepath.Join(s.Workspace,txtRel),[]byte(companion),0600);err!=nil{t.Fatal(err)}
   rc:=0
   obs:=agentNativeCollectionObservation(s.Workspace,identity,"native-session",session.ProtocolItemState{RunID:"fixture-run",Status:"PASS",RC:&rc},zipRel,txtRel,tc.literalMarkers)
   catalog,err:=s.agentProjectUCECollectRefs("local",id,identity,zipRel,obs)
   if tc.want!=""{
    if catalog!=""||err==nil||!strings.Contains(err.Error(),tc.want){t.Fatalf("expected %s; catalog=%q err=%v",tc.want,catalog,err)}
    feedback:=agentUCECollectWithoutCatalog(obs,err)
    compact,ok:=agentchat.CompactNativeCollectionObservation(feedback)
    if !ok||!strings.Contains(compact,tc.want){t.Fatalf("missing diagnostic in compact result: %s",compact)}
    return
   }
   if err!=nil||!strings.Contains(catalog,path+" seen=2:6"){t.Fatalf("valid conflict proof not registered: %s %v",catalog,err)}
   if strings.Contains(catalog,"full lines="){t.Fatal("partial range acquired full authority")}
  })
 }
}
