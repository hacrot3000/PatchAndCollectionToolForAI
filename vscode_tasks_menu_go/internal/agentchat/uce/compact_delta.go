package uce

// Reference: Oh My Pi crates/edit/src/diff_string.rs, LineDiff,
// fbac17db52765f7e09916c08f9020000ef37a824 (MIT).
// Unlike upstream's numbered text diff, expose only exact row edit counts.
// Raw line delimiters and BOM bytes are significant. A bounded LCS computes
// a minimum insertion/deletion count; no fuzzy diff or source excerpt.

import "strings"

const MaxCompactDeltaBytes=1<<20
const maxCompactDeltaRows=100000
const maxCompactDeltaCells=250000

type CompactDelta struct {
 Added int
 Removed int
}

func deltaRows(b []byte)[]string{
 if len(b)==0{return nil}
 rows:=strings.SplitAfter(string(b),"\n")
 if rows[len(rows)-1]==""{rows=rows[:len(rows)-1]}
 return rows
}

// ExactCompactDelta returns false when a count cannot be established within
// the fixed budget. Zero is never substituted for an unavailable count.
// The result is a row edit distance, not a count of changed statements.
func ExactCompactDelta(before,after []byte)(CompactDelta,bool){
 if len(before)>MaxCompactDeltaBytes||len(after)>MaxCompactDeltaBytes||
  !utf8Valid(before)||!utf8Valid(after){return CompactDelta{},false}
 a,b:=deltaRows(before),deltaRows(after)
 if len(a)>maxCompactDeltaRows||len(b)>maxCompactDeltaRows{return CompactDelta{},false}
 for len(a)>0&&len(b)>0&&a[0]==b[0]{a=a[1:];b=b[1:]}
 for len(a)>0&&len(b)>0&&a[len(a)-1]==b[len(b)-1]{a=a[:len(a)-1];b=b[:len(b)-1]}
 if len(a)==0||len(b)==0{return CompactDelta{Added:len(b),Removed:len(a)},true}
 if len(a)>maxCompactDeltaCells/len(b){return CompactDelta{},false}
 // Intern rows once so long duplicate rows do not multiply comparison cost.
 ids:=map[string]int{}
 intern:=func(rows []string)[]int{
  out:=make([]int,len(rows))
  for i,row:=range rows{
   id,ok:=ids[row];if !ok{id=len(ids)+1;ids[row]=id};out[i]=id
  }
  return out
 }
 x,y:=intern(a),intern(b)
 if len(x)<len(y){x,y=y,x}
 dp:=make([]int,len(y)+1)
 for _,v:=range x{
  diagonal:=0
  for j,w:=range y{
   old:=dp[j+1]
   if v==w{dp[j+1]=diagonal+1}else if dp[j]>dp[j+1]{dp[j+1]=dp[j]}
   diagonal=old
  }
 }
 lcs:=dp[len(y)]
 return CompactDelta{Added:len(b)-lcs,Removed:len(a)-lcs},true
}
