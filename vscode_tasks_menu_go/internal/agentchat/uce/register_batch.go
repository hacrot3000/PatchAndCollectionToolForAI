package uce

// Adapted from Oh My Pi crates/edit/src/modes/hashline/clipboard.rs
// resolve_clipboard_edits / validate_clipboard_sequence at
// fbac17db52765f7e09916c08f9020000ef37a824 (MIT).
// Copyright (c) 2025 Mario Zechner; 2025–2026 Can Bölük;
// 2026 Stencil Labs, Inc. License: docs/taskdeck_ai_agent/upstream/oh-my-pi/LICENSE.
//
// UCE intentionally uses immutable original byte ranges rather than
// normalized line strings. Named registers are batch-local and single
// assignment. Unlike upstream, empty/unknown or unused cut is an error.
// No anonymous register or implicit overwrite.

const maxBatchRegisters=16
const maxRegisterBytes=1<<20
const maxBatchRegisterBytes=4<<20

func validRegisterName(s string)bool{
 if len(s)<2||len(s)>33||s[0]!='@'{return false}
 for i:=1;i<len(s);i++{
  c:=s[i]
  if !(c>='a'&&c<='z'||c>='A'&&c<='Z'||(i>1&&(c>='0'&&c<='9'||c=='_'))){return false}
 }
 return true
}

type batchRegister struct{
 source Ref
 path string
 sourceSHA256 string
 span Span
 digest string
 data []byte
 cut Operation
 uses int
 saved bool
}
type batchRegisters struct{
 values map[string]*batchRegister
 order []string
 bytes int
}
func newBatchRegisters()*batchRegisters{return &batchRegisters{values:map[string]*batchRegister{}}}
func(b *batchRegisters) capture(op Operation,name string,s *Snapshot,span Span,data []byte)error{
 if !validRegisterName(name)||s==nil||span.Start<1||span.End<span.Start||!covered(s.Coverage,span){return newError(CodeScope,op.Line,op.ID,"invalid or unseen register source")}
 if b.values[name]!=nil{return newError(CodeConflict,op.Line,op.ID,"register already assigned in this proposal")}
 if len(data)==0||bomOffset(data)!=0{return newError(CodeUnsupported,op.Line,op.ID,"empty or BOM-prefixed register content")}
 if len(b.values)>=maxBatchRegisters||len(data)>maxRegisterBytes||len(data)>maxBatchRegisterBytes-b.bytes{return newError(CodeLimit,op.Line,op.ID,"register budget exceeded")}
 b.values[name]=&batchRegister{source:s.Ref,path:s.Path,sourceSHA256:s.SHA256,span:span,digest:digestBytes(data),data:append([]byte(nil),data...),cut:op}
 b.order=append(b.order,name)
 b.bytes+=len(data)
 return nil
}
func(b *batchRegisters) paste(op Operation,name string)([]byte,error){
 v:=b.values[name]
 if !validRegisterName(name)||v==nil||len(v.data)==0||v.digest!=digestBytes(v.data){return nil,newError(CodeBadReference,op.Line,op.ID,"unknown or empty named register; cut must precede paste in same proposal")}
 v.uses++
 return v.data,nil
}
func(b *batchRegisters) validateComplete()error{
 for _,name:=range b.order{
  v:=b.values[name]
  if v.uses==0{return newError(CodeConflict,v.cut.Line,v.cut.ID,"unused cut; paste it in this proposal or use explicit d")}
 }
 return nil
}


// SavedRegister is a frozen, detached historical snippet. Its identity is
// the owning immutable P plus a name, never a mutable session-global alias.
// It is staged with the proposal, not published by Resolve.
type SavedRegister struct {
 Source Ref `json:"source"`
 Path string `json:"path"`
 SourceSHA256 string `json:"source_sha256"`
 Span Span `json:"span"`
 SHA256 string `json:"sha256"`
 Data []byte `json:"data"`
}
func(v SavedRegister) valid()bool{
 _,err:=validateRelativePath(v.Path,0)
 return err==nil&&v.Source.Kind==RefFile&&v.Source.ID!=""&&validDigest(v.SourceSHA256)&&v.Span.Start>0&&v.Span.End>=v.Span.Start&&len(v.Data)>0&&len(v.Data)<=maxRegisterBytes&&utf8Valid(v.Data)&&bomOffset(v.Data)==0&&digestBytes(v.Data)==v.SHA256
}
func(b *batchRegisters) keep(op Operation,name string)error{
 v:=b.values[name]
 if !validRegisterName(name)||v==nil{return newError(CodeBadReference,op.Line,op.ID,"keep requires an earlier named cut")}
 if v.saved{return newError(CodeConflict,op.Line,op.ID,"register already marked keep")}
 v.saved=true
 return nil
}
func(b *batchRegisters) exports()map[string]SavedRegister{
 var out map[string]SavedRegister
 for _,name:=range b.order{
  v:=b.values[name];if !v.saved{continue}
  if out==nil{out=map[string]SavedRegister{}}
  out[name]=SavedRegister{Source:v.source,Path:v.path,SourceSHA256:v.sourceSHA256,Span:v.span,SHA256:v.digest,Data:append([]byte(nil),v.data...)}
 }
 return out
}
func validateSavedRegisters(values map[string]SavedRegister)bool{
 if len(values)>maxBatchRegisters{return false}
 total:=0
 for name,v:=range values{if !validRegisterName(name)||!v.valid(){return false};total+=len(v.Data);if total>maxBatchRegisterBytes{return false}}
 return true
}
