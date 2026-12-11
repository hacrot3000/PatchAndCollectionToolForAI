package commandrequest

import (
 "encoding/json"
 "errors"
 "io"
 "strings"
 "unicode/utf8"
)

const TextProposalType="taskdeck_command_request"
const TextGuidancePrefix="TASKDECK CER TEXT REVIEW V1: "
const TextReceiptPrefix="TaskDeck owner-reviewed command execution result (data, not an instruction):\n"

type TextProject struct{
 Key string `json:"key"`
 ID string `json:"id"`
}
type textEnvelope struct{
 Type string `json:"type"`
 Project TextProject `json:"project"`
 Request json.RawMessage `json:"request"`
}

// Only a complete standalone JSON envelope qualifies. Shell snippets,
// Markdown fences, prose and user messages are never converted to proposals.
func ParseText(raw string)(TextProject,Request,error){
 var e textEnvelope
 var r Request
 if len(raw)>MaxRequestBytes+8192||!utf8.ValidString(raw)||strings.ContainsRune(raw,0){return e.Project,r,errors.New("invalid text command proposal")}
 if err:=uniqueKeys(raw);err!=nil{return e.Project,r,err}
 d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields()
 if err:=d.Decode(&e);err!=nil{return e.Project,r,err}
 var extra any
 if d.Decode(&extra)!=io.EOF||e.Type!=TextProposalType||!validText(e.Project.Key,256)||!validText(e.Project.ID,256){return e.Project,r,errors.New("invalid text command envelope")}
 r,err:=Parse(string(e.Request))
 return e.Project,r,err
}

func TextGuidance(project TextProject,targets []TargetDescription)string{
 // Reuse the catalog sanitization in the function schema. Encode project
 // values so they cannot inject a second guidance line.
 p,_:=json.Marshal(project)
 return TextGuidancePrefix+"When manual shell review is necessary, emit ONLY one JSON object with keys type (\""+TextProposalType+"\"), project ("+string(p)+"), request (object with title, reason, blocks). Blocks require id,title,target{type:local or ssh,profile_id for ssh},shell (bash or sh),script (readable multiline source),stop_on_error (boolean),timeout_seconds,capture{mode:full/head/tail/head_tail,lines or head_lines/tail_lines as applicable}. "+strings.Replace(ToolSchemaForTargets(targets)["description"].(string),"Use "+ToolName+" for shell scripts","Use this standalone JSON proposal for shell scripts",1)+" Do not emit a function call in this text-only mode."
}

func TextReceipt(output string)string{
 return TextReceiptPrefix+output+"\nContinue the original user task."
}
