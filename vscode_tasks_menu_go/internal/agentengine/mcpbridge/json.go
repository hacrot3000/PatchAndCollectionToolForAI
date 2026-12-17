package mcpbridge
import("bytes";"encoding/json";"io";"unicode/utf8")
// Reject duplicate object keys recursively so authentication, policy and backend
// do not interpret different versions of the same request.
func validJSON(raw []byte)bool{
 if len(raw)==0||!utf8.Valid(raw){return false};d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber()
 var walk func(int)bool;walk=func(depth int)bool{if depth>64{return false};v,e:=d.Token();if e!=nil{return false};delim,ok:=v.(json.Delim);if !ok{return true};switch delim{case '{':seen:=map[string]bool{};for d.More(){k,e:=d.Token();name,ok:=k.(string);if e!=nil||!ok||seen[name]{return false};seen[name]=true;if !walk(depth+1){return false}};case '[':for d.More(){if !walk(depth+1){return false}};default:return false};end,e:=d.Token();return e==nil&&(delim=='{'&&end==json.Delim('}')||delim=='['&&end==json.Delim(']'))}
 if !walk(0){return false};_,e:=d.Token();return e==io.EOF
}
func strict(raw []byte,out any)bool{if !validJSON(raw){return false};d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields();return d.Decode(out)==nil}
