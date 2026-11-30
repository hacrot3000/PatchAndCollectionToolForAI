package uce

import (
 "strings"
 "testing"
)
func TestOMPCompactDeltaExactRows(t *testing.T){
 for _,c:=range []struct{a,b string;add,del int}{
  {"a\nb\nc\n","a\nx\nb\nc\n",1,0},
  {"a\nb\nc\nd\n","x\nb\nc\ny\n",2,2},
  {"a\r\n","a\n",1,1},
  {"a","a\n",1,1},
  {"","a\n",1,0},
  {"a\n","",0,1},
  {"a\na\nb\n","a\nb\na\n",1,1},
 }{
  v,ok:=ExactCompactDelta([]byte(c.a),[]byte(c.b))
  if !ok||v.Added!=c.add||v.Removed!=c.del{t.Fatalf("%q -> %q: %+v %v",c.a,c.b,v,ok)}
 }
 if _,ok:=ExactCompactDelta([]byte(strings.Repeat("a\n",600)),[]byte(strings.Repeat("b\n",600)));ok{t.Fatal("diff budget ignored")}
}
