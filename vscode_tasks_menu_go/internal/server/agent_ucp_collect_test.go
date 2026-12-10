package server

import (
	"encoding/json"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentExpandUCCCollectionArguments(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	raw := `{"c":"ls .\nread README.md\n"}`
	expanded, err := agentExpandCollectionToolArguments(raw)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(expanded), &root); err != nil {
		t.Fatal(err)
	}
	if _, ok := root["c"]; ok {
		t.Fatal("expanded payload still contains c")
	}
	actions, ok := root["actions"].([]any)
	if !ok || len(actions) != 2 {
		t.Fatalf("expected 2 actions: %#v", root["actions"])
	}
	first := actions[0].(map[string]any)
	if first["type"] != "ls" || first["path"] != "." {
		t.Fatalf("unexpected ls action: %#v", first)
	}
}

func TestAgentExpandUCCResolvesVerifiedDHandle(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	root := t.TempDir()
	identity := patchtool.ProjectIdentity{Key: "K", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	scope := agentUCMScope(root, identity, "local", "session-1", "")
	store, err := ucm.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := store.Publish(scope, ucm.Evidence{
		CollectionID: "col-1", ReceiptID: "receipt-1", Status: "PASS",
		Files: []ucm.EvidenceFile{{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", SourceAction: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var dRef string
	for _, h := range handles {
		if h.Kind == ucm.RefDirectory && h.Path == "src" {
			dRef = h.Ref
		}
	}
	if dRef == "" {
		t.Fatal("missing D handle")
	}
	raw, _ := json.Marshal(map[string]string{"c": "read " + dRef + "/a.go\n"})
	expanded, err := agentExpandCollectionToolArguments(string(raw), agentUCMPathResolver(root, scope))
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Actions []struct {
			Type string `json:"type"`
			Path string `json:"path"`
		} `json:"actions"`
	}
	if err := json.Unmarshal([]byte(expanded), &body); err != nil || len(body.Actions) != 1 {
		t.Fatalf("expanded=%s err=%v", expanded, err)
	}
	if body.Actions[0].Path != "src/a.go" {
		t.Fatalf("D handle not resolved: %+v", body.Actions[0])
	}
	if _, err := agentExpandCollectionToolArguments(`{"c":"db {\"profile\":\"p\",\"select\":[\"id\"],\"from\":\"t\",\"raw_sql\":\"SELECT 1\"}"}`); err == nil {
		t.Fatal("raw SQL AST accepted")
	}
}

func TestPriorityManifestCompactLimitsAndExplicitSyncBinding(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 identity:=patchtool.ProjectIdentity{Key:"K",ID:"4fb18d97-cbc2-433b-8234-538b32ed0189"}
 raw:=`{"c":"search large.c max=2 coverage must\nneedle","limits":{"max_search_file_bytes":200000000},"ai_context":{"request_full_sync":true}}`
 compiled,err:=agentNativeCollectionRequest(raw,identity,false)
 if err!=nil{t.Fatal(err)}
 if !agentCollectRequestFullSync(compiled){t.Fatal("explicit sync lost during UCC lowering")}
 var out struct{Limits map[string]int;Project patchtool.ProjectIdentity}
 if json.Unmarshal(compiled,&out)!=nil||out.Limits["max_search_file_bytes"]!=200000000||out.Project!=identity{t.Fatal("native bounds or identity lost")}
 for _,bad:=range []string{`{"c":"read a.go","agent_id":"other"}`,`{"c":"read a.go","ai_context":{"agent_id":"other"}}`,`{"c":"read a.go","ai_context":{"request_full_sync":null}}`,`{"c":"read a.go","limits":{"max_search_file_bytes":300000000}}`}{
  if _,err:=agentNativeCollectionRequest(bad,identity,false);err==nil{t.Fatalf("invalid compact envelope accepted: %s",bad)}
 }
}

func TestAgentNativeSSHCommandPreservesExactProfileAndArgv(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 identity:=patchtool.ProjectIdentity{Key:"K",ID:"4fb18d97-cbc2-433b-8234-538b32ed0189"}
 for _,program:=range []string{
  `ext {"type":"command","transport":"ssh","profile_name":"Saved SSH Profile","execution":"read","argv":["grep","-nF","--","needle","rpcfw/log/battle.log"]}`,
  `cmd transport=ssh profile_name=SavedProfile execution=read grep -nF -- needle rpcfw/log/battle.log`,
 }{
  raw,_:=json.Marshal(map[string]string{"c":program})
  compiled,err:=agentNativeCollectionRequest(string(raw),identity,false);if err!=nil{t.Fatal(err)}
  var out struct{Project patchtool.ProjectIdentity;Actions []struct{Transport string;ProfileName string `json:"profile_name"`;Execution string;Argv []string}}
  if json.Unmarshal(compiled,&out)!=nil||len(out.Actions)!=1||out.Project!=identity{t.Fatal("native identity or action lost")}
  a:=out.Actions[0];want:="SavedProfile";if program[0]=='e'{want="Saved SSH Profile"}
  if a.Transport!="ssh"||a.ProfileName!=want||a.Execution!="read"||len(a.Argv)!=5||a.Argv[4]!="rpcfw/log/battle.log"||agentCollectHasScript(compiled){t.Fatalf("SSH routing changed: %+v",a)}
 }
}

func TestAgentUCCDatabaseExactNumbersAcrossLowering(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 identity:=patchtool.ProjectIdentity{Key:"K",ID:"4fb18d97-cbc2-433b-8234-538b32ed0189"}
 program:=`db {"profile":"p","select":[{"expr":{"column":"h.id"}}],"from":{"table":"db.t","alias":"h"},"where":{"compare":{"left":{"column":"h.id"},"op":"=","right":{"value":9007199254740993}}}}`
 args,_:=json.Marshal(map[string]any{"c":program,"limits":map[string]int{"max_files":100}})
 compiled,err:=agentNativeCollectionRequest(string(args),identity,false,func(p string)(string,error){return p,nil})
 if err!=nil{t.Fatal(err)}
 var result struct{Actions []struct{Where struct{Compare struct{Right struct{Value json.Number}}}}}
 if err=json.Unmarshal(compiled,&result);err!=nil{t.Fatal(err)}
 if len(result.Actions)!=1||result.Actions[0].Where.Compare.Right.Value.String()!="9007199254740993"{t.Fatal(string(compiled))}
 for _,bad:=range []string{"graph null","graph {} {}"} {
  wire,_:=json.Marshal(map[string]string{"c":bad})
  if _,err=agentNativeCollectionRequest(string(wire),identity,false);err==nil{t.Fatal("accepted malformed graph",bad)}
 }
}

func TestAgentUCCRejectsAmbiguousEnvelopeBeforeDispatch(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 identity:=patchtool.ProjectIdentity{Key:"K",ID:"4fb18d97-cbc2-433b-8234-538b32ed0189"}
 for _,raw:=range []string{
  `{"c":"read a.go","c":"read b.go"}`,
  `{"c":"read a.go","limits":{"max_files":1,"max_files":2}}`,
  `{"c":"read a.go","ai_context":{"request_full_sync":false,"request_full_sync":true}}`,
  `{"actions":[{"type":"file","path":"a.go","path":"b.go"}]}`,
 }{if _,err:=agentNativeCollectionRequest(raw,identity,false);err==nil{t.Fatal("ambiguous collection accepted",raw)}}
 for _,raw:=range []string{`{"c":"recall F1 1:10","c":"recall F2 1:10"}`,`{"c":"pins","c":"pins"}`}{
  if _,recognized,err:=agentParseCompactRecall(raw);!recognized||err==nil{t.Fatal("ambiguous recall accepted",raw)}
 }
}
