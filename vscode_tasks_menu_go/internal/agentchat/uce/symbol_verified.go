package uce

import (
 "bytes"
 "go/ast"
 "go/parser"
 "go/token"
 "sort"
 "strings"
)

type VerifiedBlock struct{
 Name string
 Span Span
}

// VerifiedGoBlocks is a conservative source-only projection. Whole-line H
// replacements must not consume a neighboring statement, trailing comment,
// or an attached doc comment that was not included in the declared block.
// Physical coordinates explicitly ignore Go //line directives. This is
// bounded syntax parsing, not semantic symbol/usage resolution.
func VerifiedGoBlocks(path string,data []byte,coverage Coverage,limit int)([]VerifiedBlock,error){
 if !strings.HasSuffix(path,".go")||len(data)>1<<20||!utf8Valid(data)||coverage.ProofVersion!=1||coverage.Digest!=digestBytes(data){return nil,newError(CodeUnsupported,0,"H","verified Go snapshot required")}
 if limit<=0||limit>32{limit=32}
 lines:=rawLines(data)
 if len(lines)>100000{return nil,newError(CodeLimit,0,"H","Go block line budget exceeded")}
 normalized,err:=NormalizeCoverage(coverage,len(lines));if err!=nil{return nil,err}
 fs:=token.NewFileSet()
 file,err:=parser.ParseFile(fs,path,data,parser.ParseComments|parser.SkipObjectResolution)
 if err!=nil{return nil,newError(CodeUnsupported,0,"H","Go parse failed; use explicit F range")}
 names:=map[string]int{}
 for _,decl:=range file.Decls{
  if fn,ok:=decl.(*ast.FuncDecl);ok&&fn.Name!=nil{names[fn.Name.Name]++}
 }
 var out []VerifiedBlock
 for _,decl:=range file.Decls{
  fn,ok:=decl.(*ast.FuncDecl)
  if !ok||fn.Name==nil||fn.Body==nil||names[fn.Name.Name]!=1{continue}
  start:=fn.Pos()
  if fn.Doc!=nil{start=fn.Doc.Pos()}
  first,last:=fs.PositionFor(start,false),fs.PositionFor(fn.End(),false)
  if first.Line<1||last.Line<first.Line||last.Line>len(lines){continue}
  a,b:=lines[first.Line-1],lines[last.Line-1]
  if first.Offset<a.start||first.Offset>a.bodyEnd||last.Offset<b.start||last.Offset>b.bodyEnd{continue}
  if len(bytes.TrimSpace(data[a.start:first.Offset]))!=0||len(bytes.TrimSpace(data[last.Offset:b.bodyEnd]))!=0{continue}
  span:=Span{Start:first.Line,End:last.Line}
  if !covered(normalized,span){continue}
  out=append(out,VerifiedBlock{Name:fn.Name.Name,Span:span})
  if len(out)==limit{break}
 }
 sort.Slice(out,func(i,j int)bool{return out[i].Span.Start<out[j].Span.Start})
 return out,nil
}
