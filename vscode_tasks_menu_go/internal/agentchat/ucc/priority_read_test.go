package ucc

import (
 "strings"
 "testing"
)

func TestPriorityUCCReadGrammar(t *testing.T){
 for _,raw:=range []string{"HANDOFF.md","read HANDOFF.md","read \"tài liệu/HANDOFF.md\"","read src/a.go 1:40","read HANDOFF.md\nread src/a.go"}{
  p,e:=Parse(raw);if e!=nil||len(p.Actions)==0{t.Fatalf("valid read refused %q: %v",raw,e)}
  for _,a:=range p.Actions{if a["type"]!="file"&&a["type"]!="range"{t.Fatal("non-read shorthand")}}
 }
 for _,raw:=range []string{"read","file","read a.md 1:2 extra","read a.md 1 2 extra","read \"unclosed","rm a.md","../a.md","/etc/passwd","a.md;rm","unknown","read a.md\nread",strings.Repeat("git status\n",MaxActions+1)}{
  if _,e:=Parse(raw);e==nil{t.Fatalf("malformed command accepted %q",raw)}
 }
}
