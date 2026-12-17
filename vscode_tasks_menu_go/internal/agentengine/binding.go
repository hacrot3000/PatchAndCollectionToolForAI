package agentengine

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
)

// Binding stores only immutable routing metadata; not model context or credentials.
type Binding struct { SchemaVersion int `json:"schema_version"`; ConversationID string `json:"conversation_id"`; Ref SessionRef `json:"session_ref"` }
type BindingStore struct { root string }
func NewBindingStore(root string)(*BindingStore,error){
 if !filepath.IsAbs(root){return nil,ErrScope};if err:=os.MkdirAll(root,0700);err!=nil{return nil,err};st,err:=os.Lstat(root);if err!=nil{return nil,err};if !st.IsDir()||st.Mode().Perm()&0077!=0{return nil,ErrScope};return &BindingStore{root:root},nil
}
func bindingKey(s Scope,id string) string { // Stable across policy/credential revocation; never create a second binding implicitly.
 raw,_:=json.Marshal([]string{s.ProjectID,s.NativeUUID,s.OwnerID,id});hash:=sha256.Sum256(raw);return hex.EncodeToString(hash[:])+".json"
}
func (s *BindingStore) Get(scope Scope,id string)(Binding,error){
 var b Binding;if scope.Validate()!=nil||id==""{return b,ErrScope};p:=filepath.Join(s.root,bindingKey(scope,id));st,err:=os.Lstat(p);if err!=nil{return b,err};if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>64*1024{return b,ErrScope};raw,err:=os.ReadFile(p);if err!=nil{return b,err};if err=json.Unmarshal(raw,&b);err!=nil{return Binding{},err};if b.SchemaVersion!=1||b.ConversationID!=id||b.Ref.ConversationID!=id||b.Ref.Engine==NativeEngine||b.Ref.Engine==""||b.Ref.Validate(scope,b.Ref.Engine)!=nil{return Binding{},ErrScope};return b,nil
}
// Create is publish-once, including across processes. A retry of the same binding
// succeeds; a different engine/runtime/session cannot replace it. The root must
// be a trusted server-owned directory outside the agent workspace.
func (s *BindingStore) Create(scope Scope,b Binding) error {
 if b.SchemaVersion!=1||b.ConversationID==""||b.Ref.ConversationID!=b.ConversationID||b.Ref.Engine==NativeEngine||b.Ref.Engine==""||b.Ref.Validate(scope,b.Ref.Engine)!=nil{return ErrScope}
 raw,err:=json.Marshal(b);if err!=nil{return err};if len(raw)>64*1024{return ErrScope};f,err:=os.CreateTemp(s.root,".binding-");if err!=nil{return err};defer os.Remove(f.Name());if _,err=f.Write(raw);err!=nil{f.Close();return err};if err=f.Sync();err!=nil{f.Close();return err};if err=f.Close();err!=nil{return err};p:=filepath.Join(s.root,bindingKey(scope,b.ConversationID));if err=os.Link(f.Name(),p);err!=nil{if !errors.Is(err,os.ErrExist){return err};old,e:=s.Get(scope,b.ConversationID);if e!=nil{return e};if old!=b{return ErrConflict}}
 d,err:=os.Open(s.root);if err!=nil{return err};defer d.Close();return d.Sync()
}
