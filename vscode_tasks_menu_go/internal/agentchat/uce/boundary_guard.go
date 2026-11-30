package uce

// Selective adaptation of pinned Oh My Pi hashline/apply.rs parse
// regression guard (MIT; see upstream/oh-my-pi/LICENSE).
// UCE never shifts a range or rewrites an authored body to repair syntax.

import (
 "go/parser"
 "go/token"
 "path/filepath"
 "strings"
)

// Reject a newly broken Go parse only when the entire baseline was
// natively delivered, the original parsed, and both inputs fit the
// bounded adapter. Existing invalid/incomplete source, unsupported
// languages and oversize inputs retain explicit numeric edit semantics.
func guardGoSyntax(f *VirtualFile, edits []originalEdit) error {
 if strings.ToLower(filepath.Ext(f.Path))!=".go"||len(f.Original)>1<<20||len(f.Bytes)>1<<20{return nil}
 parse:=func(data []byte)error{
  _,err:=parser.ParseFile(token.NewFileSet(),f.Path,data,parser.SkipObjectResolution)
  return err
 }
 if parse(f.Original)!=nil||parse(f.Bytes)==nil{return nil}
 line,id:=0,""
 // Only name a responsible operation when attribution is unambiguous.
 if len(edits)==1 {line,id=edits[0].line,edits[0].id}
 msg:="previously valid Go source would no longer parse; check selected range, indentation and structural closers; revise explicit edits"
 if len(edits)==1 {
  if hint:=goLandingHint(f,edits[0],parse);hint!=""{msg+="; "+hint}
 }
 return newError(CodeSyntaxRegression,line,id,msg)
}
