package uce

import (
 "fmt"
 "regexp"
)

var repairOperationID=regexp.MustCompile(`^OP(?:R)?[0-9]{1,8}(?:\.[0-9]{1,8})?$`)

// RepairDiagnostic is a bounded, source-free denial advisory, not a
// native receipt or an execution instruction. Unknown opcodes, refs and
// arbitrary error text are deliberately not echoed into provider feedback.
func RepairDiagnostic(e *UCError) string {
 if e==nil{return "UCE_INVALID; submit a complete compact edit"}
 code,hint:=e.Code,"submit a complete compact edit using the advertised grammar"
 switch code {
 case CodeRefExpired,CodeScope,CodeUnseen:hint="targeted native COLLECT; use newly delivered F/H/Q"
 case CodeDrift:hint="refresh targeted native COLLECT; verify literal and range"
 case CodePredecessor:hint="reconcile exact predecessor with native lifecycle; if source changed or is unknown, targeted COLLECT then fresh proposal; no replay"
 case CodeStaleCandidate:hint="mixed snapshot versions; inspect advisory coordinates and submit explicit revised operations with fresh approval"
 case CodeBoundaryEcho:hint="remove duplicated boundary rows or use explicit cp for intentional reuse"
 case CodeSyntaxRegression:hint="verify range, indentation and closers; revise explicit edit"
 case CodeNoChange:hint="desired bytes already match snapshot; verify objective, do not repeat identical edit"
 case CodeConflict:hint="resolve overlap or ambiguous original coordinates"
 case CodeUnsupported:hint="use supported explicit numeric F range or registered capability"
 case CodeBadReference:hint="use exact verified reference from current native catalog"
 case CodeCommandDenied:hint="use an eligible registered X profile"
 case CodeLimit:hint="split into smaller independently valid proposals"
 case CodeSyntax,CodeUnknownOp:
 default:code=CodeSyntax
 }
 out:="code="+string(code)
 if slip,repair:=parserSlipHint(e);slip!=""{out+=" slip="+slip;hint=repair}
 if repairOperationID.MatchString(e.Op){out+=" op="+e.Op
 }else if code==CodeRefExpired||code==CodeUnseen||code==CodeDrift||code==CodePredecessor{
  if ref,ok:=ParseRef(e.Op);ok&&(ref.Kind==RefFile||ref.Kind==RefHandle||ref.Kind==RefSearch||ref.Kind==RefProposal){
   out+=" ref="+ref.String()
   if ref.Kind==RefProposal&&code!=CodePredecessor{hint="use a published P-qualified register or targeted COLLECT"}
  }
 }
 if e.Line>0&&e.Line<=MaxPayloadBytes{out+=fmt.Sprintf(" line=%d",e.Line)}
 return out+" next="+hint+"; no package queued by this rejection"
}
