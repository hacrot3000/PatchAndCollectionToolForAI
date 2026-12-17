package agentengine

import (
 "os"
 "path/filepath"
 "testing"
)
func TestCatalogScopesAndStaleGeneration(t *testing.T){
 store,e:=NewBindingStore(filepath.Join(t.TempDir(),"bindings"));if e!=nil{t.Fatal(e)};sc:=scope()
 put:=func(s Scope,id string){t.Helper();if e:=store.Create(s,Binding{SchemaVersion:1,ConversationID:id,Ref:SessionRef{Engine:OpenCodeEngine,ExternalID:"native-"+id,RuntimeID:"runtime",RuntimeGeneration:1,Scope:s,ConversationID:id}});e!=nil{t.Fatal(e)}}
 put(sc,"a");put(sc,"b");other:=sc;other.OwnerID="other";put(other,"c");other=sc;other.WorkspaceID="other";put(other,"d");other=sc;other.ProjectID="other";put(other,"e")
 list,e:=store.Catalog(sc);if e!=nil||len(list)!=2||list[0].ConversationID!="a"||list[1].ConversationID!="b"||list[0].Stale{t.Fatal(list,e)}
 sc.CredentialGeneration="new";list,e=store.Catalog(sc);if e!=nil||len(list)!=2||!list[0].Stale||!list[1].Stale{t.Fatal(list,e)}
 if e=os.WriteFile(filepath.Join(store.root,"corrupt.json"),[]byte("{}"),0600);e!=nil{t.Fatal(e)}
 if _,e=store.Catalog(sc);e==nil{t.Fatal("corrupt catalog accepted")}
}
