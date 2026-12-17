package agentengine

import (
 "encoding/hex"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "sort"
 "strings"
)

const maxCatalogFiles=10000

// CatalogItem is minimal routing metadata; no native session, runtime ID,
// credentials, project path or canonical agent history is returned.
type CatalogItem struct {
 ConversationID string `json:"id"`
 Engine EngineID `json:"engine"`
 Stale bool `json:"stale"`
}

// Catalog lists existing immutable bindings for the same tenant/workspace.
// An older policy or credential generation remains visible but unavailable,
// never silently creates a new session. The caller must authorize each item
// before exposing it. Storage corruption fails closed, not a partial listing.
func(s *BindingStore) Catalog(scope Scope)([]CatalogItem,error){
 if s==nil||scope.Validate()!=nil{return nil,ErrScope}
 dir,e:=os.Open(s.root);if e!=nil{return nil,e};defer dir.Close()
 info,e:=dir.Stat();if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return nil,ErrScope}
 entries,e:=dir.ReadDir(maxCatalogFiles+1);if e!=nil&&e!=io.EOF{return nil,e};if len(entries)>maxCatalogFiles{return nil,ErrConflict}
 out:=make([]CatalogItem,0)
 for _,entry:=range entries{
  name:=entry.Name();if strings.HasPrefix(name,".binding-"){continue}
  if len(name)!=69||!strings.HasSuffix(name,".json"){return nil,ErrScope}
  if _,e=hex.DecodeString(name[:64]);e!=nil{return nil,ErrScope}
  path:=filepath.Join(s.root,name);st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>64<<10{return nil,ErrScope}
  f,e:=os.Open(path);if e!=nil{return nil,e};opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){f.Close();return nil,ErrScope};raw,e:=io.ReadAll(io.LimitReader(f,(64<<10)+1));f.Close();if e!=nil||len(raw)>64<<10{return nil,ErrScope}
  var b Binding;if json.Unmarshal(raw,&b)!=nil||b.SchemaVersion!=1||b.ConversationID==""||b.Ref.ConversationID!=b.ConversationID||b.Ref.Engine==""||b.Ref.Engine==NativeEngine||b.Ref.Validate(b.Ref.Scope,b.Ref.Engine)!=nil||bindingKey(b.Ref.Scope,b.ConversationID)!=name{return nil,ErrScope}
  saved:=b.Ref.Scope
  if saved.ProjectID!=scope.ProjectID||saved.NativeUUID!=scope.NativeUUID||saved.OwnerID!=scope.OwnerID||saved.WorkspaceID!=scope.WorkspaceID||saved.WorkspaceRoot!=scope.WorkspaceRoot{continue}
  out=append(out,CatalogItem{ConversationID:b.ConversationID,Engine:b.Ref.Engine,Stale:saved!=scope})
 }
 sort.Slice(out,func(i,j int)bool{return out[i].ConversationID<out[j].ConversationID});return out,nil
}
