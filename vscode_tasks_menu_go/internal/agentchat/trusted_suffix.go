package agentchat

import (
 "encoding/json"
 "errors"
 "strings"
)

// The sole trusted suffix is emitted by BuildResponsesRequest after canonical
// history validation. Developer/system roles remain invalid in HistoryItem,
// model output, tool results and canonical journals.
func splitTrustedWireSuffix(input []json.RawMessage)([]json.RawMessage,string,error){
 for i,raw:=range input{
  var role struct{Role string `json:"role"`}
  if json.Unmarshal(raw,&role)!=nil{return nil,"",errors.New("invalid canonical input")}
  if role.Role!="developer"&&role.Role!="system"{continue}
  var item map[string]string
  if role.Role!="developer"||i==0||i!=len(input)-1||json.Unmarshal(raw,&item)!=nil||len(item)!=2||strings.TrimSpace(item["content"])==""||len(item["content"])>maxItemBytes{
   return nil,"",errors.New("invalid trusted developer suffix")
  }
  return input[:i],item["content"],nil
 }
 return input,"",nil
}

// Read a trusted wire-only suffix from a parsed envelope. Validation is
// shared by measurement, hot-switch and recovery without rewriting a
// potentially multi-MiB payload on every diagnostic measurement.
func readTrustedCurrentSuffix(req map[string]json.RawMessage)([]json.RawMessage,string,string,error){
 if _,exists:=req["input"];!exists{return nil,"","",nil}
 var input []json.RawMessage
 if json.Unmarshal(req["input"],&input)!=nil{return nil,"","",errors.New("invalid canonical input")}
 history,suffix,err:=splitTrustedWireSuffix(input)
 if err!=nil{return nil,"","",err}
 if suffix==""{return history,"","",nil}
 var store bool
 if len(req["previous_response_id"])!=0||len(req["conversation"])!=0||(len(req["store"])!=0&&(json.Unmarshal(req["store"],&store)!=nil||store)){return nil,"","",errors.New("trusted suffix requires stateless replay")}
 var instructions string
 if json.Unmarshal(req["instructions"],&instructions)!=nil||strings.TrimSpace(instructions)==""||len(instructions)+len(suffix)>maxInstructionsBytes{return nil,"","",errors.New("invalid trusted instructions")}
 return history,suffix,instructions,nil
}

// TrustedCurrentSuffix is for server-owned, validated provider envelopes,
// not canonical history or arbitrary model/tool output.
func TrustedCurrentSuffix(payload []byte)(string,error){
 var req map[string]json.RawMessage
 if json.Unmarshal(payload,&req)!=nil||req==nil{return "",errors.New("invalid canonical request")}
 _,suffix,_,err:=readTrustedCurrentSuffix(req)
 return suffix,err
}

// InlineTrustedCurrentSuffix preserves the previous standard layout during
// explicit recovery or hot-switch. It is not authorization to replay a request.
// No changes for standard payloads; all ordinary input items stay unchanged.
func InlineTrustedCurrentSuffix(payload []byte)([]byte,error){
 var req map[string]json.RawMessage
 if json.Unmarshal(payload,&req)!=nil||req==nil{return nil,errors.New("invalid canonical request")}
 history,suffix,instructions,err:=readTrustedCurrentSuffix(req)
 if err!=nil{return nil,err}
 if suffix==""{return payload,nil}
 req["instructions"],_=json.Marshal(instructions+suffix)
 req["input"],_=json.Marshal(history)
 b,err:=json.Marshal(req)
 if err!=nil||len(b)>maxRequestBytes{return nil,errors.New("inlined trusted context exceeds limit")}
 return b,nil
}
