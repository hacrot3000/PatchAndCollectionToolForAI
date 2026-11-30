package uce

// Selectively adapted from Oh My Pi hashline/recovery.rs, pinned
// fbac17db52765f7e09916c08f9020000ef37a824 (MIT; see upstream license).
// Unlike upstream, this is a pure advisory; no live reads, edit application,
// approval, or automatic stale snapshot recovery.

import (
 "fmt"
 "go/parser"
 "go/token"
 "path/filepath"
 "strings"
)

const (
 maxRecoveryBytes = 1 << 20
 maxRecoveryRows = 100000
 maxRecoveryOps = 32
)

// StaleCandidate carries coordinates only. It is not an executable Proposal,
// authorization, or proof of current filesystem state.
type StaleCandidate struct {
 OldRef Ref `json:"old_ref"`
 NewRef Ref `json:"new_ref"`
 OldSHA256 string `json:"old_sha256"`
 NewSHA256 string `json:"new_sha256"`
 Reason string `json:"reason"`
 // Server-bound advisory lineage; never used as mutation authority.
 ParentID string `json:"parent_id,omitempty"`
 ParentSHA256 string `json:"parent_sha256,omitempty"`
 RevisionSHA256 string `json:"revision_sha256,omitempty"`
 NativeReceiptSHA256 string `json:"native_receipt_sha256,omitempty"`
 Edits []StaleCandidateEdit `json:"edits"`
}
type StaleCandidateEdit struct {
 OpID string `json:"op_id"`
 OldSpan Span `json:"old_span"`
 NewSpan Span `json:"new_span"`
 Header string `json:"header"` // advisory header, not full edit
}

func recoveryRows(s *Snapshot)([]string,error){
 if s==nil||s.Ref.Kind!=RefFile||s.Ref.ID==""||s.Binaries||len(s.Bytes)>maxRecoveryBytes||!utf8Valid(s.Bytes)||
  s.Coverage.ProofVersion!=1||!s.Coverage.Full||s.Coverage.Digest!=s.SHA256||digestBytes(s.Bytes)!=s.SHA256 {
  return nil,newError(CodeScope,0,"","bounded fully delivered snapshot proof required")
 }
 if _,err:=validateRelativePath(s.Path,0);err!=nil{return nil,err}
 lines:=rawLines(s.Bytes)
 if len(lines)>maxRecoveryRows{return nil,newError(CodeLimit,0,"","snapshot mapping row budget exceeded")}
 if _,err:=NormalizeCoverage(s.Coverage,len(lines));err!=nil{return nil,err}
 rows:=make([]string,len(lines))
 for i,l:=range lines{rows[i]=string(s.Bytes[l.start:l.end])}
 return rows,nil
}

// KMP exact-row matcher: bounded linear scan, no fuzzy or guessed
// alignment. Stop on the second occurrence. Empty patterns never match.
func uniqueRecoveryWindow(rows,pattern []string)(int,bool){
 if len(pattern)==0||len(pattern)>len(rows){return 0,false}
 prefix:=make([]int,len(pattern))
 for i,j:=1,0;i<len(pattern);i++{
  for j>0&&pattern[i]!=pattern[j]{j=prefix[j-1]}
  if pattern[i]==pattern[j]{j++}
  prefix[i]=j
 }
 found:=-1
 for i,j:=0,0;i<len(rows);i++{
  for j>0&&rows[i]!=pattern[j]{j=prefix[j-1]}
  if rows[i]==pattern[j]{j++}
  if j==len(pattern){
   if found>=0{return 0,false}
   found=i-j+1;j=prefix[j-1]
  }
 }
 return found,found>=0
}

// SuggestStaleCandidate accepts only explicit numeric, single-file r/d/s
// operations. Caller MUST independently load both refs in one authorized
// registry scope and verify delivery/lifecycle; this function cannot grant
// authority. All operations must map together or no candidate is returned.
func SuggestStaleCandidate(old,current *Snapshot,p *Proposal)(*StaleCandidate,error){
 a,err:=recoveryRows(old);if err!=nil{return nil,err}
 b,err:=recoveryRows(current);if err!=nil{return nil,err}
 if old.Path!=current.Path||old.Ref==current.Ref||old.SHA256==current.SHA256||bomOffset(old.Bytes)!=bomOffset(current.Bytes){
  return nil,newError(CodeConflict,0,"","distinct versions of the same path and BOM required")
 }
 if p==nil||p.Revision!=nil||p.Command!=nil||len(p.Guards)!=0||len(p.Ops)==0||len(p.Ops)>maxRecoveryOps{
  return nil,newError(CodeUnsupported,0,"","candidate requires bounded explicit local edit batch")
 }
 if err=Validate(p);err!=nil{return nil,err}
 if strings.ToLower(filepath.Ext(old.Path))==".go"{
  for _,s:=range []*Snapshot{old,current}{
   if _,e:=parser.ParseFile(token.NewFileSet(),s.Path,s.Bytes,parser.SkipObjectResolution);e!=nil{
    return nil,newError(CodeUnsupported,0,"","Go snapshot does not parse; use explicit fresh edit")
   }
  }
 }
 c:=&StaleCandidate{OldRef:old.Ref,NewRef:current.Ref,OldSHA256:old.SHA256,NewSHA256:current.SHA256,Reason:"unique exact original rows and adjacent context in both snapshots; virtual validation only"}
 mapped:=&Proposal{Version:ContractVersion}
 for _,op:=range p.Ops{
  fail:=func(code ErrorCode,msg string)error{return newError(code,op.Line,op.ID,msg)}
  if op.Kind!=OpReplace&&op.Kind!=OpDelete&&op.Kind!=OpSubstitute{return nil,fail(CodeUnsupported,"candidate supports numeric r/d/s only")}
  t:=op.Target
  if t==nil||t.Ref!=old.Ref||t.Whole||t.Block||t.Before||t.After||t.End||op.Source!=nil||op.Path!=""||len(op.Ops)!=0||len(op.Refs)!=1||op.Refs[0]!=old.Ref{
   return nil,fail(CodeUnsupported,"candidate requires explicit original F range")
  }
  span:=t.Span
  if span.Start<1||span.End<span.Start||span.End>len(a){return nil,fail(CodeScope,"invalid original range")}
  left,right:=span.Start-1,span.End
  // Require at least one unchanged adjacent row. Include both whenever
  // available; do not silently weaken a failed context match.
  if left>0{left--}
  if right<len(a){right++}
  if right-left==span.End-span.Start+1{return nil,fail(CodeConflict,"no adjacent context to prove mapping")}
  pattern:=a[left:right]
  oldAt,ok:=uniqueRecoveryWindow(a,pattern)
  if !ok||oldAt!=left{return nil,fail(CodeConflict,"ambiguous original context")}
  newAt,ok:=uniqueRecoveryWindow(b,pattern)
  if !ok{return nil,fail(CodeDrift,"changed or ambiguous current context")}
  // Reject duplication of the selected target itself, even if context
  // might distinguish copies. This deliberately favors fresh COLLECT.
  if _,ok=uniqueRecoveryWindow(a,a[span.Start-1:span.End]);!ok{return nil,fail(CodeConflict,"duplicated original target")}
  if _,ok=uniqueRecoveryWindow(b,a[span.Start-1:span.End]);!ok{return nil,fail(CodeConflict,"duplicated current target")}
  offset:=newAt-left
  next:=Span{Start:span.Start+offset,End:span.End+offset}
  nt:=*t;nt.Ref=current.Ref;nt.Span=next
  clone:=op;clone.Target=&nt;clone.Refs=[]Ref{current.Ref}
  mapped.Ops=append(mapped.Ops,clone)
  rangeText:=fmt.Sprintf("%d",next.Start)
  if next.Start!=next.End{rangeText+=fmt.Sprintf(":%d",next.End)}
  header:=fmt.Sprintf("%s %s:%s",op.Kind,current.Ref.String(),rangeText)
  if op.Kind==OpSubstitute{header=fmt.Sprintf("@%s\ns %s",current.Ref.String(),rangeText)}
  c.Edits=append(c.Edits,StaleCandidateEdit{OpID:op.ID,OldSpan:span,NewSpan:next,Header:header})
 }
 // Reuse the ordinary pure resolver for overlap, literal matching,
 // byte semantics, boundary echo and Go syntax regression. No compiler,
 // native package, persisted proposal or execution is produced.
 for _,v:=range []struct{s *Snapshot;p *Proposal}{{old,p},{current,mapped}}{
  r:=&Resolver{Files:map[Ref]*Snapshot{v.s.Ref:v.s}}
  if _,e:=r.Resolve(v.p);e!=nil{return nil,e}
 }
 return c,nil
}
