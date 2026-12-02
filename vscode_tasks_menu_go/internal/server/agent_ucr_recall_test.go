package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestParseCompactRecall(t *testing.T) {
	req, isRecall, err := agentParseCompactRecall(`{"c":"recall C1 src/a.go 2:4"}`)
	if err != nil || !isRecall || req.Collection != "C1" || req.Path != "src/a.go" || req.Start != 2 || req.End != 4 {
		t.Fatalf("request=%+v recall=%v err=%v", req, isRecall, err)
	}
	if _, isRecall, err := agentParseCompactRecall(`{"c":"recall C1 src/a.go 1:900"}`); !isRecall || err == nil {
		t.Fatal("oversized recall interval accepted")
	}
	snapshot, isRecall, err := agentParseCompactRecall(`{"c":"recall F7 1:12"}`)
	if err != nil || !isRecall || snapshot.RefKind != byte(uce.RefFile) || snapshot.Start != 1 || snapshot.End != 12 {
		t.Fatalf("snapshot recall request=%+v recall=%v err=%v", snapshot, isRecall, err)
	}
}

func TestAgentUCRRecallByScopedCollectionHandle(t *testing.T) {
	root := t.TempDir()
	identity := patchtool.ProjectIdentity{Key: "K", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	scope := ucm.Scope{Owner: "local", Workspace: root, SessionID: "session", ProjectKey: identity.Key, ProjectID: identity.ID}
	content := []byte("first\nsecond\nthird\n")
	digest := sha256.Sum256(content)
	collectionID := "native-collect-17"
	evidence := ucm.Evidence{
		CollectionID: collectionID, ReceiptID: hex.EncodeToString(digest[:]), Status: "PASS",
		ProjectKey: identity.Key, ProjectID: identity.ID,
		Files:   []ucm.EvidenceFile{{Path: "src/a.go", SHA256: hex.EncodeToString(digest[:]), Size: int64(len(content)), SourceAction: 1}},
		Actions: []ucm.EvidenceAction{{Index: 1, Type: "command", ArchivePath: "reports/001_command.md"}},
	}
	store, err := ucm.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := store.Publish(scope, evidence)
	if err != nil {
		t.Fatal(err)
	}
	var collection string
	var logRef string
	for _, handle := range handles {
		if handle.Kind == ucm.RefCollection {
			collection = handle.Ref
		}
		if handle.Kind == ucm.RefLog {
			logRef = handle.Ref
		}
	}
	archive := filepath.Join(root, "artifacts", "patch_tool_code_collections", "CODE_COLLECTION_RESULT_fixture.zip")
	if err := os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	manifest, _ := json.Marshal(map[string]any{
		"request_id": collectionID, "collection_status": "PASS", "project_identity": identity,
		"files":   []map[string]any{{"path": "src/a.go", "archive_path": "sources/a.go", "sha256": hex.EncodeToString(digest[:])}},
		"reports": []map[string]any{{"action": 1, "type": "command", "archive_path": "reports/001_command.md", "truncated": false}},
	})
	mf, _ := zw.Create("COLLECTION_MANIFEST.json")
	_, _ = mf.Write(manifest)
	file, _ := zw.Create("sources/a.go")
	_, _ = file.Write(content)
	report, _ := zw.Create("reports/001_command.md")
	_, _ = report.Write([]byte("command output first\ncommand output second\n"))
	_ = zw.Close()
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	got, partial, err := agentUCRRecallByHandle(root, identity, scope, agentUCRRecallRequest{Collection: collection, Path: "src/a.go", Start: 2, End: 2})
	if err != nil || partial || got != "second" {
		t.Fatalf("recall=%q partial=%v err=%v", got, partial, err)
	}
	logRequest, isRecall, err := agentParseCompactRecall(`{"c":"recall ` + logRef + ` 2:2"}`)
	if err != nil || !isRecall || logRequest.RefKind != ucm.RefLog {
		t.Fatalf("log recall parse=%+v err=%v", logRequest, err)
	}
	logText, logPartial, err := agentUCRRecallByHandle(root, identity, scope, logRequest)
	if err != nil || !logPartial || logText != "command output second" {
		t.Fatalf("log recall=%q partial=%v err=%v", logText, logPartial, err)
	}
	otherScope := scope
	otherScope.SessionID = "other-session"
	if _, _, err := agentUCRRecallByHandle(root, identity, otherScope, agentUCRRecallRequest{Collection: collection, Path: "src/a.go", Start: 1, End: 1}); err == nil {
		t.Fatal("cross-session collection recall accepted")
	}
}

func TestAgentUCRRecallUCERequiresHistoricalCoverage(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	s, sessionID := newAgentConversationFixture(t, "stateless")
	reg, scope, err := s.agentUCERegistry("local", sessionID)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("one\ntwo\nthree\n")
	ref, err := reg.Register(scope, uce.RefFile, "src/a.go", content, uce.Coverage{ProofVersion: 1, Full: true, Digest: uce.DigestString(string(content))}, "native_collect", "receipt", false)
	if err != nil {
		t.Fatal(err)
	}
	binding := uce.ObservationBinding{ObservationSHA256: uce.DigestString("observation"), CatalogSHA256: uce.DigestString(ref.String())}
	if err = reg.BindNativeObservation(scope, "receipt", []uce.Ref{ref}, binding); err != nil {
		t.Fatal(err)
	}
	if _, err = reg.ConfirmHistoricalDelivery(scope, []uce.DeliveryEvidence{{ObservationBinding: binding, RunID: "receipt", Attempt: 1, PayloadSHA256: uce.DigestString("wire"), At: time.Now().UTC()}}); err != nil {
		t.Fatal(err)
	}
	out, partial, err := s.agentUCRRecallUCE("local", sessionID, agentUCRRecallRequest{Ref: ref.String(), RefKind: byte(uce.RefFile), Start: 2, End: 2})
	if err != nil || partial || out != "two" {
		t.Fatalf("recall=%q partial=%v err=%v", out, partial, err)
	}
	if _, _, err = s.agentUCRRecallUCE("foreign", sessionID, agentUCRRecallRequest{Ref: ref.String(), RefKind: byte(uce.RefFile), Start: 2, End: 2}); err == nil {
		t.Fatal("cross-owner F recall accepted")
	}
}

func TestParseJournalRecallByteRange(t *testing.T){
 hash:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 r,ok,e:=agentParseCompactRecall(`{"c":"recall J`+hash+` 1:16384"}`)
 if !ok||e!=nil||r.RefKind!=agentJournalRecallKind||r.Ref!=hash||r.End!=16384{t.Fatal("journal recall parse",r,e)}
 for _,raw:=range []string{`{"c":"recall J`+hash+` 1:16385"}`,`{"c":"recall Jbad 1:2"}`,`{"c":"recall J`+hash+` path 1:2"}`,`{"c":"recall J`+hash+` 1:2","limits":{}}`}{
  if _,ok,e:=agentParseCompactRecall(raw);!ok||e==nil{t.Fatal("invalid journal recall admitted",raw)}
 }
}

func TestParseLocalEvidencePin(t *testing.T){
 hash:=strings.Repeat("a",64)
 for _,op:=range []string{"pin","unpin","pins"}{
  cmd:=op;if op!="pins"{cmd+=" J"+hash}
  got,ok,e:=agentParseCompactRecall(`{"c":"`+cmd+`"}`)
  if !ok||e!=nil||got.Operation!=op||got.RefKind!=agentJournalRecallKind{t.Fatal("pin parse",got,e)}
 }
 for _,cmd:=range []string{"pin /tmp/a","unpin Jbad","pins extra","pin J"+hash+" 1:2"}{
  if _,ok,e:=agentParseCompactRecall(`{"c":"`+cmd+`"}`);!ok||e==nil{t.Fatal("invalid pin accepted",cmd)}
 }
}

func TestAgentRecallQuotedPathAndRepair(t *testing.T){
 for _,path:=range []string{"src/a b.go","src/a  b.go","src/日本 語.go"}{
  quoted,_:=json.Marshal(path)
  args,_:=json.Marshal(map[string]string{"c":"recall C1 "+string(quoted)+" 2:4"})
  req,ok,err:=agentParseCompactRecall(string(args))
  if err!=nil||!ok||req.Path!=path{t.Fatalf("quoted path mismatch: %+v %v",req,err)}
 }
 for _,p:=range []string{`"../secret a"`,`"/secret a"`,`"a\\b"`,`a b`}{
  args,_:=json.Marshal(map[string]string{"c":"recall C1 "+p+" 2:4"})
  if _,ok,err:=agentParseCompactRecall(string(args));!ok||err==nil{t.Fatal("invalid path accepted",p)}
 }
}
