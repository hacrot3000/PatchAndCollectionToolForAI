package uce

import "strings"

// FramingWarnings derives bounded metadata from the original immutable wire
// program; no persisted IR schema or historical proposal digest changes.
// CRLF is already accepted by uce-1. A single initial UTF-8 BOM is the only
// newly accepted framing. Never trim, repair or infer authored source rows.
func (p *Proposal) FramingWarnings() []string {
 if p==nil{return nil}
 var out []string
 if strings.HasPrefix(p.Original,"\ufeff"){out=append(out,"UCE_FRAME_BOM")}
 if strings.Contains(p.Original,"\r\n"){out=append(out,"UCE_FRAME_CRLF")}
 return out
}

// RawProgramDigest hashes the exact decoded e string, independently of
// the outer JSON arguments digest and the canonical persisted proposal.
func (p *Proposal) RawProgramDigest() string {
 if p==nil{return ""}
 return DigestString(p.Original)
}

// parserSlipHint maps only fixed server-generated error messages to bounded,
// source-free repair classes. Existing rejection receipts can be inspected
// for slip= tags without recording model arguments or new telemetry.
// Unknown diagnostics are never echoed or guessed.
func parserSlipHint(e *UCError)(string,string){
 if e==nil||e.Code!=CodeSyntax&&e.Code!=CodeUnknownOp&&e.Code!=CodeBadReference{return "",""}
 switch e.Msg{
 case "bare carriage return; use LF or CRLF framing":
  return "line_ending","use LF or CRLF; do not change literal source"
 case "operation must start at column 1":
  return "indent_header","start operation at column 1; prefix literal rows with +"
 case "missing + content body; use d for deletion","content block has no owning operation":
  return "body_frame","use + rows under an edit header; use explicit d for deletion"
 case "opcode must be unquoted","reference and range must be unquoted":
  return "quoted_control","use unquoted opcode and handles/ranges; quote literal strings"
 case "unterminated quoted string","invalid JSON quoted string","quotes must enclose a complete JSON string","argument must be a quoted JSON string":
  return "literal_quote","use complete JSON quoted strings"
 case "unterminated compose block","unterminated set/add block","empty revision block","end without set/add/compose block","end takes no arguments","nested revision/control operation","guard must be outside operation blocks":
  return "control_block","complete the explicit block and end; keep guard/check outside"
 case "no active @F/@H selection":
  return "missing_ref","use explicit delivered F/H or @ selection"
 case "unknown opcode":
  return "unknown_op","use advertised UCE opcode; no foreign patch syntax"
 }
 return "",""
}
