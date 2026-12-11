// Package reviewedshell defines reviewed command proposals. It does not execute
// commands or grant authority. Only a separately authorized broker may do so.
package reviewedshell

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "regexp"
 "strings"
 "unicode/utf8"
)

const (
 ToolName = "taskdeck_reviewed_shell"
 MaxBlocks = 8
 MaxProposalBytes = 256 << 10
 MaxScriptBytes = 24 << 10
 MaxConsoleBytes = 128 << 10
 MaxLines = 10000
 MaxTimeoutSeconds = 600
)

var idPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")
var variablePattern = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,39}$")
var positiveInteger = regexp.MustCompile("^[1-9][0-9]{0,9}$")

type Proposal struct {
 Blocks []Block `json:"blocks"`
}
type Target struct {
 Kind string `json:"kind"`
 ProfileID string `json:"profile_id,omitempty"`
}
type Console struct {
 Mode string `json:"mode"`
 Lines int `json:"lines,omitempty"`
}
type Parameter struct {
 Name string `json:"name"`
 Kind string `json:"kind"`
 FromBlock string `json:"from_block,omitempty"`
 Prompt string `json:"prompt"`
}
type Block struct {
 ID string `json:"id"`
 Title string `json:"title"`
 Reason string `json:"reason"`
 Target Target `json:"target"`
 Script string `json:"script"`
 TimeoutSeconds int `json:"timeout_seconds"`
 Console Console `json:"console"`
 DependsOn []string `json:"depends_on,omitempty"`
 Parameters []Parameter `json:"parameters,omitempty"`
}

func validText(s string, max int) bool {
 return utf8.ValidString(s) && len(s) <= max && !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != ""
}

// Parse validates a bounded, typed proposal. Dependencies must refer to
// earlier blocks, which excludes cycles, self references and unknown IDs.
func Parse(raw string) (Proposal, error) {
 var p Proposal
 if len(raw) > MaxProposalBytes || !utf8.ValidString(raw) {
  return p, errors.New("invalid proposal size or UTF-8")
 }
 d := json.NewDecoder(strings.NewReader(raw))
 d.DisallowUnknownFields()
 if err := d.Decode(&p); err != nil {
  return Proposal{}, fmt.Errorf("invalid shell proposal: %w", err)
 }
 var extra any
 if d.Decode(&extra) != io.EOF {
  return Proposal{}, errors.New("exactly one proposal required")
 }
 if err := p.Validate(); err != nil { return Proposal{}, err }
 return p, nil
}

func (p Proposal) Validate() error {
 if len(p.Blocks) < 1 || len(p.Blocks) > MaxBlocks {
  return errors.New("provide 1-8 blocks")
 }
 seen := map[string]bool{}
 for _, b := range p.Blocks {
  if !idPattern.MatchString(b.ID) || seen[b.ID] ||
   !validText(b.Title, 200) || !validText(b.Reason, 2000) ||
   !validText(b.Script, MaxScriptBytes) {
   return fmt.Errorf("invalid block %q", b.ID)
  }
  switch b.Target.Kind {
  case "local":
   if b.Target.ProfileID != "" { return fmt.Errorf("local block %s cannot select SSH", b.ID) }
  case "ssh":
   if !idPattern.MatchString(b.Target.ProfileID) { return fmt.Errorf("SSH profile ID required for %s", b.ID) }
  default: return fmt.Errorf("unknown target for %s", b.ID)
  }
  if b.TimeoutSeconds < 1 || b.TimeoutSeconds > MaxTimeoutSeconds {
   return fmt.Errorf("invalid timeout for %s", b.ID)
  }
  switch b.Console.Mode {
  case "full":
   if b.Console.Lines != 0 { return fmt.Errorf("full console cannot specify lines for %s", b.ID) }
  case "head", "tail":
   if b.Console.Lines < 1 || b.Console.Lines > MaxLines { return fmt.Errorf("invalid line count for %s", b.ID) }
  default: return fmt.Errorf("unknown console mode for %s", b.ID)
  }
  deps := map[string]bool{}
  for _, dep := range b.DependsOn {
   if !seen[dep] || deps[dep] { return fmt.Errorf("invalid or repeated dependency %q for %s", dep, b.ID) }
   deps[dep] = true
  }
  names := map[string]bool{}
  if len(b.Parameters) > 16 { return fmt.Errorf("too many parameters for %s", b.ID) }
  for _, v := range b.Parameters {
   // V1 supports only explicitly reviewed integer inputs, under a reserved
   // namespace. Arbitrary env names could change shell startup behaviour.
   if !variablePattern.MatchString(v.Name) || !strings.HasPrefix(v.Name, "TD_INPUT_") ||
    names[v.Name] || v.Kind != "positive_integer" || !validText(v.Prompt, 500) ||
    (v.FromBlock != "" && !deps[v.FromBlock]) {
    return fmt.Errorf("invalid parameter in %s", b.ID)
   }
   names[v.Name] = true
  }
  seen[b.ID] = true
 }
 return nil
}

// BindInputs validates values explicitly supplied by the reviewing user.
// Pass them as environment variables to a fixed interpreter, never insert
// them into source text. Caller must check successful dependency receipts.
func BindInputs(b Block, values map[string]string) (map[string]string, error) {
 if len(values) != len(b.Parameters) { return nil, errors.New("all declared inputs are required") }
 result := make(map[string]string, len(values))
 for _, p := range b.Parameters {
  value, ok := values[p.Name]
  if !ok || p.Kind != "positive_integer" || !positiveInteger.MatchString(value) {
   return nil, fmt.Errorf("invalid input %s", p.Name)
  }
  result[p.Name] = value
 }
 return result, nil
}

type DependencyReceipt struct {
 BlockID string `json:"block_id"`
 Status string `json:"status"`
 ReceiptSHA256 string `json:"receipt_sha256"`
}

// Ready is deliberately fail-closed. UNKNOWN, rejected, failed, expired
// and missing receipts never release a dependent command.
func Ready(b Block, receipts map[string]DependencyReceipt) bool {
 for _, id := range b.DependsOn {
  r, ok := receipts[id]
  if !ok || r.BlockID != id || r.Status != "succeeded" || !validDigest(r.ReceiptSHA256) { return false }
 }
 return true
}

func validDigest(v string) bool {
 if len(v) != 64 { return false }
 _, err := hex.DecodeString(v)
 return err == nil && strings.ToLower(v) == v
}

// Binding is server-attested, never copied directly from provider or browser.
// The broker must also re-check live permissions and host/profile revision.
type Binding struct {
 Owner string `json:"owner"`
 ProjectID string `json:"project_id"`
 WorkspaceID string `json:"workspace_id"`
 ConversationID string `json:"conversation_id"`
 CallID string `json:"call_id"`
 ArgumentsSHA256 string `json:"arguments_sha256"`
 TargetSHA256 string `json:"target_sha256"`
}

// ApprovalDigest includes the exact source, resolved target, parameters and
// predecessor receipts. It is NOT a grant, signature, lease or replay guard.
func ApprovalDigest(binding Binding, b Block, values map[string]string, receipts map[string]DependencyReceipt) (string, error) {
 if binding.Owner == "" || binding.ProjectID == "" || binding.WorkspaceID == "" ||
  binding.ConversationID == "" || binding.CallID == "" ||
  !validDigest(binding.ArgumentsSHA256) || !validDigest(binding.TargetSHA256) {
  return "", errors.New("incomplete server execution binding")
 }
 if !Ready(b, receipts) { return "", errors.New("dependencies not satisfied") }
 inputs, err := BindInputs(b, values)
 if err != nil { return "", err }
 deps := make([]DependencyReceipt, 0, len(b.DependsOn))
 for _, id := range b.DependsOn { deps = append(deps, receipts[id]) }
 raw, err := json.Marshal(struct {
  Version int `json:"version"`
  Binding Binding `json:"binding"`
  Block Block `json:"block"`
  Inputs map[string]string `json:"inputs"`
  Dependencies []DependencyReceipt `json:"dependencies"`
 }{1, binding, b, inputs, deps})
 if err != nil { return "", err }
 sum := sha256.Sum256(raw)
 return hex.EncodeToString(sum[:]), nil
}

type ConsolePreview struct {
 Text string `json:"text"`
 TotalLines int `json:"total_lines"`
 SelectedLines int `json:"selected_lines"`
 Truncated bool `json:"truncated"`
}

// SelectConsole selects lines without changing their contents. The caller
// must pass already redacted, bounded capture data. A capture overflow is
// separately propagated so full mode never falsely implies completeness.
func SelectConsole(raw string, c Console, captureOverflow bool) (ConsolePreview, error) {
 if len(raw) > MaxConsoleBytes || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
  return ConsolePreview{}, errors.New("console must be bounded valid text")
 }
 if c.Mode == "full" {
  if c.Lines != 0 { return ConsolePreview{}, errors.New("full console has no line count") }
 } else if (c.Mode != "head" && c.Mode != "tail") || c.Lines < 1 || c.Lines > MaxLines {
  return ConsolePreview{}, errors.New("invalid console selection")
 }
 if raw == "" { return ConsolePreview{Truncated:captureOverflow}, nil }
 lines := strings.SplitAfter(raw, "\n")
 if lines[len(lines)-1] == "" { lines = lines[:len(lines)-1] }
 total := len(lines)
 if c.Mode == "head" && total > c.Lines { lines = lines[:c.Lines] }
 if c.Mode == "tail" && total > c.Lines { lines = lines[total-c.Lines:] }
 return ConsolePreview{Text: strings.Join(lines, ""), TotalLines: total,
  SelectedLines: len(lines), Truncated: captureOverflow || len(lines) != total}, nil
}
