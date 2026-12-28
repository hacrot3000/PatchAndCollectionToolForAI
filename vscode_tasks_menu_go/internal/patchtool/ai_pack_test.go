package patchtool

import (
	"io"
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAIPackFixture(t *testing.T, root, prompt string) string {
	t.Helper()
	entry := filepath.Join(root, "patchtool", "python_patch_entry.py")
	docsRoot := filepath.Join(root, "patchtool", "_patch_lib", "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, []byte("# test\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range aiPackRequiredDocs {
		if err := os.WriteFile(filepath.Join(docsRoot, name), []byte("fixture "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range aiPackRootDocs {
		if err := os.WriteFile(filepath.Join(root, "patchtool", name), []byte("fixture "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prompts := map[string]any{
		"version": 1,
		"vi": prompt,
		"en": "English prompt",
		"ru": "Russian prompt",
	}
	raw, err := json.MarshalIndent(prompts, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(filepath.Join(docsRoot, aiPackPromptDocName), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestBuildAIPackResolvesRootDocsFromWorkspaceWhenBundledRuntimeOmitsThem(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	bundle := filepath.Join(root, "patchtool")
	docsRoot := filepath.Join(bundle, "_patch_lib", "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(bundle, "python_patch_entry.py")
	if err := os.WriteFile(entry, []byte("# bundled\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range aiPackRequiredDocs {
		if err := os.WriteFile(filepath.Join(docsRoot, name), []byte("bundled "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prompts, err := json.MarshalIndent(map[string]any{"version": 1, "vi": "vi", "en": "en", "ru": "ru"}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsRoot, aiPackPromptDocName), append(prompts, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range aiPackRootDocs {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("workspace "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	got, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.TextContent, "workspace PYTHON_PATCH_TOOL_FEATURES_VI.md") {
		t.Fatalf("root doc not resolved from workspace: %+v", got)
	}
}

func TestBuildAIPackContainsAuthoritativeCatalogAndDatabaseDoc(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := writeAIPackFixture(t, root, "Prompt version 1")
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	got, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Catalog) != len(aiPackRequiredDocs)+len(aiPackRootDocs) {
		t.Fatalf("catalog len=%d want=%d", len(got.Catalog), len(aiPackRequiredDocs)+len(aiPackRootDocs))
	}
	if !strings.Contains(got.ProviderTextContent, "DATABASE_SELECT_ACTIVE_BUILDER.md") {
		t.Fatal("provider pack missing database_select catalog entry")
	}
	doc, err := ReadAIDoc(workspace, filepath.Join(root, "taskdeck"), "DATABASE_SELECT_ACTIVE_BUILDER.md", 1)
	if err != nil || doc.Status != "delivered_part" || !strings.Contains(doc.Content, "fixture DATABASE_SELECT_ACTIVE_BUILDER.md") {
		t.Fatalf("ReadAIDoc database_select: %+v %v", doc, err)
	}
}

func TestBuildAIPackContainsOnlyEssentialContractDocs(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := writeAIPackFixture(t, root, "Prompt version 1")
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)

	first, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	wantDocs := len(aiPackRequiredDocs) + len(aiPackRootDocs)
	if first.Cached || first.DocCount != wantDocs || !strings.Contains(first.Prompt, "Prompt version 1") || first.ProjectIdentity.ID == "" || !strings.Contains(first.Prompt, first.ProjectIdentity.ID) || first.Fingerprint == "" || !strings.Contains(first.ProviderTextContent, "DATABASE_SELECT_ACTIVE_BUILDER.md") {
		t.Fatalf("unexpected first AI Pack result: %+v", first)
	}
	if !strings.HasPrefix(first.Prompt, aiPackSourceMutationPolicy) || !strings.Contains(first.TextContent, aiPackSourceMutationPolicy) || !strings.Contains(first.ProviderTextContent, aiPackSourceMutationPolicy) {
		t.Fatal("current data-only output policy missing from old-runtime AI Pack fixture")
	}
	if !strings.Contains(first.Prompt, aiPackExternalFileDeliveryPolicy) || !strings.Contains(first.TextContent, aiPackExternalFileDeliveryPolicy) {
		t.Fatal("external exports must include the file-first policy even for older runtime prompts")
	}
	if strings.Contains(first.ProviderTextContent, aiPackExternalFileDeliveryPolicy) {
		t.Fatal("generated external-only file delivery policy leaked into native provider pack")
	}
	if first.Path != "artifacts/patch_tool/ai_pack/"+aiPackZipName {
		t.Fatalf("unexpected AI Pack path: %q", first.Path)
	}

	packPath := filepath.Join(workspace, filepath.FromSlash(first.Path))
	zr, err := zip.OpenReader(packPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	wantZip := len(aiPackRequiredDocs) + len(aiPackRootDocs) + 5
	if len(zr.File) != wantZip {
		t.Fatalf("AI Pack file count=%d want=%d", len(zr.File), wantZip)
	}
	names := map[string]bool{}
	for _, file := range zr.File {
		names[file.Name] = true
		if file.Name == "PROJECT_IDENTITY_INSTRUCTIONS.txt" {
			r, err := file.Open(); if err != nil { t.Fatal(err) }
			var b strings.Builder
			_, err = io.Copy(&b, r); r.Close()
			if err != nil || !strings.Contains(b.String(), aiPackSourceMutationPolicy) || !strings.Contains(b.String(), aiPackExternalFileDeliveryPolicy) { t.Fatal("ZIP missing current output or file-first policy", err) }
		}
	}
	for _, want := range aiPackRequiredDocs {
		if !names[want] {
			t.Fatalf("AI Pack missing essential document %q", want)
		}
	}
	for _, name := range []string{"PROJECT_IDENTITY.json", "PROJECT_IDENTITY_INSTRUCTIONS.txt", aiPackPromptDocName} {
		if !names[name] { t.Fatalf("AI Pack missing required identity evidence %q",name) }
	}
	if first.TextPath != "artifacts/patch_tool/ai_pack/"+aiPackTextName ||
        !strings.Contains(first.TextContent,"BEGIN DOCUMENT: AI_USAGE_CONTRACT.md") ||
        !strings.Contains(first.TextContent,first.ProjectIdentity.ID) {
        t.Fatalf("full text AI Pack is incomplete: %+v", first)
    }
    storedText, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(first.TextPath)))
    if err != nil || string(storedText) != first.TextContent {
        t.Fatalf("text companion missing or different from response: %v", err)
    }

	for _, forbidden := range []string{
		"PROMPT_VI.txt", "PROMPT_EN.txt", "PROMPT_RU.txt",
		"START_HERE.md", "MANIFEST.json",
	} {
		if names[forbidden] {
			t.Fatalf("AI Pack must not include non-essential file %q", forbidden)
		}
	}

	second, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if !second.Cached || second.Fingerprint != first.Fingerprint || second.GeneratedAt != first.GeneratedAt || !strings.Contains(second.Prompt, aiPackExternalFileDeliveryPolicy) {
        t.Fatalf("matching essential docs should reuse cache: first=%+v second=%+v", first, second)
    }
    // ZIP cache hit must also repair a missing text companion.
    if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(first.TextPath))); err != nil { t.Fatal(err) }
    repaired, err := BuildAIPack(workspace, filepath.Join(root,"taskdeck"))
    if err != nil || !repaired.Cached { t.Fatalf("repair missing text: %+v %v",repaired,err) }
    if got, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(first.TextPath))); err != nil || string(got)!=first.TextContent {
        t.Fatalf("text regeneration failed: %v",err)
    }
}

func TestBuildAIPackRebuildsOnlyWhenPackagedDocsChange(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := writeAIPackFixture(t, root, "Prompt version 1")
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	docsRoot := filepath.Join(root, "patchtool", "_patch_lib", "docs")

	first, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsRoot, "AI_USAGE_CONTRACT.md"), []byte("contract-v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if second.Cached || second.Fingerprint == first.Fingerprint {
		t.Fatalf("changed packaged docs must rebuild AI Pack: first=%+v second=%+v", first, second)
	}

	if err := os.WriteFile(filepath.Join(docsRoot, "CAPABILITY_LEDGER.md"), []byte("internal-only-v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	third, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if third.Cached || third.Fingerprint == second.Fingerprint {
		t.Fatalf("changed authoritative docs must rebuild AI Pack: second=%+v third=%+v", second, third)
	}

	promptPath := filepath.Join(docsRoot, aiPackPromptDocName)
	raw, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(raw), "Prompt version 1", "Prompt version 2", 1)
	if err := os.WriteFile(promptPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	fourth, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck"))
	if err != nil {
		t.Fatal(err)
	}
	if fourth.Cached || fourth.Fingerprint == third.Fingerprint || !strings.Contains(fourth.Prompt,"Prompt version 2") || !strings.Contains(fourth.TextContent,"Prompt version 2") || fourth.ProjectIdentity.ID != third.ProjectIdentity.ID {
        t.Fatalf("changed prompt must invalidate ZIP and TXT together: third=%+v fourth=%+v",third,fourth)
    }
}

func TestBuildAIPackRejectsMissingPromptOrEssentialDoc(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := writeAIPackFixture(t, root, "Prompt version 1")
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	docsRoot := filepath.Join(root, "patchtool", "_patch_lib", "docs")

	if err := os.Remove(filepath.Join(docsRoot, aiPackPromptDocName)); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck")); err == nil || !strings.Contains(err.Error(), "missing from the active Patch Tool docs") {
		t.Fatalf("missing standard prompt doc should fail closed, err=%v", err)
	}

	entry = writeAIPackFixture(t, root, "Prompt version 1")
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	if err := os.Remove(filepath.Join(docsRoot, aiPackRequiredDocs[0])); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAIPack(workspace, filepath.Join(root, "taskdeck")); err == nil || !strings.Contains(err.Error(), "required AI Pack document") {
		t.Fatalf("missing essential AI Pack doc should fail closed, err=%v", err)
	}
}


func TestAIPackRulesAreProjectSpecificAndInvalidateOnlyOwnCache(t *testing.T) {
    root:=t.TempDir()
    workspace:=filepath.Join(root,"my-project")
    if err:=os.MkdirAll(workspace,0o755);err!=nil{t.Fatal(err)}
    entry:=writeAIPackFixture(t,root,"Standard instructions")
    t.Setenv("TASKDECK_PATCH_RUNTIME",entry)
    initial,err:=BuildAIPack(workspace,filepath.Join(root,"taskdeck"))
    if err!=nil{t.Fatal(err)}
    if initial.ProjectIdentity.Key!="my-project" || initial.ProjectIdentity.ID=="" {
        t.Fatalf("first build must return identity, not only cache path: %+v",initial)
    }
    if initial.ProjectRules!="" {t.Fatalf("unexpected default project rules: %q",initial.ProjectRules)}
    rules:="Requires PHP 5.5. No PHP 7+ syntax; keep existing coding style."
    updated,err:=SaveAIPackProjectRules(workspace,rules)
    if err!=nil{t.Fatal(err)}
    if updated.ProjectIdentity!=initial.ProjectIdentity || updated.Rules!=rules {t.Fatalf("save response=%+v",updated)}
    disk,err:=os.ReadFile(filepath.Join(workspace,aiPackRulesName))
    if err!=nil{t.Fatal(err)}
    if !strings.Contains(string(disk),rules){t.Fatalf("project rules not persisted: %s",disk)}
    next,err:=BuildAIPack(workspace,filepath.Join(root,"taskdeck"))
    if err!=nil{t.Fatal(err)}
    if next.Cached || next.Fingerprint==initial.Fingerprint || next.ProjectRules!=rules ||
        !strings.Contains(next.Prompt,rules) || next.ProjectIdentity!=initial.ProjectIdentity {
        t.Fatalf("AI Pack missing rules / UUID / cache invalidation: %+v",next)
    }
    zr,err:=zip.OpenReader(filepath.Join(workspace,filepath.FromSlash(next.Path)))
    if err!=nil{t.Fatal(err)}
    names:=map[string]bool{}
    for _,file:=range zr.File{names[file.Name]=true}
    _=zr.Close()
    if !names["PROJECT_RULES.md"] || !names["PROJECT_IDENTITY.json"] {t.Fatalf("missing identity or rules in ZIP: %+v",names)}
    repeat,err:=BuildAIPack(workspace,filepath.Join(root,"taskdeck"))
    if err!=nil||!repeat.Cached||repeat.Fingerprint!=next.Fingerprint {t.Fatalf("unchanged rules should reuse cache: %+v %v",repeat,err)}
    other:=filepath.Join(root,"different")
    if err:=os.MkdirAll(other,0o755);err!=nil{t.Fatal(err)}
    otherPack,err:=BuildAIPack(other,filepath.Join(root,"taskdeck"))
    if err!=nil{t.Fatal(err)}
    if otherPack.ProjectRules!="" || otherPack.ProjectIdentity.ID==next.ProjectIdentity.ID || strings.Contains(otherPack.Prompt,rules){
        t.Fatalf("rules leaked between projects: %+v",otherPack)
    }
}

func TestAIPackRulesRejectMalformedAndForeignIdentity(t *testing.T){
    workspace:=t.TempDir()
    identity,err:=EnsureProjectIdentity(workspace)
    if err!=nil{t.Fatal(err)}
    configPath:=filepath.Join(workspace,aiPackRulesName)
    if err:=os.WriteFile(configPath,[]byte(`{"version":1,"project_identity":{"key":"foreign","id":"not-this-project"},"rules":"malicious"}`),0o600);err!=nil{t.Fatal(err)}
    if _,err:=ReadAIPackProjectRules(workspace);err==nil {t.Fatal("foreign project rules were accepted")}
    if _,err:=SaveAIPackProjectRules(workspace,"new rules");err==nil {t.Fatal("foreign project rules were overwritten")}
    raw,err:=os.ReadFile(configPath);if err!=nil{t.Fatal(err)}
    if !strings.Contains(string(raw),"foreign"){t.Fatal("foreign identity file was changed")}
    if err:=os.Remove(configPath);err!=nil{t.Fatal(err)}
    if _,err:=SaveAIPackProjectRules(workspace,"PHP 5.5 only");err!=nil{t.Fatal(err)}
    loaded,err:=ReadAIPackProjectRules(workspace)
    if err!=nil||loaded.ProjectIdentity!=identity||loaded.Rules!="PHP 5.5 only" {t.Fatalf("wrong saved project rules: %+v %v",loaded,err)}
    if _,err:=SaveAIPackProjectRules(workspace,strings.Repeat("x",maxProjectRulesBytes+1));err==nil{t.Fatal("oversized rules accepted")}
}

func TestExternalManualPasteGuideIsZIPOnly(t *testing.T) {
 root:=t.TempDir()
 workspace:=filepath.Join(root,"workspace")
 if err:=os.MkdirAll(workspace,0755);err!=nil{t.Fatal(err)}
 entry:=writeAIPackFixture(t,root,"fixture")
 t.Setenv("TASKDECK_PATCH_RUNTIME",entry)
 executable:=filepath.Join(root,"taskdeck")
 pack,err:=BuildAIPack(workspace,executable)
 if err!=nil{t.Fatal(err)}
 zipFile,err:=zip.OpenReader(filepath.Join(workspace,filepath.FromSlash(pack.Path)))
 if err!=nil{t.Fatal(err)}
 defer zipFile.Close()
 var guide string
 for _,f:=range zipFile.File {
  if f.Name!=manualPasteZIPDocName{continue}
  r,err:=f.Open();if err!=nil{t.Fatal(err)}
  b,err:=io.ReadAll(r);r.Close();if err!=nil{t.Fatal(err)}
  guide=string(b)
 }
 if !strings.Contains(guide,pack.ProjectIdentity.ID)||!strings.Contains(guide,"cmd execution=run")||!strings.Contains(guide,"Compact OPS")||!strings.Contains(guide,"legacy_strict")||!strings.Contains(guide,"real downloadable file")||!strings.Contains(guide,"downloadable .json file"){t.Fatal("ZIP guide incomplete")}
 for _,v:=range []string{pack.Prompt,pack.TextContent,pack.ProviderTextContent}{
  if strings.Contains(v,manualPasteZIPDocName)||strings.Contains(v,"# External AI — manual TaskDeck Paste"){t.Fatal("ZIP-only guidance leaked into text prompt")}
 }
 catalog,_:=json.Marshal(pack.Catalog)
 if strings.Contains(string(catalog),manualPasteZIPDocName){t.Fatal("ZIP-only guidance leaked into catalog")}
 doc,err:=ReadAIDoc(workspace,executable,manualPasteZIPDocName,1)
 if err==nil&&(doc.Status=="delivered_part"||strings.Contains(doc.Content,"# External AI — manual TaskDeck Paste")){t.Fatal("ZIP-only guide available via manifest")}
 cached,err:=BuildAIPack(workspace,executable)
 if err!=nil||!cached.Cached||cached.Fingerprint!=pack.Fingerprint{t.Fatal("ZIP guide invalidated stable cache",err)}
}
