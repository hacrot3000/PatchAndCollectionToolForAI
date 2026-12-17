package agentengine

import("os";"testing")
func TestPreferencePersistsPerUserProjectWithoutChangingBinding(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};store,e:=OpenPreferences(root);if e!=nil{t.Fatal(e)};sc:=scope()
 if v,e:=store.Get(sc);e!=nil||v!=NativeEngine{t.Fatal(v,e)}
 if e=store.Set(sc,OpenCodeEngine);e!=nil{t.Fatal(e)}
 store,e=OpenPreferences(root);if e!=nil{t.Fatal(e)}
 sc.CredentialGeneration="new";sc.WorkspaceID="other";if v,e:=store.Get(sc);e!=nil||v!=OpenCodeEngine{t.Fatal(v,e)}
 other:=sc;other.OwnerID="other";if v,e:=store.Get(other);e!=nil||v!=NativeEngine{t.Fatal(v,e)}
 other=sc;other.ProjectID="other";if v,e:=store.Get(other);e!=nil||v!=NativeEngine{t.Fatal(v,e)}
 if e=store.Set(sc,"../invalid");e==nil{t.Fatal("invalid ID")}
 if e=store.Set(sc,NativeEngine);e!=nil{t.Fatal(e)};if v,e:=store.Get(sc);e!=nil||v!=NativeEngine{t.Fatal(v,e)}
}
