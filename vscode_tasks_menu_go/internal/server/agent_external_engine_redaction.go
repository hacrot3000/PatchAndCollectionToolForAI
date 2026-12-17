package server

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
)

// ExternalRedactionInspector applies the existing TaskDeck scrubber to
// decoded native text rather than changing the wire or rebuilding history.
// This is intentionally reject-only and always enabled. It is best effort,
// not a guarantee that every secret is identifiable. Opaque media is denied
// until a separately verified inspection path exists.
type ExternalRedactionInspector struct{}
var _ ExternalPayloadInspector=ExternalRedactionInspector{}

func(ExternalRedactionInspector)InspectExternalPayload(ctx context.Context,ref agentengine.SessionRef,raw []byte)error{
 if ctx==nil||ctx.Err()!=nil||ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||len(raw)==0||len(raw)>16<<20||!utf8.Valid(raw){return egress.ErrDenied}
 return inspectExternalJSON(ctx,raw)
}

func inspectExternalJSON(ctx context.Context,raw []byte)error{
 d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber()
 budget:=200000
 var walk func(int,string)error
 text:=func(value string)bool{
  if ctx.Err()!=nil||!utf8.ValidString(value)||scrubAIContext(value,len(value)+1)!=value{return false}
  lower:=strings.ToLower(strings.TrimSpace(value))
  // Encoded images/audio/files are opaque to the text scrubber, and remote
  // URLs in media parts may initiate retrieval at the external provider.
  return !strings.HasPrefix(lower,"data:")&&!strings.Contains(value,"-----BEGIN PRIVATE KEY-----")
 }
 sensitive:=func(name string)bool{
  n:=strings.ToLower(strings.NewReplacer("_","","-",""," ","").Replace(name))
  switch n{case "apikey","authorization","password","passwd","pwd","token","accesstoken","refreshtoken","secret","clientsecret","privatekey","cookie","setcookie","sessiontoken":return true}
  return false
 }
 walk=func(depth int,name string)error{
  budget--;if depth>96||budget<0||ctx.Err()!=nil{return egress.ErrDenied}
  token,e:=d.Token();if e!=nil{return egress.ErrDenied}
  switch v:=token.(type){
  case string:
   if sensitive(name)&&v!=""&&v!="[REDACTED]"&&v!="<REDACTED>"{return egress.ErrDenied}
   if !text(v){return egress.ErrDenied}
   // Tool arguments may be JSON encoded as a string. The scrubber alone
   // does not reliably match quoted JSON member names. Recursively inspect
   // complete JSON objects/arrays, within the same depth and token budget.
   trim:=strings.TrimSpace(v)
   if len(trim)>1&&(trim[0]=='{'||trim[0]=='[')&&json.Valid([]byte(trim)){
    previous:=d;d=json.NewDecoder(strings.NewReader(trim));d.UseNumber()
    e=walk(depth+1,"");d=previous;if e!=nil{return e}
   }
   // Native media parts require explicit verified inspection; do not send
   // opaque file data or fetchable references under an uninspected schema.
   if name=="type"{switch v{case "image_url","input_image","input_audio","audio","file","input_file","video","video_url":return egress.ErrDenied}}
  case json.Delim:
   switch v{
   case '{':
    seen:=map[string]bool{}
    for d.More(){
     k,e:=d.Token();key,ok:=k.(string);if e!=nil||!ok||seen[key]||!text(key){return egress.ErrDenied};seen[key]=true
     switch key{case "image_url","input_audio","file_data","audio_url","video_url":return egress.ErrDenied}
     if e=walk(depth+1,key);e!=nil{return e}
    };end,e:=d.Token();if e!=nil||end!=json.Delim('}'){return egress.ErrDenied}
   case '[':
    for d.More(){if e=walk(depth+1,name);e!=nil{return e}}
    end,e:=d.Token();if e!=nil||end!=json.Delim(']'){return egress.ErrDenied}
   default:return egress.ErrDenied
   }
  case json.Number,bool:
   if sensitive(name){return egress.ErrDenied}
  case nil:
  default:return egress.ErrDenied
  };return nil
 }
 if e:=walk(0,"");e!=nil{return e};if _,e:=d.Token();e!=io.EOF{return egress.ErrDenied};return nil
}
