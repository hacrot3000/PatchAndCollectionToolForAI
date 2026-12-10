package uce

import (
 "fmt"
 "regexp"
 "strings"
)

var repairOperationID=regexp.MustCompile(`^OP(?:R)?[0-9]{1,8}(?:\.[0-9]{1,8})?$`)

// PredecessorRepairReason exposes only fixed server-owned reason enums.
// Never forward arbitrary validation strings, even if they look like codes.
func PredecessorRepairReason(msg string)string{
 const prefix="exact unchanged retired predecessor required; reason="
 if !strings.HasPrefix(msg,prefix){return ""}
 reason:=strings.TrimPrefix(msg,prefix)
 switch reason{
 case "proposal_identity_or_concurrent_change","exact_ledger_call_unavailable","provider_feedback_unconfirmed_do_not_replay","native_call_identity_mismatch","native_call_still_active","native_transaction_recovery_required","native_history_or_package_unverified","native_handoff_unverified","native_retirement_unconfirmed","mutation_not_proven_unchanged_collect_fresh_source","native_failure_status_not_revision_eligible","exact_receipt_or_cached_outcome_conflict":return reason
 }
 return ""
}

// RepairDiagnostic gives the model a reason and an actionable correction.
// Only fixed server-defined phrases are emitted: never echo raw error text,
// source, unknown opcodes or host paths. Keep the code= prefix for diagnostics.
func RepairDiagnostic(e *UCError) string {
 if e==nil{return "code=UCE_INVALID why=validation detail unavailable next=inspect the current UCE contract; correct only the identified problem; no package queued by this rejection"}
 code:=e.Code
 why,hint:="invalid compact program","correct the indicated program line using taskdeck_ai_manifest name=UCE if needed; reuse verified refs; no new COLLECT needed for syntax"
 switch code {
 case CodeUnseen:
  why="TaskDeck lacks confirmed delivery or covered rows for this snapshot; a visible F/H/Q label alone is insufficient"
  hint="native COLLECT read the target path and exact affected ranges (c: read path 1:40); use the newly returned F/H/Q and original numbered rows; submit a fresh edit; do not reuse the rejected ref or guess an ID"
 case CodeRefExpired:
  why="reference or its immutable artifact is unavailable or expired"
  hint="native COLLECT the same target ranges; replace expired refs with newly returned refs and recalculate coordinates; submit fresh edit"
 case CodeScope:
  why="target is outside permitted reference scope or verified row coverage"
  hint="use refs from this conversation/workspace only; narrow to covered rows or native COLLECT the missing ranges; never bypass scope"
 case CodeDrift:
  why="snapshot proof, exact literal or expected source no longer matches"
  hint="native COLLECT current affected ranges; compare exact source and update old literal, refs and coordinates; do not blindly replay"
 case CodePredecessor:
  why="prior proposal or native outcome does not permit this successor"
  hint="do not resubmit rev against the same P without new verified predecessor evidence; use a fresh independent edit with verified current F refs only if native lifecycle and permissions allow it"
  switch PredecessorRepairReason(e.Msg){
  case "provider_feedback_unconfirmed_do_not_replay":
   why="provider feedback delivery is unknown; native status is a separate fact"
   hint="do not replay provider feedback or revise this P; after a new authorized turn, inspect current native evidence and source; submit a fresh independent proposal only if eligible"
  case "native_call_still_active":
   why="native predecessor is still active"
   hint="do not submit another mutation for this predecessor; wait for authoritative native terminal result"
  case "native_transaction_recovery_required":
   why="native transaction requires recovery"
   hint="stop dependent mutation; use normal native transaction recovery with authorized operator; COLLECT cannot resolve the transaction"
  case "native_retirement_unconfirmed":
   why="exact native retirement is not confirmed by current registry/archive"
   hint="inspect the exact run History and retirement disposition; do not replay, delete arbitrary packages or keep retrying rev; independent source work only if eligible"
  case "mutation_not_proven_unchanged_collect_fresh_source","native_failure_status_not_revision_eligible":
   why="predecessor is not eligible for revision from unchanged source"
   hint="do not use rev for this P; native COLLECT current affected rows, then fresh independent edit with new F refs and normal preflight/approval if allowed"
  case "exact_ledger_call_unavailable","native_call_identity_mismatch","native_history_or_package_unverified","native_handoff_unverified","exact_receipt_or_cached_outcome_conflict","proposal_identity_or_concurrent_change":
   why="exact predecessor identity or native evidence cannot be verified"
   hint="do not keep retrying rev or guess a P; inspect exact receipt if available; targeted fresh COLLECT and independent edit only if native lifecycle permits it"
  }
 case CodeStaleCandidate:
  why="proposal mixes incompatible immutable source versions"
  hint="inspect advisory coordinates against current native COLLECT; submit explicit revised operations with fresh approval"
 case CodeBoundaryEcho:
  why="replacement duplicates neighboring source rows"
  hint="remove duplicated boundary rows or extend the replaced range only within verified coverage; use explicit cp for intentional reuse"
 case CodeSyntaxRegression:
  why="virtual edited source fails supported syntax validation"
  hint="check indicated range, indentation and closers against existing source; revise the edit and reuse valid refs"
 case CodeNoChange:
  why="virtual result is byte-identical to the snapshot; no mutation needed"
  hint="verify objective; if already satisfied continue remaining work; otherwise choose a genuinely different edit; do not repeat"
 case CodeConflict:
  why="operations overlap or conflict on immutable original coordinates"
  hint="merge overlapping edits or use disjoint original-snapshot ranges; earlier operations do not shift coordinates; reuse verified refs"
 case CodeUnsupported:
  why="requested shorthand or capability is not supported for this target"
  hint="use explicit numeric F ranges with r/i/a/d/s for supported text; consult UCE manifest for other capabilities; no new COLLECT unless coverage is missing"
 case CodeBadReference:
  why="missing, malformed or wrong-kind reference"
  hint="use the exact delivered handle of the required kind; select @F or @H for local edits; never invent a ref; COLLECT only if evidence is missing"
 case CodeCommandDenied:
  why="command profile or arguments are not allowed"
  hint="use an eligible registered X profile with allowed arguments and live permission; do not substitute shell or bypass policy"
 case CodeLimit:
  why="program, content or virtual expansion exceeds a protocol limit"
  hint="split into smaller independently valid proposals; after each mutation verify current refs before the next edit"
 case CodeUnknownOp:
  why="opcode is not in the UCE grammar"
  hint="use advertised UCE operations; request taskdeck_ai_manifest name=UCE if needed; reuse verified refs; no new COLLECT needed"
 case CodeSyntax:
 default:
  code=CodeSyntax
 }
 // Disambiguate important fixed internal causes without exposing e.Msg.
 switch {
 case code==CodeUnseen && e.Msg=="historical delivery proof missing; targeted native COLLECT required":
  why="TaskDeck has the F snapshot but no confirmed historical delivery proof (not a syntax failure)"
 case code==CodeUnseen && e.Msg=="no valid delivered range; targeted native COLLECT required":
  why="snapshot has no valid verified delivered row coverage"
 case code==CodeUnseen && e.Msg=="Q reference lacks delivered pinned source snapshots; targeted COLLECT required":
  why="Q search lacks confirmed delivery of its backing F snapshots"
  hint="native COLLECT the matched source ranges; use newly delivered F for explicit edits, or a new complete verified Q for bulk edits"
 case code==CodeUnseen && e.Msg=="H reference lacks confirmed historical delivery":
  why="H handle lacks confirmed historical delivery"
 case code==CodeScope && e.Msg=="reference belongs to another owner/session/workspace":
  why="reference belongs to a different owner, conversation or workspace"
  hint="discard this ref; use a ref delivered in the current scope or native COLLECT the target here"
 case code==CodeScope && (e.Msg=="unseen line range; targeted native COLLECT required"||e.Msg=="line range is outside verified snapshot"||e.Msg=="range escapes H reference"):
  why="requested range is outside verified rows or H span"
  hint="use an F with coverage of every affected row, or native COLLECT just the missing range; use original 1-based inclusive coordinates"
 case code==CodeScope && e.Msg=="whole-file edit needs full verified coverage":
  why="whole-file operation requires full verified coverage"
  hint="use local r/d/s for covered rows or COLLECT the full file before a whole-file edit"
 case code==CodeScope && e.Msg=="whole-file target requires w or delete":
  why="local edit requires an explicit line range"
  hint="add a numeric range or use the documented whole-file operation with full coverage; no new COLLECT if already covered"
 case code==CodeBadReference && e.Msg=="no active @F/@H selection":
  why="local operation has no active reference selection"
  hint="add @ followed by the existing delivered F/H, or include its explicit reference in the operation; no new COLLECT if covered"
 case code==CodeBadReference && e.Msg=="requires a Q reference":
  why="bulk operation requires a verified Q search"
  hint="use a delivered complete Q or explicit local s/r edits on verified F ranges"
 case code==CodeSyntax && e.Msg=="wrong argument count":
  why="opcode has the wrong number of arguments"
 case code==CodeSyntax && e.Msg=="tokens must be separated by one space":
  why="control tokens must be separated by exactly one space"
  hint="fix spaces in the control line only; preserve literal + rows; no new COLLECT needed"
 case code==CodeSyntax && (e.Msg=="invalid range"||e.Msg=="invalid line range"||e.Msg=="line numbers are 1-based"):
  why="invalid line coordinates"
  hint="use positive 1-based inclusive N or N:M with N<=M; reuse verified rows; no new COLLECT if covered"
 }
 out:="code="+string(code)
 if code==CodePredecessor{
  if reason:=PredecessorRepairReason(e.Msg);reason!=""{out+=" reason="+reason}
 }
 if slip,repair:=parserSlipHint(e);slip!=""{
  out+=" slip="+slip
  // Do not overwrite the more specific missing-reference correction.
  if slip!="missing_ref"{
   why=map[string]string{"line_ending":"invalid line ending","indent_header":"indented control line","body_frame":"missing or orphaned literal body","quoted_control":"quoted control token","literal_quote":"malformed quoted literal","control_block":"invalid or incomplete control block","unknown_op":"unsupported opcode"}[slip]
   hint=repair+"; reuse verified refs; no new COLLECT needed for syntax"
  }
 }
 if repairOperationID.MatchString(e.Op){out+=" op="+e.Op
 }else if code==CodeRefExpired||code==CodeUnseen||code==CodeDrift||code==CodePredecessor||code==CodeScope||code==CodeBadReference{
  if ref,ok:=ParseRef(e.Op);ok&&(ref.Kind==RefFile||ref.Kind==RefHandle||ref.Kind==RefSearch||ref.Kind==RefProposal){
   out+=" ref="+ref.String()
   if ref.Kind==RefProposal&&code!=CodePredecessor{hint="use a published P-qualified register in this scope or targeted COLLECT for a fresh independent edit"}
  }
 }
 if e.Line>0&&e.Line<=MaxPayloadBytes{out+=fmt.Sprintf(" line=%d",e.Line)}
 return out+" why="+why+" next="+hint+"; no package queued by this rejection"
}
