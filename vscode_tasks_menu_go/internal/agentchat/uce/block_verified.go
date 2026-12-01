package uce

// Adapted from Oh My Pi crates/edit/src/modes/hashline/block.rs
// (native_block_resolver / resolve_block_edits), pinned
// fbac17db52765f7e09916c08f9020000ef37a824, MIT.
// Copyright (c) 2025 Mario Zechner; 2025-2026 Can Bölük;
// 2026 Stencil Labs, Inc. See docs/taskdeck_ai_agent/upstream/oh-my-pi/LICENSE.
// UCE rejects unresolved, shared-line and single-line shorthand, and
// never silently lowers an unresolved opener to an insertion.

import (
 "bytes"
 "fmt"
 "go/ast"
 "go/parser"
 "go/token"
 "path/filepath"
 "sort"
 "strings"
)

type SyntaxBlock struct {
 Opener int
 Span Span
 Body Span
}

const maxSyntaxBlocks=4096

func VerifiedSyntaxBlocks(s *Snapshot)([]SyntaxBlock,error){
 if s==nil||s.Binaries||len(s.Bytes)>1<<20||!utf8Valid(s.Bytes)||s.Coverage.ProofVersion!=1||s.Coverage.Digest!=s.SHA256||digestBytes(s.Bytes)!=s.SHA256{
  return nil,newError(CodeScope,0,"block","verified bounded native snapshot required; use targeted COLLECT")
 }
 if bytes.Count(s.Bytes,[]byte{'\n'})>100000{return nil,newError(CodeLimit,0,"block","syntax index line budget exceeded")}
 lines:=rawLines(s.Bytes)
 if len(lines)>100000{return nil,newError(CodeLimit,0,"block","syntax index line budget exceeded")}
 cov,err:=NormalizeCoverage(s.Coverage,len(lines));if err!=nil{return nil,err}
 var blocks []SyntaxBlock
 switch verifiedBlockLanguage(s.Path){
 case "go":blocks,err=goSyntaxBlocks(s.Path,s.Bytes,lines)
 case "markdown":blocks,err=markdownSyntaxBlocks(s.Bytes,lines)
 default:return nil,newError(CodeUnsupported,0,"block","language has no verified block adapter; use explicit F range")
 }
 if err!=nil{return nil,err}
 if len(blocks)>maxSyntaxBlocks{return nil,newError(CodeLimit,0,"block","syntax index block budget exceeded")}
 counts:=map[int]int{}
 for _,b:=range blocks{counts[b.Opener]++}
 out:=blocks[:0]
 for _,b:=range blocks{
  if counts[b.Opener]!=1||b.Span.Start>=b.Span.End||!covered(cov,b.Span){continue}
  out=append(out,b)
 }
 sort.Slice(out,func(i,j int)bool{return out[i].Opener<out[j].Opener})
 return out,nil
}

func BlockAtOpener(blocks []SyntaxBlock,line int)(SyntaxBlock,error){
 for _,b:=range blocks{if b.Opener==line{return b,nil}}
 var suggestion string
 for _,b:=range blocks{
  if b.Span.Start<=line&&b.Span.End>=line{
   suggestion=fmt.Sprintf("; candidate explicit range %d:%d (confirm intent)",b.Span.Start,b.Span.End)
   break
  }
  if b.Opener>line&&b.Opener-line<=64{
   suggestion=fmt.Sprintf("; next seen opener %d (confirm intent)",b.Opener)
   break
  }
 }
 return SyntaxBlock{},newError(CodeUnsupported,line,"block","unresolved, unseen, ambiguous or single-line opener; use explicit F range"+suggestion)
}

func goSyntaxBlocks(path string,data []byte,lines []rawLine)([]SyntaxBlock,error){
 fs:=token.NewFileSet()
 file,err:=parser.ParseFile(fs,path,data,parser.ParseComments|parser.SkipObjectResolution)
 if err!=nil{return nil,newError(CodeUnsupported,0,"block","Go syntax parse failed; use explicit F range")}
 position:=func(p token.Pos)token.Position{return fs.PositionFor(p,false)}
 var blocks []SyntaxBlock
 whole:=func(start,end token.Pos)(Span,bool){
  a,b:=position(start),position(end)
  if a.Line<1||b.Line<a.Line||b.Line>len(lines){return Span{},false}
  x,y:=lines[a.Line-1],lines[b.Line-1]
  if a.Offset<x.start||a.Offset>x.bodyEnd||b.Offset<y.start||b.Offset>y.bodyEnd{return Span{},false}
  if len(bytes.TrimSpace(data[x.start:a.Offset]))!=0||len(bytes.TrimSpace(data[b.Offset:y.bodyEnd]))!=0{return Span{},false}
  return Span{Start:a.Line,End:b.Line},true
 }
 add:=func(opener,start,end token.Pos,body *ast.BlockStmt){
  if len(blocks)>maxSyntaxBlocks{return}
  span,ok:=whole(start,end);if !ok{return}
  line:=position(opener).Line
  if line<span.Start||line>span.End{return}
  b:=SyntaxBlock{Opener:line,Span:span}
  if body!=nil{
   left,right:=position(body.Lbrace),position(body.Rbrace)
   if left.Line>=span.Start&&right.Line<=span.End&&right.Line-left.Line>=2&&left.Offset>=0&&right.Offset>=0&&right.Offset<len(data){
    l,q:=lines[left.Line-1],lines[right.Line-1]
    if left.Offset<l.bodyEnd&&right.Offset>=q.start&&right.Offset<q.bodyEnd&&
     len(bytes.TrimSpace(data[left.Offset+1:l.bodyEnd]))==0&&len(bytes.TrimSpace(data[q.start:right.Offset]))==0&&len(bytes.TrimSpace(data[right.Offset+1:q.bodyEnd]))==0{
     b.Body=Span{Start:left.Line+1,End:right.Line-1}
    }
   }
  }
  blocks=append(blocks,b)
 }
 for _,decl:=range file.Decls{
  switch n:=decl.(type){
  case *ast.FuncDecl:
   if n.Body==nil{continue}
   start:=n.Pos();if n.Doc!=nil{start=n.Doc.Pos()}
   add(n.Pos(),start,n.End(),n.Body)
  case *ast.GenDecl:
   start:=n.Pos();if n.Doc!=nil{start=n.Doc.Pos()}
   add(n.Pos(),start,n.End(),nil)
  }
 }
 // Complete statements only, not an else-if child, labelled statement
 // child, for initializer, or a fragment of a shared declaration.
 visitList:=func(list []ast.Stmt){
  for _,stmt:=range list{
   switch n:=stmt.(type){
   case *ast.IfStmt:
    var body *ast.BlockStmt
    if n.Else==nil{body=n.Body}
    add(n.Pos(),n.Pos(),n.End(),body)
   case *ast.ForStmt:add(n.Pos(),n.Pos(),n.End(),n.Body)
   case *ast.RangeStmt:add(n.Pos(),n.Pos(),n.End(),n.Body)
   case *ast.SwitchStmt:add(n.Pos(),n.Pos(),n.End(),nil)
   case *ast.TypeSwitchStmt:add(n.Pos(),n.Pos(),n.End(),nil)
   case *ast.SelectStmt:add(n.Pos(),n.Pos(),n.End(),nil)
   case *ast.BlockStmt:add(n.Pos(),n.Pos(),n.End(),n)
   }
  }
 }
 ast.Inspect(file,func(node ast.Node)bool{
  if len(blocks)>maxSyntaxBlocks{return false}
  switch n:=node.(type){
  case *ast.BlockStmt:visitList(n.List)
  case *ast.CaseClause:visitList(n.Body)
  case *ast.CommClause:visitList(n.Body)
  }
  return true
 })
 return blocks,nil
}

// Strict root ATX subset, not a full CommonMark parser. Reject ambiguous
// HTML, frontmatter, setext, indented headings and container fences.
func markdownSyntaxBlocks(data []byte,lines []rawLine)([]SyntaxBlock,error){
 type heading struct{line,level int}
 var headings []heading
 fence:=byte(0);fenceLen:=0
 for i,l:=range lines{
  raw:=string(data[l.start:l.bodyEnd]);trim:=strings.TrimSpace(raw)
  left:=strings.TrimLeft(raw," ")
  indent:=len(raw)-len(left)
  run:=0;marker:=byte(0)
  if len(left)>0&&(left[0]=='~'||left[0]==0x60){
   marker=left[0]
   for run<len(left)&&left[run]==marker{run++}
  }
  if fence!=0{
   if indent==0&&marker==fence&&run>=fenceLen&&strings.TrimSpace(left[run:])==""{fence=0;fenceLen=0}
   continue
  }
  if run>=3{
   if indent!=0{return nil,newError(CodeUnsupported,i+1,"block","indented Markdown fence; use explicit F range")}
   if marker==0x60&&strings.ContainsRune(left[run:],0x60){return nil,newError(CodeUnsupported,i+1,"block","ambiguous Markdown fence")}
   fence,fenceLen=marker,run;continue
  }
  if strings.Contains(raw,"<!--")||strings.Contains(raw,"-->")||strings.HasPrefix(trim,"<")||strings.HasPrefix(trim,">")||strings.HasPrefix(raw,"\t")||strings.Contains(trim,strings.Repeat(string(rune(0x60)),3))||strings.Contains(trim,"~~~"){
   return nil,newError(CodeUnsupported,i+1,"block","unsupported Markdown container or HTML; use explicit F range")
  }
  if (trim!=""&&strings.Trim(trim,"-")=="")||(trim!=""&&strings.Trim(trim,"=")=="")||(i==0&&trim=="+++"){
   return nil,newError(CodeUnsupported,i+1,"block","ambiguous Markdown setext/frontmatter; use explicit F range")
  }
  if strings.HasPrefix(left,"\t"){return nil,newError(CodeUnsupported,i+1,"block","tab-indented Markdown; use explicit F range")}
  if len(left)==0||left[0]!='#'{continue}
  n:=0;for n<len(left)&&left[n]=='#'{n++}
  if n<1||n>6||(n<len(left)&&left[n]!=' '&&left[n]!='\t'){continue}
  if indent!=0||strings.TrimSpace(left[n:])==""{return nil,newError(CodeUnsupported,i+1,"block","ambiguous Markdown heading; use explicit F range")}
  headings=append(headings,heading{i+1,n})
  if len(headings)>maxSyntaxBlocks{return nil,newError(CodeLimit,0,"block","Markdown heading budget exceeded")}
 }
 if fence!=0{return nil,newError(CodeUnsupported,0,"block","unclosed Markdown fence; use explicit F range")}
 var out []SyntaxBlock
 // Resolve section ends using a monotonic stack (linear heading scan).
 ends:=make([]int,len(headings))
 stack:=[]int{}
 for i,h:=range headings{
  for len(stack)>0&&headings[stack[len(stack)-1]].level>=h.level{
   j:=stack[len(stack)-1];stack=stack[:len(stack)-1];ends[j]=h.line-1
  }
  stack=append(stack,i)
 }
 for _,j:=range stack{ends[j]=len(lines)}
 for i,h:=range headings{
  end:=ends[i]
  for end>h.line&&len(bytes.TrimSpace(data[lines[end-1].start:lines[end-1].bodyEnd]))==0{end--}
  out=append(out,SyntaxBlock{Opener:h.line,Span:Span{Start:h.line,End:end}})
 }
 return out,nil
}

// Source coordinates are not compact request line numbers.
func blockOperationError(op Operation, err error) error {
 if e,ok:=err.(*UCError);ok {
  return newError(e.Code,op.Line,op.ID,e.Msg)
 }
 return err
}

// verifiedBlockLanguage is the only syntax-adapter dispatch. Extensions
// with no registered implementation (including Nim) have numeric fallback.
// Go's native AST uses physical positions, not //line remapping.
func verifiedBlockLanguage(path string)string{
 switch strings.ToLower(filepath.Ext(path)){
 case ".go":return "go"
 case ".md",".markdown":return "markdown"
 default:return ""
 }
}

// One lowering contract for virtual resolution and durable register staging.
// A cache is local to one immutable resolution only, never cross-request.
func(r *Resolver) lowerVerifiedBlock(t *Target,op Operation,body bool,indexes map[Ref][]SyntaxBlock)(*Target,error){
 if t==nil||!t.Block{return t,nil}
 if t.Ref.Kind!=RefFile||t.Whole||t.Span.Start<1||t.Span.Start!=t.Span.End||t.End||(t.Before&&t.After){
  return nil,newError(CodeSyntax,op.Line,op.ID,"invalid block anchor")
 }
 blocks,ok:=indexes[t.Ref]
 if !ok{
  s,err:=r.snapshot(t.Ref);if err!=nil{return nil,err}
  blocks,err=VerifiedSyntaxBlocks(s);if err!=nil{return nil,blockOperationError(op,err)}
  if indexes!=nil{indexes[t.Ref]=blocks}
 }
 b,err:=BlockAtOpener(blocks,t.Span.Start);if err!=nil{return nil,blockOperationError(op,err)}
 span:=b.Span
 if body{
  if t.Before||t.After||b.Body.Start<1||b.Body.End<b.Body.Start{
   return nil,newError(CodeUnsupported,op.Line,op.ID,"no unambiguous whole-line body; use explicit F range")
  }
  span=b.Body
 }else if t.Before{span=Span{Start:span.Start,End:span.Start}}else if t.After{span=Span{Start:span.End,End:span.End}}
 next:=*t;next.Block=false;next.Span=span
 return &next,nil
}
