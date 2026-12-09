package server

import (
 "archive/zip"
 "bytes"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/config"
)

func TestSharedAgentRuntimeArtifactsExcludedFromGenericFiles(t *testing.T){
 root:=t.TempDir()
 private:=[]string{"uce/registry.json","uce/artifacts/ab/snapshot","ucm/registry.json","patchs/approved.zip","patchs/patched/completed.zip","artifacts/patch_tool/history/report.json","artifacts/patch_tool_code_collections/result.txt"}
 ordinary:=[]string{"src/uce/main.go","artifacts/build/output.txt","src/main.go"}
 for _,rel:=range append(append([]string{},private...),ordinary...){
  p:=filepath.Join(root,filepath.FromSlash(rel))
  if err:=os.MkdirAll(filepath.Dir(p),0700);err!=nil{t.Fatal(err)}
  if err:=os.WriteFile(p,[]byte(rel),0600);err!=nil{t.Fatal(err)}
 }
 cfg:=config.Default();cfg.SharedServerEnabled=true
 s:=&Server{Config:cfg,Workspace:root}
 for _,rel:=range private{
  if !isTaskDeckManagedProjectPath(rel){t.Fatalf("unprotected runtime path %s",rel)}
  if _,err:=s.resolveProjectPath(rel,false,false);err==nil{t.Fatalf("project read admitted %s",rel)}
  if _,err:=s.resolveDownloadPath(rel);err==nil{t.Fatalf("download admitted %s",rel)}
  if _,_,_,err:=s.resolveHostWorkspaceEntry(rel);err==nil{t.Fatalf("host transfer admitted %s",rel)}
  if _,_,err:=s.resolveHostWorkspaceDestination(rel);err==nil{t.Fatalf("host overwrite admitted %s",rel)}
 }
 for _,rel:=range ordinary{
  if isTaskDeckManagedProjectPath(rel){t.Fatalf("ordinary source hidden %s",rel)}
  if _,err:=s.resolveProjectPath(rel,false,false);err!=nil{t.Fatal(err)}
 }
 alias:=filepath.Join(root,"download-alias.txt")
 if err:=os.Symlink(filepath.Join(root,"uce","registry.json"),alias);err==nil{
  if _,err=s.resolveDownloadPath(alias);err==nil{t.Fatal("private symlink download allowed")}
  if _,err=s.resolveProjectPath("download-alias.txt",false,false);err==nil{t.Fatal("private symlink read allowed")}
 }
 checkArchive:=func(rel string){
  t.Helper()
  body,_:=json.Marshal(map[string]any{"paths":[]string{rel}})
  req:=httptest.NewRequest(http.MethodPost,"/api/project/archive/download",bytes.NewReader(body))
  req.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();s.projectArchiveDownload(w,req)
  if w.Code!=200{t.Fatalf("archive status %d: %s",w.Code,w.Body.String())}
  data:=w.Body.Bytes()
  z,err:=zip.NewReader(bytes.NewReader(data),int64(len(data)));if err!=nil{t.Fatal(err)}
  ordinaryFound:=false
  for _,f:=range z.File{
   if strings.Contains(f.Name,"patch_tool"){t.Fatalf("archive leaked %s",f.Name)}
   if strings.HasSuffix(f.Name,"build/output.txt"){ordinaryFound=true}
  }
  if !ordinaryFound{t.Fatal("ordinary build artifact missing")}
 }
 checkArchive("artifacts")
 if err:=os.Symlink(filepath.Join(root,"artifacts"),filepath.Join(root,"artifact-alias"));err==nil{
  checkArchive("artifact-alias")
 }
 cfg.SharedServerEnabled=false;s.Config=cfg
 for _,rel:=range private{
  if _,err:=s.resolveDownloadPath(rel);err!=nil{t.Fatalf("local download regressed: %s: %v",rel,err)}
 }
}
