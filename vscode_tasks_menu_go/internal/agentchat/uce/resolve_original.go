package uce

// Selective algorithm adaptation of Oh My Pi (MIT), pinned
// fbac17db52765f7e09916c08f9020000ef37a824: hashline/apply.rs
// (bounds and replacement grouping), text.rs (line endings).
// Copyright (c) 2025 Mario Zechner
// Copyright (c) 2025-2026 Can Bölük
// Copyright (c) 2026 Stencil Labs, Inc.
// Notice: docs/taskdeck_ai_agent/upstream/oh-my-pi/LICENSE.
// Unlike upstream, all original byte ranges are fixed and untouched bytes
// are never normalized. This is the existing UCE virtual resolver's backend,
// not a separate execution engine.

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type rawLine struct { start, bodyEnd, end int }

func bomOffset(data []byte) int {
	if bytes.HasPrefix(data, []byte{0xef,0xbb,0xbf}) {return 3}
	return 0
}

func rawLines(data []byte) []rawLine {
	var result []rawLine
	for start:=bomOffset(data);start<len(data); {
		i:=bytes.IndexByte(data[start:],'\n')
		if i<0 { result=append(result,rawLine{start,len(data),len(data)});break }
		end:=start+i+1
		bodyEnd:=end-1
		if bodyEnd>start&&data[bodyEnd-1]=='\r'{bodyEnd--}
		result=append(result,rawLine{start,bodyEnd,end})
		start=end
	}
	return result
}

func lineEOL(data []byte, l rawLine) string {
	if l.end>l.bodyEnd {return string(data[l.bodyEnd:l.end])}
	return ""
}

func preferredEOL(data []byte, lines []rawLine, at int) string {
	if at>=0&&at<len(lines) {if e:=lineEOL(data,lines[at]);e!=""{return e}}
	for _, l:=range lines {if e:=lineEOL(data,l);e!=""{return e}}
	return "\n"
}

type originalEdit struct{start,end int; data []byte; id string; line int; kind OpKind}
type originalPlan struct {
	file *VirtualFile
	edits []originalEdit
	create,remove bool
	fullProof bool
}

func (r *Resolver) resolveOriginal(p *Proposal) (*Resolution,error) {
	out:=&Resolution{Files:map[string]*VirtualFile{},ReadSources:map[string]string{}}
	plans:=map[string]*originalPlan{}
	var active *originalPlan
	registers:=newBatchRegisters()
	total:=0
	fail:=func(op Operation,code ErrorCode,msg string)error{return newError(code,op.Line,op.ID,msg)}
	addBytes:=func(n int)error{
		if n<0 || n>MaxExpansion-total{return newError(CodeLimit,0,"","virtual expansion limit exceeded")}
		total+=n;return nil
	}
	existing:=func(s *Snapshot)(*originalPlan,error){
		if prior:=out.ReadSources[s.Path];prior!=""&&prior!=s.SHA256{return nil,newError(CodeConflict,0,"","reuse source version conflicts with mutation baseline")}
		if v:=plans[s.Path];v!=nil{
			if v.create || v.file.SHA256!=s.SHA256{return nil,newError(CodeConflict,0,"","different snapshot versions or create target for same path")}
			return v,nil
		}
		if err:=addBytes(len(s.Bytes));err!=nil{return nil,err}
		f:=&VirtualFile{Path:s.Path,Original:s.Bytes,SHA256:s.SHA256,EOL:s.EOL,Trailing:s.Trailing}
		v:=&originalPlan{file:f,fullProof:s.Coverage.Full&&s.Coverage.ProofVersion==1&&s.Coverage.Digest==s.SHA256};plans[s.Path]=v;return v,nil
	}
	create:=func(op Operation,path string,data []byte)(*originalPlan,error){
		if _,err:=validateRelativePath(path,op.Line);err!=nil{return nil,err}
		if plans[path]!=nil||out.ReadSources[path]!=""{return nil,fail(op,CodeConflict,"duplicate create or existing target")}
		for _,s:=range r.Files{if s!=nil&&s.Path==path{return nil,fail(op,CodeConflict,"create destination already exists in snapshot")}}
		if err:=addBytes(len(data));err!=nil{return nil,err}
		f:=&VirtualFile{Path:path,Bytes:append([]byte(nil),data...),SHA256:digestBytes(nil),Local:true}
		v:=&originalPlan{file:f,create:true};plans[path]=v;return v,nil
	}
	stage:=func(v *originalPlan,op Operation,start,end int,data []byte)error{
		if v.create||v.remove||start<0||end<start||end>len(v.file.Original){return fail(op,CodeConflict,"invalid original edit range")}
		for _,e:=range v.edits{
			// Two inserts at the same gap, insertion inside a consumed range,
			// or replacement overlap are ambiguous. Adjacent ranges are safe.
			if (start==e.start)||(start<e.end&&e.start<end)||(start==end&&e.start<start&&start<e.end)||(e.start==e.end&&start<e.start&&e.start<end){
				return fail(op,CodeConflict,"overlapping original byte ranges")
			}
		}
		if err:=addBytes(len(data));err!=nil{return err}
		v.edits=append(v.edits,originalEdit{start,end,append([]byte(nil),data...),op.ID,op.Line,op.Kind});return nil
	}
	selectSource:=func(t *Target,op Operation)(*Snapshot,Span,bool,[]byte,error){
		_,span,whole,s,err:=r.resolveTarget(t,op.Line,op.Kind)
		if err!=nil{return nil,Span{},false,nil,err}
		if _,err=validateRelativePath(s.Path,op.Line);err!=nil{return nil,Span{},false,nil,err}
		if prior:=out.ReadSources[s.Path];prior!=""&&prior!=s.SHA256{return nil,Span{},false,nil,fail(op,CodeConflict,"different reuse source versions")}
		if v:=plans[s.Path];v!=nil&&(v.create||v.file.SHA256!=s.SHA256){return nil,Span{},false,nil,fail(op,CodeConflict,"reuse source conflicts with original plan")}
		out.ReadSources[s.Path]=s.SHA256
		if whole{return s,span,true,s.Bytes,nil}
		lines:=rawLines(s.Bytes)
		return s,span,false,s.Bytes[lines[span.Start-1].start:lines[span.End-1].end],nil
	}
	remove:=func(v *originalPlan,op Operation)error{
		if v.create||v.remove||len(v.edits)>0{return fail(op,CodeConflict,"file removal conflicts with another edit")}
		v.remove=true;return nil
	}
	place:=func(op Operation,t *Target,data []byte)error{
		if t==nil||t.Ref.Kind!=RefFile{return fail(op,CodeBadReference,"destination requires F reference")}
		s,err:=r.snapshot(t.Ref);if err!=nil{return err}
		if s.Binaries||!utf8Valid(s.Bytes){return fail(op,CodeUnsupported,"destination is not UTF-8 text")}
		if _,err:=validateRelativePath(s.Path,op.Line);err!=nil{return err}
		lines:=rawLines(s.Bytes)
		var pos,anchor int
		if t.End{
			if !s.Coverage.Full && (len(lines)==0||!covered(s.Coverage,Span{len(lines),len(lines)})){return fail(op,CodeScope,"end gap requires verified final line")}
			pos=len(s.Bytes);anchor=len(lines)-1
		}else{
			if t.After==t.Before||t.Span.Start<1||t.Span.End!=t.Span.Start||t.Span.Start>len(lines)||!covered(s.Coverage,t.Span){return fail(op,CodeScope,"destination gap is not verified")}
			anchor=t.Span.Start-1
			pos=lines[anchor].start
			if t.After{pos=lines[anchor].end}
		}
		if len(data)==0{return fail(op,CodeSyntax,"empty reuse content")}
		// Do not insert a file BOM into the middle of another file.
		if bomOffset(data)!=0{return fail(op,CodeUnsupported,"whole BOM file reuse requires explicit new file")}
		eol:=preferredEOL(s.Bytes,lines,anchor)
		body:=append([]byte(nil),data...)
		if pos>bomOffset(s.Bytes)&&s.Bytes[pos-1]!='\n'{body=append([]byte(eol),body...)}
		if pos<len(s.Bytes)&&!bytes.HasSuffix(body,[]byte("\n")){body=append(body,[]byte(eol)...)}
		v,err:=existing(s);if err!=nil{return err}
		if err=stage(v,op,pos,pos,body);err!=nil{return err}
		out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:s.Path,State:"resolved"})
		return nil
	}

 // One bounded syntax index per immutable reference.
 blockIndexes:=map[Ref][]SyntaxBlock{}
 lowerBlock:=func(t *Target,op Operation,body bool)(*Target,error){
  if t==nil||!t.Block{return t,nil}
  if t.Ref.Kind!=RefFile||t.Whole||t.Span.Start<1||t.Span.Start!=t.Span.End||t.End||(t.Before&&t.After){return nil,fail(op,CodeSyntax,"invalid block anchor")}
  blocks,ok:=blockIndexes[t.Ref]
  if !ok{
   s,err:=r.snapshot(t.Ref);if err!=nil{return nil,err}
   blocks,err=VerifiedSyntaxBlocks(s);if err!=nil{return nil,blockOperationError(op,err)}
   blockIndexes[t.Ref]=blocks
  }
  b,err:=BlockAtOpener(blocks,t.Span.Start);if err!=nil{return nil,blockOperationError(op,err)}
  span:=b.Span
  if body{
   if b.Body.Start<1||b.Body.End<b.Body.Start{return nil,fail(op,CodeUnsupported,"no unambiguous whole-line body; use explicit F range")}
   span=b.Body
  }else if t.Before{span=Span{Start:span.Start,End:span.Start}}else if t.After{span=Span{Start:span.End,End:span.End}}
  next:=*t;next.Block=false;next.Span=span
  return &next,nil
 }
 for _,op:=range p.Ops{
  if op.Kind==OpBody&&(op.Target==nil||!op.Target.Block){return nil,fail(op,CodeUnsupported,"body requires verified block opener")}
  var lowerErr error
  op.Source,lowerErr=lowerBlock(op.Source,op,false);if lowerErr!=nil{return nil,lowerErr}
  op.Target,lowerErr=lowerBlock(op.Target,op,op.Kind==OpBody);if lowerErr!=nil{return nil,lowerErr}
  if op.Kind==OpBody{op.Kind=OpReplace}
  switch op.Kind{
		case OpSelect,OpRev,OpDrop,OpSet,OpAdd:
			return nil,fail(op,CodeSyntax,"unexpanded control operation")
		case OpCreate,OpCompose:
			data:=[]byte(op.Content)
			if op.Content!="" {data=append(data,'\n')}
			v,err:=create(op,op.Path,data);if err!=nil{return nil,err};active=v
			out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:op.Path,State:"created"})
		case OpUse:
			if active==nil{return nil,fail(op,CodeSyntax,"use requires active create/compose")}
			_,_,_,data,err:=selectSource(op.Target,op);if err!=nil{return nil,err}
			if len(active.file.Bytes)>0&&bomOffset(data)>0{return nil,fail(op,CodeUnsupported,"cannot embed BOM")}
			if len(active.file.Bytes)>bomOffset(active.file.Bytes)&&len(data)>0&&!bytes.HasSuffix(active.file.Bytes,[]byte("\n")){return nil,fail(op,CodeConflict,"compose would join unterminated source rows; use an explicit authored replacement or a newline-terminated fragment")}
			if err=addBytes(len(data));err!=nil{return nil,err}
			active.file.Bytes=append(active.file.Bytes,data...)
			out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:active.file.Path,State:"resolved"})
		case OpCut:
			active=nil
			if len(op.Strings)!=1||op.Source==nil{return nil,fail(op,CodeSyntax,"invalid cut register")}
			s,span,whole,data,err:=selectSource(op.Source,op);if err!=nil{return nil,err}
			if whole{return nil,fail(op,CodeScope,"whole-file cut requires mv")}
			if err=registers.capture(op,op.Strings[0],s,span,data);err!=nil{return nil,err}
			v,err:=existing(s);if err!=nil{return nil,err}
			ls:=rawLines(s.Bytes)
			if err=stage(v,op,ls[span.Start-1].start,ls[span.End-1].end,nil);err!=nil{return nil,err}
			out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:s.Path,State:"resolved"})
		case OpKeep:
			active=nil
			if len(op.Strings)!=1{return nil,fail(op,CodeSyntax,"invalid keep register")}
			if err:=registers.keep(op,op.Strings[0]);err!=nil{return nil,err}
		case OpPaste:
			active=nil
			if len(op.Strings)!=1{return nil,fail(op,CodeSyntax,"invalid paste register")}
			var data []byte
			var err error
			var published Ref
			for _,ref:=range op.Refs{if ref.Kind==RefProposal{if published.ID!=""{return nil,fail(op,CodeSyntax,"ambiguous saved register")};published=ref}}
			if published.ID!=""{
				saved,ok:=r.PublishedRegisters[published][op.Strings[0]]
				if !ok||!saved.valid(){return nil,fail(op,CodeRefExpired,"saved register unavailable or not landed; use verified source COLLECT")}
				data=saved.Data
			}else{data,err=registers.paste(op,op.Strings[0]);if err!=nil{return nil,err}}
			if op.Path!=""{
				if _,err=create(op,op.Path,data);err!=nil{return nil,err}
				out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:op.Path,State:"created"})
			}else if err=place(op,op.Target,data);err!=nil{return nil,err}
		case OpCopy,OpMove:
			active=nil
			src:=op.Source
			// Read old persisted v1 quoted-target representation without
			// inventing an insertion direction for old ambiguous records.
			if src==nil&&op.Path!=""{src=op.Target}
			s,span,whole,data,err:=selectSource(src,op);if err!=nil{return nil,err}
			if op.Path!=""{
				if _,err=create(op,op.Path,data);err!=nil{return nil,err}
				out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:op.Path,State:"created"})
			}else if err=place(op,op.Target,data);err!=nil{return nil,err}
			if op.Kind==OpMove{
				v,err:=existing(s);if err!=nil{return nil,err}
				if whole{err=remove(v,op)}else{ls:=rawLines(s.Bytes);err=stage(v,op,ls[span.Start-1].start,ls[span.End-1].end,nil)}
				if err!=nil{return nil,err}
				out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:s.Path,State:"resolved"})
			}
		case OpReplace,OpInsert,OpAfter,OpDelete,OpSubstitute,OpWrite,OpRemove:
			active=nil
			_,span,whole,s,err:=r.resolveTarget(op.Target,op.Line,op.Kind);if err!=nil{return nil,err}
			v,err:=existing(s);if err!=nil{return nil,err}
			ls:=rawLines(s.Bytes)
			if op.Kind==OpRemove{
				if !whole{return nil,fail(op,CodeScope,"remove requires whole F")}
				err=remove(v,op)
			}else if op.Kind==OpWrite{
				if !whole{return nil,fail(op,CodeScope,"write requires whole F")}
				body:=replacementRows(s.Bytes,ls,0,len(ls),op.Content)
				err=stage(v,op,bomOffset(s.Bytes),len(s.Bytes),body)
			}else{
				if len(ls)==0{return nil,fail(op,CodeScope,"no line anchor; use whole-file write")}
				start,end:=ls[span.Start-1].start,ls[span.End-1].end
				eol:=preferredEOL(s.Bytes,ls,span.Start-1)
				switch op.Kind{
				case OpDelete:err=stage(v,op,start,end,nil)
				case OpReplace:
					body:=replacementRows(s.Bytes,ls,span.Start-1,span.End,op.Content)
					err=stage(v,op,start,end,body)
				case OpInsert,OpAfter:
					pos:=start
					if op.Kind==OpAfter{pos=end}
					body:=[]byte(strings.ReplaceAll(op.Content,"\n",eol))
					if pos>bomOffset(s.Bytes)&&s.Bytes[pos-1]!='\n'{body=append([]byte(eol),body...)}else{body=append(body,[]byte(eol)...)}
					err=stage(v,op,pos,pos,body)
				case OpSubstitute:
					if len(op.Strings)!=2||op.Strings[0]==""||strings.ContainsAny(op.Strings[0],"\r\n")||strings.ContainsAny(op.Strings[1],"\r\n"){return nil,fail(op,CodeSyntax,"substitute requires nonempty single-line literal")}
					found:=false
					for n:=span.Start-1;n<span.End;n++{
						l:=ls[n];body:=s.Bytes[l.start:l.bodyEnd]
						index:=bytes.Index(body,[]byte(op.Strings[0]))
						if index>=0{
							if bytes.Count(body,[]byte(op.Strings[0]))!=1{return nil,fail(op,CodeConflict,"ambiguous literal on line")}
							found=true
							if err=stage(v,op,l.start+index,l.start+index+len(op.Strings[0]),[]byte(op.Strings[1]));err!=nil{return nil,err}
						}
					}
					if !found{return nil,fail(op,CodeDrift,"substitution literal not found")}
				}
			}
			if err!=nil{return nil,err}
			out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:s.Path,State:"resolved"})
		case OpBulk,OpBulkRegex:
			active=nil
			if len(op.Refs)!=1||len(op.Strings)!=1{return nil,fail(op,CodeSyntax,"invalid bulk operation")}
			q:=r.Searches[op.Refs[0]]
			if q==nil||!q.Complete||len(q.Files)==0{return nil,fail(op,CodeScope,"search result incomplete or unavailable")}
			var regex *regexp.Regexp
			var err error
			if (op.Kind==OpBulkRegex)!=q.Regex && q.SourceRefs!=nil{return nil,fail(op,CodeScope,"search dialect mismatch")}
			if op.Kind==OpBulkRegex{
				if err=ValidateRegex(q.Pattern);err!=nil{return nil,err}
				regex,err=regexp.Compile(q.Pattern);if err!=nil{return nil,err}
			}else if q.Literal==""{return nil,fail(op,CodeSyntax,"empty search literal")}
			count:=0
			paths:=make([]string,0,len(q.Files));for path:=range q.Files{paths=append(paths,path)};sort.Strings(paths)
			for _,path:=range paths{
				var s *Snapshot
				for ref,c:=range r.Files{
					if c!=nil&&c.Path==path&&(q.SourceRefs==nil||q.SourceRefs[path]==ref){
						verified,e:=r.snapshot(ref);if e!=nil{return nil,e}
						if s!=nil&&s.SHA256!=verified.SHA256{return nil,fail(op,CodeConflict,"ambiguous search snapshot version")};s=verified
					}
				}
				if s==nil||s.Binaries||!utf8Valid(s.Bytes){return nil,fail(op,CodeScope,"bulk target lacks verified snapshot")}
				if _,err=validateRelativePath(path,op.Line);err!=nil{return nil,err}
				v,err:=existing(s);if err!=nil{return nil,err}
				ls:=rawLines(s.Bytes)
				seen:=map[int]bool{}
				for _,span:=range q.Files[path]{
					if span.Start<1||span.End<span.Start||span.End>len(ls)||!covered(s.Coverage,span){return nil,fail(op,CodeScope,"bulk span outside verified coverage")}
					for n:=span.Start-1;n<span.End;n++{
						if seen[n]{continue};seen[n]=true
						l:=ls[n];body:=s.Bytes[l.start:l.bodyEnd]
						var updated []byte
						if regex!=nil{
							matches:=regex.FindAllIndex(body,-1);if len(matches)==0{continue}
							for _,m:=range matches{if m[0]==m[1]{return nil,fail(op,CodeConflict,"empty regex match")}}
							count+=len(matches);updated=regex.ReplaceAll(body,[]byte(op.Strings[0]))
						}else{
							n:=bytes.Count(body,[]byte(q.Literal));if n==0{continue};count+=n;updated=bytes.ReplaceAll(body,[]byte(q.Literal),[]byte(op.Strings[0]))
						}
						if err=stage(v,op,l.start,l.bodyEnd,updated);err!=nil{return nil,err}
					}
				}
				out.Ops=append(out.Ops,ResolvedOp{ID:op.ID,Kind:op.Kind,Path:path,State:"resolved"})
			}
			if count==0{return nil,fail(op,CodeDrift,"search result no longer matches snapshot")}
		default:return nil,fail(op,CodeUnsupported,"unsupported UCE operation; explicit range fallback required")
		}
	}
	if err:=registers.validateComplete();err!=nil{return nil,err}
	out.RegisterExports=registers.exports()
	paths:=make([]string,0,len(plans));for path:=range plans{paths=append(paths,path)};sort.Strings(paths)
	for _,path:=range paths{
		v:=plans[path];f:=v.file;action:="modify"
		if v.create{action="create"}else if v.remove{action="delete";f.Bytes=nil}else{
			sort.Slice(v.edits,func(i,j int)bool{return v.edits[i].start<v.edits[j].start})
			var buf bytes.Buffer;cursor:=0
			for _,edit:=range v.edits{
				if edit.start<cursor{return nil,fmt.Errorf("overlap in original plan")}
				buf.Write(f.Original[cursor:edit.start]);buf.Write(edit.data);cursor=edit.end
			}
			buf.Write(f.Original[cursor:]);f.Bytes=buf.Bytes()
			if bytes.Equal(f.Bytes,f.Original){action="unchanged"}
		}
		if !utf8Valid(f.Bytes){return nil,newError(CodeUnsupported,0,"","invalid UTF-8 result")}
		if action=="modify"&&v.fullProof {
			if err:=guardBoundaryEcho(f,v.edits);err!=nil{return nil,err}
			if err:=guardGoSyntax(f,v.edits);err!=nil{return nil,err}
		}
		if action=="delete"{f.NewSHA=""}else{f.NewSHA=digestBytes(f.Bytes)}
		out.Files[path]=f;out.Changes=append(out.Changes,FileChange{Path:path,Action:action})
	}
	if err:=boundedExpansion(out,0);err!=nil{return nil,err}
	return out,nil
}
