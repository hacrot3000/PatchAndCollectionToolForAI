package runtimehost

import(
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func fixtureScope(work string)agentengine.Scope{return agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"o",WorkspaceID:"w",WorkspaceRoot:work,PolicyGeneration:"p1",CredentialGeneration:"c1"}}
func TestPrivateRuntimeLayoutAndGeneration(t *testing.T){
 parent:=t.TempDir();if err:=os.Chmod(parent,0700);err!=nil{t.Fatal(err)};work:=t.TempDir();scope:=fixtureScope(work)
 l,e:=PrepareLayout(parent,scope);if e!=nil{t.Fatal(e)}
 again,e:=PrepareLayout(parent,scope);if e!=nil||again!=l{t.Fatalf("layout not reusable: %+v %v",again,e)}
 scope.OwnerID="other";other,e:=PrepareLayout(parent,scope);if e!=nil||other.Root==l.Root{t.Fatal("tenant collision")}
 scope.CredentialGeneration="c2";newer,e:=PrepareLayout(parent,scope);if e!=nil||newer.Root==other.Root{t.Fatal("generation collision")}
 t.Setenv("OPENAI_API_KEY","sentinel")
 env,e:=l.Environment("/usr/bin:/bin");if e!=nil||strings.Contains(strings.Join(env,"\n"),"sentinel"){t.Fatal("environment inherited")}
 if _,e=l.Environment("/usr/bin:.");e==nil{t.Fatal("relative PATH accepted")}
 if _,e=PrepareLayout(work,fixtureScope(work));e==nil{t.Fatal("workspace accepted as storage")}
}
func TestRuntimeLayoutRejectsSymlinksAndExecutableMismatch(t *testing.T){
 parent:=t.TempDir();if err:=os.Chmod(parent,0700);err!=nil{t.Fatal(err)};scope:=fixtureScope(t.TempDir());key,e:=RuntimeKey(scope);if e!=nil{t.Fatal(e)}
 if e=os.Symlink(t.TempDir(),filepath.Join(parent,key));e!=nil{t.Fatal(e)}
 if _,e=PrepareLayout(parent,scope);e==nil{t.Fatal("symlink accepted")}
 bin:=filepath.Join(t.TempDir(),"opencode");if e=os.WriteFile(bin,[]byte("fixture"),0700);e!=nil{t.Fatal(e)}
 digest,e:=VerifyExecutable(bin,"");if e!=nil||len(digest)!=64{t.Fatalf("digest %s %v",digest,e)}
 if _,e=VerifyExecutable(bin,digest);e!=nil{t.Fatal(e)}
 if _,e=VerifyExecutable(bin,strings.Repeat("0",64));e==nil{t.Fatal("wrong pin accepted")}
 if e=os.Chmod(bin,0777);e!=nil{t.Fatal(e)}
 if _,e=VerifyExecutable(bin,"");e==nil{t.Fatal("untrusted executable accepted")}
}
