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

// Shared wire-to-approval normalization. The exact same representation is
// used by admission and durable journal validation; the provider history
// keeps original raw arguments. Only e is accepted on the provider wire.
func NormalizeUCEApprovalArguments(raw string)(string,[]byte,error){
 var payload struct{E string `json:"e"`}
 if len(raw)==0||len(raw)>uce.MaxPayloadBytes+4096||!utf8.ValidString(raw){return "",nil,errors.New("invalid or oversized UCE arguments")}
 dec:=json.NewDecoder(strings.NewReader(raw));dec.DisallowUnknownFields()
 if err:=dec.Decode(&payload);err!=nil{return "",nil,errors.New("invalid UCE function arguments")}
 var trailing any
 if err:=dec.Decode(&trailing);!errors.Is(err,io.EOF){return "",nil,errors.New("UCE function must contain exactly one JSON object")}
 if _,err:=uce.Parse(payload.E);err!=nil{return "",nil,fmt.Errorf("invalid UCE program: %w",err)}
 canonical,err:=json.Marshal(struct{
  Name string `json:"name"`
  E string `json:"e"`
  UCE bool `json:"uce"`
 }{"uce-edit",payload.E,true})
 return payload.E,canonical,err
}
