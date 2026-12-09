package agentdb

import (
 "strings"
 "testing"
)

func TestDatabaseGrammarExamplesValidate(t *testing.T){
 if _,err:=ParsePermission(PermissionExample);err!=nil{t.Fatal(err)}
 for _,raw:=range []string{UpdateExample,InsertExample,DeleteExample,CreateExample,BatchExample}{
  if _,err:=ParseExecute(raw);err!=nil{t.Fatal(raw,err)}
  if !strings.Contains(Help,raw){t.Fatal("missing example in Manifest",raw)}
 }
}
