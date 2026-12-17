//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "os"
 "path/filepath"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
func TestLocalExternalCatalogRequiresExplicitContextAndDisablesMedia(t *testing.T){
 p:=LocalExternalProfile{ProviderID:"p",DefaultModel:"m",ContextLimits:map[string]int{"m":1200}}
 v:=agentchat.ProviderConfig{ID:"p",APIType:"chat_completions",Models:[]agentchat.ModelConfig{{ID:"m",Name:"M",ToolCalling:true,Vision:true,MaxInputTokens:1000,MaxOutputTokens:200,ReasoningEfforts:[]string{"none","high"}},{ID:"other",MaxInputTokens:1000,MaxOutputTokens:100}}}
 m,e:=localManagedCatalog(p,v);if e!=nil||len(m.Models)!=1||m.Models[0].Images||!m.Models[0].Tools||m.Models[0].Context!=1200||len(m.Models[0].ReasoningEfforts)!=1{t.Fatal(m,e)}
 p.ContextLimits["m"]=999;if _,e=localManagedCatalog(p,v);e==nil{t.Fatal("invalid context budget")}
 p.ContextLimits=map[string]int{"unknown":1200};if _,e=localManagedCatalog(p,v);e==nil{t.Fatal("unknown model")}
 if e:=(&LocalExternalAuthority{}).Authorize(context.Background(),agentengine.Scope{},agentengine.ActionObserve,"engine");e==nil{t.Fatal("missing authority")}
}
func TestLocalExternalProfileRejectsUntrustedFile(t *testing.T){
 dir:=t.TempDir();path:=filepath.Join(dir,"profile.json");raw:=[]byte(`{"Version":1}`)
 if e:=os.WriteFile(path,raw,0666);e!=nil{t.Fatal(e)};if e:=os.Chmod(path,0666);e!=nil{t.Fatal(e)}
 if _,e:=readLocalExternalProfile(path,localProfileDigest(raw));e==nil{t.Fatal("untrusted profile")}
 link:=filepath.Join(dir,"link");if e:=os.Symlink(path,link);e!=nil{t.Fatal(e)}
 if _,e:=readLocalExternalProfile(link,localProfileDigest(raw));e==nil{t.Fatal("symlink profile")}
}
