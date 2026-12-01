package patchtool

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "testing"
 "unicode/utf8"
)

func TestPriorityAIDocUTF8Pages(t *testing.T){
 data:=append(bytes.Repeat([]byte("a"),aiDocCatalogPartBytes-1),[]byte("ế😀Tiếng Việt")...)
 data=append(data,bytes.Repeat([]byte("界"),aiDocCatalogPartBytes)...)
 docs:=[]aiPackFile{{Rel:"unicode.md",Data:data},{Rel:"empty.md"}}
 catalog,_:=buildAIDocCatalog(docs)
 for i,doc:=range docs{
  pages:=aiDocPages(doc.Data)
  if catalog[i].Parts!=len(pages)||len(pages)<1{t.Fatal("catalog page count mismatch")}
  if !bytes.Equal(bytes.Join(pages,nil),doc.Data){t.Fatal("page concatenation changed source")}
  for _,page:=range pages{
   if !utf8.Valid(page)||len(page)>aiDocCatalogPartBytes{t.Fatal("invalid or oversized page")}
   digest:=sha256.Sum256(page)
   raw,e:=json.Marshal(AIPackDocResponse{Content:string(page),ContentSHA256:hex.EncodeToString(digest[:])});if e!=nil{t.Fatal(e)}
   var got AIPackDocResponse
   if json.Unmarshal(raw,&got)!=nil||!bytes.Equal([]byte(got.Content),page){t.Fatal("wire changed page bytes")}
  }
 }
}
