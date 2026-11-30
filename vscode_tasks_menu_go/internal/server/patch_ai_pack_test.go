package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestPatchAIPackEndpointBuildsAndThenReusesCache(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	runtimeRoot := filepath.Join(root, "patchtool")
	docsRoot := filepath.Join(runtimeRoot, "_patch_lib", "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(runtimeRoot, "python_patch_entry.py")
	if err := os.WriteFile(entry, []byte("# test\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	required, rootDocs := patchtool.AIPackAuthoritativeDocNames()
	for _, name := range required {
		if err := os.WriteFile(filepath.Join(docsRoot, name), []byte("current "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range rootDocs {
		if err := os.WriteFile(filepath.Join(runtimeRoot, name), []byte("current "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wantDocs := len(required) + len(rootDocs)
	prompts, err := json.MarshalIndent(map[string]any{
		"version": 1,
		"vi": "Read current docs before work.",
		"en": "Read current docs before work.",
		"ru": "Read current docs before work.",
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	prompts = append(prompts, '\n')
	if err := os.WriteFile(filepath.Join(runtimeRoot, "_patch_lib", "docs", "AI_STANDARD_PROMPTS.json"), prompts, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)

	s := &Server{Workspace: workspace}
	call := func() patchtool.AIPackResult {
		req := httptest.NewRequest(http.MethodPost, "/api/patch/ai-pack", nil)
		res := httptest.NewRecorder()
		s.patchAIPack(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
		}
		var got patchtool.AIPackResult
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	first := call()
	if first.Cached || !strings.Contains(first.Prompt, "Read current docs before work.") || first.ProjectIdentity.ID == "" || !strings.Contains(first.Prompt, first.ProjectIdentity.ID) || first.DocCount != wantDocs || first.TextPath == "" || !strings.Contains(first.TextContent, "BEGIN DOCUMENT: AI_USAGE_CONTRACT.md") || !strings.Contains(first.TextContent, first.ProjectIdentity.ID) || !strings.Contains(first.ProviderTextContent, "DATABASE_SELECT_ACTIVE_BUILDER.md") {
		t.Fatalf("unexpected first AI Pack response: %+v", first)
	}
	dbDoc, err := patchtool.ReadAIDoc(workspace, entry, "DATABASE_SELECT_ACTIVE_BUILDER.md", 1)
	if err != nil || dbDoc.Status != "delivered_part" || !strings.Contains(dbDoc.Content, "current DATABASE_SELECT_ACTIVE_BUILDER.md") {
		t.Fatalf("on-demand database_select doc: %+v %v", dbDoc, err)
	}
	txt, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(first.TextPath)))
    if err != nil || string(txt) != first.TextContent {
        t.Fatalf("server did not publish full TXT AI Pack: %v",err)
    }
    second := call()
	if !second.Cached || second.Fingerprint != first.Fingerprint || second.Path != first.Path {
		t.Fatalf("second AI Pack request should reuse cache: first=%+v second=%+v", first, second)
	}
}

func TestPatchAIPackEndpointIsPostOnly(t *testing.T) {
	s := &Server{Workspace: t.TempDir()}
	req := httptest.NewRequest(http.MethodGet, "/api/patch/ai-pack", nil)
	res := httptest.NewRecorder()
	s.patchAIPack(res, req)
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d want %d", res.Code, http.StatusMethodNotAllowed)
	}
}


func TestPatchAIPackRouteIsRegistered(t *testing.T) {
	raw, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `mux.HandleFunc("/api/patch/ai-pack", s.patchAIPack)`) {
		t.Fatal("Patch AI Pack API route is not registered")
	}
}


func TestPatchProjectIdentityEndpointIsPostOnlyAndStable(t *testing.T) {
    s:=&Server{Workspace:t.TempDir()}
    get:=httptest.NewRecorder()
    s.patchProjectIdentity(get,httptest.NewRequest(http.MethodGet,"/api/patch/project-identity",nil))
    if get.Code!=http.StatusMethodNotAllowed {t.Fatalf("GET status=%d",get.Code)}
    var first patchtool.ProjectIdentity
    for i:=0;i<2;i++ {
        response:=httptest.NewRecorder()
        s.patchProjectIdentity(response,httptest.NewRequest(http.MethodPost,"/api/patch/project-identity",nil))
        if response.Code!=http.StatusOK {t.Fatalf("POST status=%d, body=%s",response.Code,response.Body.String())}
        var actual patchtool.ProjectIdentity
        if err:=json.Unmarshal(response.Body.Bytes(),&actual);err!=nil {t.Fatal(err)}
        if actual.Key==""||actual.ID=="" {t.Fatalf("empty identity: %+v",actual)}
        if i==0 {first=actual} else if first!=actual {t.Fatalf("unstable identity: %+v %+v",first,actual)}
    }
}


func TestPatchProjectRulesEndpointPersistsPerWorkspace(t *testing.T) {
    s:=&Server{Workspace:t.TempDir()}
    get:=func() patchtool.AIPackProjectRules {
        req:=httptest.NewRequest(http.MethodGet,"/api/patch/project-rules",nil)
        res:=httptest.NewRecorder()
        s.patchProjectRules(res,req)
        if res.Code!=http.StatusOK {t.Fatalf("GET project rules status=%d body=%s",res.Code,res.Body.String())}
        var data patchtool.AIPackProjectRules
        if err:=json.Unmarshal(res.Body.Bytes(),&data);err!=nil{t.Fatal(err)}
        return data
    }
    before:=get()
    if before.ProjectIdentity.ID==""||before.Rules!="" {t.Fatalf("unexpected initial rules: %+v",before)}
    req:=httptest.NewRequest(http.MethodPut,"/api/patch/project-rules",strings.NewReader(`{"rules":"Use PHP 5.5 only"}`))
    req.Header.Set("Content-Type","application/json")
    res:=httptest.NewRecorder()
    s.patchProjectRules(res,req)
    if res.Code!=http.StatusOK {t.Fatalf("PUT project rules status=%d body=%s",res.Code,res.Body.String())}
    after:=get()
    if after.ProjectIdentity!=before.ProjectIdentity||after.Rules!="Use PHP 5.5 only"{
        t.Fatalf("rules were not saved per-project: before=%+v after=%+v",before,after)
    }
    bad:=httptest.NewRequest(http.MethodPut,"/api/patch/project-rules",strings.NewReader(`{"rules":42}`))
    bad.Header.Set("Content-Type","application/json")
    result:=httptest.NewRecorder()
    s.patchProjectRules(result,bad)
    if result.Code!=http.StatusBadRequest {t.Fatalf("invalid rules accepted: %d",result.Code)}
    if get().Rules!=after.Rules {t.Fatal("invalid PUT overwrote stored project rules")}
}
