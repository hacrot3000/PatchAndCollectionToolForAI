package uce

// Adapted concepts: pinned Oh My Pi hashline/apply.rs and text.rs (MIT,
// see docs/taskdeck_ai_agent/upstream/oh-my-pi/LICENSE). Never normalize
// untouched bytes, discard echoed rows, or automatically move a gap.

import (
 "bytes"
 "fmt"
 "strings"
)

// Equal-row-count replacements preserve each original terminator, even
// for mixed LF/CRLF. For changed row count use the local EOL internally
// and retain the exact terminal delimiter of the selected span.
func replacementRows(raw []byte, lines []rawLine, first,last int, content string) []byte {
 rows:=strings.Split(content,"\n")
 eol:=preferredEOL(raw,lines,first)
 var b bytes.Buffer
 for i,row:=range rows {
  b.WriteString(row)
  if i+1<len(rows) {
   sep:=eol
   if len(rows)==last-first {sep=lineEOL(raw,lines[first+i])}
   b.WriteString(sep)
  }
 }
 if last>first {b.WriteString(lineEOL(raw,lines[last-1]))}
 return b.Bytes()
}

// Only classify an isolated authored whole-line edit over a completely
// seen baseline. Exact reuse operations may intentionally repeat bytes.
// Require two distinct substantive adjacent rows; lone braces/blank
// rows, one-line coincidences and compound edits are not evidence.
func guardBoundaryEcho(f *VirtualFile, edits []originalEdit) error {
 if len(edits)!=1||len(f.Original)>1<<20{return nil}
 e:=edits[0]
 if e.kind!=OpReplace&&e.kind!=OpInsert&&e.kind!=OpAfter{return nil}
 lines:=rawLines(f.Original)
 body:=rawLines(e.data)
 if len(body)<2{return nil}
 left,right:=-1,-1
 for i,l:=range lines {
  if l.end==e.start{left=i}
  if l.start==e.end{right=i}
 }
 // For after-EOF edits the prefixed separator is not source content.
 // Conservatively skip leading empty rows rather than guessing intent.
 significant:=func(s []byte)bool{
  s=bytes.TrimSpace(s)
  if len(s)<4{return false}
  for _,c:=range s{if c>='A'&&c<='Z'||c>='a'&&c<='z'||c>='0'&&c<='9'||c>=128{return true}}
  return false
 }
 match:=func(bstart,ostart,n int)bool{
  if bstart<0||ostart<0||bstart+n>len(body)||ostart+n>len(lines){return false}
  distinct:=map[string]bool{}
  for j:=0;j<n;j++{
   x,y:=body[bstart+j],lines[ostart+j]
   v:=e.data[x.start:x.bodyEnd]
   if !bytes.Equal(v,f.Original[y.start:y.bodyEnd]){return false}
   if significant(v){distinct[string(v)]=true}
  }
  return len(distinct)>=2
 }
 for n:=2;n<=8&&n<=len(body);n++{
  if match(0,left-n+1,n)&&left>=0 {
   return newError(CodeBoundaryEcho,e.line,e.id,fmt.Sprintf("authored body repeats %d unchanged preceding rows; revise range/body, or use explicit cp for intentional repetition",n))
  }
  if right>=0&&match(len(body)-n,right,n){
   return newError(CodeBoundaryEcho,e.line,e.id,fmt.Sprintf("authored body repeats %d unchanged following rows; revise range/body, or use explicit cp for intentional repetition",n))
  }
 }
 return nil
}

func rowIndent(s []byte) string {
 n:=0
 for n<len(s)&&(s[n]==' '||s[n]=='\t'){n++}
 return string(s[:n])
}

// A diagnostic only, for a single authored insert and a Go parse failure.
// Probe at most four adjacent structural closer boundaries, requiring an
// indentation relationship and a unique parseable candidate. Never apply.
func goLandingHint(f *VirtualFile,e originalEdit,parse func([]byte)error) string {
 if e.start!=e.end||e.kind!=OpAfter&&e.kind!=OpInsert||len(e.data)==0||!bytes.HasSuffix(e.data,[]byte("\n"))||e.start==len(f.Original){return ""}
 lines:=rawLines(f.Original)
 var indent string
 found:=false
 for _,l:=range rawLines(e.data){
  row:=e.data[l.start:l.bodyEnd]
  if len(bytes.TrimSpace(row))>0{indent=rowIndent(row);found=true;break}
 }
 if !found{return ""}
 gap:=-1
 for i,l:=range lines{if l.start==e.start{gap=i;break}}
 if gap<0{return ""}
 candidates:=map[int]int{}
 for _,direction:=range []int{-1,1}{
  for n:=0;n<2;n++{
   i:=gap+n
   if direction<0{i=gap-1-n}
   if i<0||i>=len(lines){break}
   l:=lines[i];row:=f.Original[l.start:l.bodyEnd]
   if string(bytes.TrimSpace(row))!="}"{break}
   ci:=rowIndent(row)
   pos,line:=l.end,i+1
   if direction<0{
    if len(indent)<=len(ci)||!strings.HasPrefix(indent,ci){break}
    pos,line=l.start,i
   }else{
    if len(ci)<len(indent)||!strings.HasPrefix(ci,indent){break}
   }
   if pos!=e.start&&pos!=len(f.Original)&&line>0{candidates[pos]=line}
  }
 }
 count,line:=0,0
 for pos,n:=range candidates{
  b:=make([]byte,0,len(f.Original)+len(e.data))
  b=append(b,f.Original[:pos]...);b=append(b,e.data...);b=append(b,f.Original[pos:]...)
  if parse(b)==nil{count++;line=n}
 }
 if count!=1{return ""}
 return fmt.Sprintf("one syntax-only candidate is after original line %d; verify intent before revising (not applied)",line)
}
