package uce

// Reference: pinned Oh My Pi crates/edit/src/modes/hashline/preview.rs,
// streaming_diff and preview_patch, fbac17db52765f7e09916c08f9020000ef37a824
// (MIT; upstream LICENSE). TaskDeck deliberately does not recover targets,
// execute partial edits, or thread persistent clipboard state through preview.

import (
 "context"
 "encoding/json"
 "strings"
 "unicode/utf8"
)

const MaxStreamPreviewArguments=64<<10
const maxStreamPreviewOps=16
const maxStreamPreviewSourceBytes=256<<10

// StreamPreview is display-only data. It cannot carry a Proposal, package,
// source text, authorization, or receipt. Even a closed JSON object stays
// provisional until the independent complete provider-call admission.
type StreamPreview struct {
 Provisional bool `json:"provisional"`
 State string `json:"state"`
 Ops int `json:"ops,omitempty"`
 Targets int `json:"targets,omitempty"`
 Added int `json:"added,omitempty"`
 Removed int `json:"removed,omitempty"`
 Counted int `json:"counted,omitempty"`
 Unknown int `json:"unknown,omitempty"`
}

func previewSpace(s string)string{return strings.TrimLeft(s," \t\r\n")}

// previewProgramPrefix accepts only the exact single e string prefix. Decode
// completed JSON escapes, not arbitrary unescaped text. Withhold any
// incomplete escape/UTF8 sequence and the last open operation. Never
// fabricate a closing command, body row, quote or revision terminator.
func previewProgramPrefix(raw string)(string,bool){
 s:=previewSpace(raw)
 if !strings.HasPrefix(s,"{"){return "",false}
 s=previewSpace(s[1:])
 if !strings.HasPrefix(s,`"e"`){return "",false}
 s=previewSpace(s[3:])
 if !strings.HasPrefix(s,":"){return "",false}
 s=previewSpace(s[1:])
 if !strings.HasPrefix(s,`"`){return "",false}
 end:=1
 closed:=false
 scan:
 for i:=1;i<len(s);{
  switch s[i]{
  case '"':
   end=i;closed=true;break scan
  case '\\':
   if i+1>=len(s){break scan}
   n:=2
   if s[i+1]=='u'{n=6}
   if i+n>len(s){break scan}
   i+=n;end=i
  default:
   if s[i]<32{return "",false}
   if s[i]>=128{
    if !utf8.FullRuneInString(s[i:]){break scan}
    r,n:=utf8.DecodeRuneInString(s[i:]);if r==utf8.RuneError&&n==1{return "",false}
    i+=n
   }else{i++}
   end=i
  }
 }
 if closed{
  tail:=previewSpace(s[end+1:])
  if tail!=""&&tail!="}"&&strings.TrimSpace(tail)!="}"{return "",false}
 }
 var decoded string
 // JSON decoders substitute malformed/unpaired surrogate codepoints.
 // Reject that entire provisional display rather than guessing bytes.
 if json.Unmarshal([]byte(s[:end]+`"`),&decoded)!=nil||strings.ContainsRune(decoded,utf8.RuneError)||strings.ContainsRune(decoded,0){return "",false}
 if closed{return decoded,true}
 // A completed subsequent command row closes the preceding body.
 // Do not drop back repeatedly after a parser error: a bad earlier row
 // remains bad. Only the final syntactically unclosed operation is withheld.
 cut:=0
 for start:=0;start<len(decoded);{
  n:=strings.IndexByte(decoded[start:],'\n')
  if n<0{break}
  line:=strings.TrimSuffix(decoded[start:start+n],"\r")
  if line!=""&&line[0]!='+'{cut=start}
  start+=n+1
 }
 if cut==0{return "",false}
 return decoded[:cut],true
}

// ProvisionalStreamPreview performs one bounded, cancellable pure parse
// and optional virtual resolution. load must be an authorized read-only
// immutable snapshot loader; nil yields syntax-only preview. No registry
// publication, compiler, live filesystem, or callback to native execution.
func ProvisionalStreamPreview(ctx context.Context,raw string,load func(Ref)(*Snapshot,error))StreamPreview{
 out:=StreamPreview{Provisional:true,State:"waiting"}
 if ctx.Err()!=nil{out.State="cancelled";return out}
 if len(raw)>MaxStreamPreviewArguments{out.State="limited";return out}
 program,ok:=previewProgramPrefix(raw);if !ok||program==""{return out}
 p,err:=Parse(program)
 if err!=nil||Validate(p)!=nil{return out}
 if p.Revision!=nil||p.Command!=nil||p.Check!=nil||len(p.Guards)!=0||len(p.Ops)>maxStreamPreviewOps{
  out.State="deferred";return out
 }
 refs:=map[Ref]bool{}
 for _,op:=range p.Ops{
  switch op.Kind{case OpReplace,OpDelete,OpInsert,OpAfter,OpSubstitute:default:out.State="deferred";return out}
  t:=op.Target
  if t==nil||t.Ref.Kind!=RefFile||t.Whole||t.Block||t.Before||t.After||t.End||t.Span.Start<1||t.Span.End<t.Span.Start||op.Source!=nil||len(op.Ops)!=0{
   out.State="deferred";return out
  }
  refs[t.Ref]=true
 }
 out.Ops=len(p.Ops);out.Targets=len(refs);out.State="parsed"
 if load==nil{return out}
 r:=&Resolver{Files:map[Ref]*Snapshot{}}
 budget:=maxStreamPreviewSourceBytes
 for ref:=range refs{
  if ctx.Err()!=nil{return StreamPreview{Provisional:true,State:"cancelled"}}
  s,e:=load(ref)
  if e!=nil||s==nil||s.Ref!=ref||s.Binaries||len(s.Bytes)>budget||
   !utf8Valid(s.Bytes)||s.Coverage.ProofVersion!=1||!s.Coverage.Full||s.Coverage.Digest!=s.SHA256||digestBytes(s.Bytes)!=s.SHA256{
   out.State="snapshot_unavailable";return out
  }
  if _,e=NormalizeCoverage(s.Coverage,len(rawLines(s.Bytes)));e!=nil{out.State="snapshot_unavailable";return out}
  budget-=len(s.Bytes);r.Files[ref]=s
 }
 res,err:=r.Resolve(p)
 if ctx.Err()!=nil{return StreamPreview{Provisional:true,State:"cancelled"}}
 if err!=nil{out.State="unresolved";return out}
 out.State="virtual";out.Targets=0
 for _,c:=range res.Changes{
  if ctx.Err()!=nil{return StreamPreview{Provisional:true,State:"cancelled"}}
  if c.Action=="unchanged"{continue}
  out.Targets++
  f:=res.Files[c.Path]
  delta,ok:=ExactCompactDelta(f.Original,f.Bytes)
  if !ok{out.Unknown++;continue}
  out.Counted++;out.Added+=delta.Added;out.Removed+=delta.Removed
 }
 return out
}
