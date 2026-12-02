package agentchat

import (
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Fixed, source-free envelope errors let callers distinguish a malformed
// JSON wrapper from a program/reference error. Never echo model arguments.
var (
 ErrUCEEnvelopeSize = errors.New("invalid or oversized UCE arguments")
 ErrUCEEnvelopeObject = errors.New("invalid UCE function arguments")
 ErrUCEEnvelopeField = errors.New("UCE requires exactly one e field")
 ErrUCEEnvelopeString = errors.New("UCE e must be a string")
 ErrUCEEnvelopeTrailing = errors.New("UCE function must contain exactly one JSON object")
)

// Shared wire-to-approval normalization. The exact same representation is
// used by admission and durable journal validation; the provider history
// keeps original raw arguments. Only e is accepted on the provider wire.
func NormalizeUCEApprovalArguments(raw string)(string,[]byte,error){
 var payload struct{E string `json:"e"`}
 if len(raw)==0||len(raw)>uce.MaxPayloadBytes+4096||!utf8.ValidString(raw){return "",nil,ErrUCEEnvelopeSize}
 dec:=json.NewDecoder(strings.NewReader(raw))
 // Decode the exact object shape; struct decoding silently accepts repeated
 // keys and case-insensitive aliases, which are ambiguous to a wire reviewer.
 start,err:=dec.Token()
 if err!=nil||start!=json.Delim('{'){return "",nil,ErrUCEEnvelopeObject}
 key,err:=dec.Token()
 if err!=nil||key!="e"{return "",nil,ErrUCEEnvelopeField}
 var program *string
 if err=dec.Decode(&program);err!=nil||program==nil{return "",nil,ErrUCEEnvelopeString}
 payload.E=*program
 end,err:=dec.Token()
 if err!=nil||end!=json.Delim('}'){return "",nil,ErrUCEEnvelopeField}
 var trailing any
 if err:=dec.Decode(&trailing);!errors.Is(err,io.EOF){return "",nil,ErrUCEEnvelopeTrailing}
 if _,err:=uce.Parse(payload.E);err!=nil{return "",nil,fmt.Errorf("invalid UCE program: %w",err)}
 canonical,err:=json.Marshal(struct{
  Name string `json:"name"`
  E string `json:"e"`
  UCE bool `json:"uce"`
 }{"uce-edit",payload.E,true})
 return payload.E,canonical,err
}

// toolRecordHistorySourceMatches recognizes the canonical provider wire call
// as well as its normalized native approval record. A UCE alias is valid
// only with the same normalized argument binding required by validateSession.
func toolRecordHistorySourceMatches(call ToolCallRecord, item HistoryItem) bool {
 if item.Type!="function_call" || item.CallID!=call.CallID {return false}
 if item.Name==uce.ToolName&&(call.Name=="taskdeck_submit_patch"||(call.Name==uce.ToolName&&call.Status!="rejected")){
  _,canonical,err:=NormalizeUCEApprovalArguments(item.Arguments)
  return err==nil&&call.ArgumentsSHA256==ProviderPayloadDigest(canonical)
 }
 return item.Name==call.Name
}
