package opencode

import (
 "context"
 "encoding/json"
 "strings"
 "strconv"
 "bytes"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

type FormPolicy interface {
 VerifyForms(context.Context,agentengine.Scope,runtimehost.Runtime)error
 AuthorizeForm(context.Context,agentengine.SessionRef,v2.Form,map[string]json.RawMessage)error
}
type FormProjectionPolicy interface{
 ReviewForm(context.Context,agentengine.SessionRef,v2.Form)error
}
var _ agentengine.FormResponder=(*Adapter)(nil)
func(a *Adapter) formEnabled(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)bool{return a.Forms!=nil&&a.Forms.VerifyForms(ctx,s,r)==nil}
// Project only supported controls. Hidden/conditional/external fields require
// a richer UI and are not guessed; native validation remains authoritative.
func projectForm(f v2.Form)(agentengine.Interaction,error){
 digest,e:=operation.Digest(f);if e!=nil{return agentengine.Interaction{},e};out:=agentengine.Interaction{ID:f.ID,Kind:"form",Title:f.Title,Fingerprint:digest};seen:=map[string]bool{}
 for _,raw:=range f.Fields{var field struct{agentengine.FormField;Hidden bool;When []json.RawMessage};if e=json.Unmarshal(raw,&field);e!=nil{return agentengine.Interaction{},v2.ErrProtocol};if field.Key==""||len(field.Key)>128||seen[field.Key]||len(field.Options)>100{return agentengine.Interaction{},v2.ErrProtocol};seen[field.Key]=true
 if field.Hidden||len(field.When)>0{out.Unsupported=true;continue};switch field.Type{case "string","boolean","integer","number","multiselect":out.Fields=append(out.Fields,field.FormField);default:out.Unsupported=true}}
 return out,nil
}
func validateAnswer(form agentengine.Interaction,answer map[string]json.RawMessage)error{
 if form.Unsupported{return agentengine.ErrUnsupported};if answer==nil||len(answer)>100{return agentengine.ErrScope};fields:=map[string]agentengine.FormField{};for _,f:=range form.Fields{fields[f.Key]=f;if _,ok:=answer[f.Key];f.Required&&!ok{return agentengine.ErrScope}}
 for k,raw:=range answer{f,ok:=fields[k];if !ok||len(raw)>32768{return agentengine.ErrScope};raw=bytes.TrimSpace(raw);if len(raw)==0||string(raw)=="null"{return agentengine.ErrScope};allowed:=func(v string)bool{if len(f.Options)==0||f.Custom{return true};for _,opt:=range f.Options{if opt.Value==v{return true}};return false};switch f.Type{case "string":var v string;if raw[0]!='"'||json.Unmarshal(raw,&v)!=nil||!allowed(v){return agentengine.ErrScope};case "boolean":if string(raw)!="true"&&string(raw)!="false"{return agentengine.ErrScope};case "integer":if _,e:=strconv.ParseInt(string(raw),10,64);e!=nil{return agentengine.ErrScope};case "number":if !json.Valid(raw)||(raw[0]!='-'&&(raw[0]<'0'||raw[0]>'9')){return agentengine.ErrScope};if _,e:=strconv.ParseFloat(string(raw),64);e!=nil{return agentengine.ErrScope};case "multiselect":var vals []string;if raw[0]!='['||json.Unmarshal(raw,&vals)!=nil||len(vals)>100{return agentengine.ErrScope};seen:=map[string]bool{};for _,v:=range vals{if !allowed(v)||seen[v]{return agentengine.ErrScope};seen[v]=true};default:return agentengine.ErrUnsupported}}
 payload,e:=json.Marshal(answer);if e!=nil||len(payload)>128<<10{return agentengine.ErrScope};return nil
}
func(a *Adapter) pendingForms(ctx context.Context,ref agentengine.SessionRef,c *v2.Client,loc v2.SessionLocation)([]agentengine.Interaction,error){forms,e:=c.Forms(ctx,ref.ExternalID,loc);if e!=nil{return nil,e};out:=make([]agentengine.Interaction,0,len(forms));for _,f:=range forms{item,e:=projectForm(f);if e!=nil{return nil,e};if policy,ok:=a.Forms.(FormProjectionPolicy);ok{if e:=policy.ReviewForm(ctx,ref,f);e!=nil{item.Title="Restricted form";item.Fields=nil;item.Unsupported=true}};out=append(out,item)};return out,nil}
func(a *Adapter) ReplyForm(ctx context.Context,ref agentengine.SessionRef,d agentengine.FormAnswer)error{
 r,loc,_,e:=a.resolve(ctx,ref,agentengine.ActionForm);if e!=nil{return e};if !a.formEnabled(ctx,ref.Scope,r){return agentengine.ErrUnsupported};if !strings.HasPrefix(d.FormID,"frm_")||len(d.FormID)>128||len(d.Fingerprint)!=64{return agentengine.ErrScope}
 find:=func()(v2.Form,error){forms,e:=r.Client.Forms(ctx,ref.ExternalID,loc);if e!=nil{return v2.Form{},e};for _,f:=range forms{if f.ID!=d.FormID{continue};view,e:=projectForm(f);if e!=nil{return v2.Form{},e};if view.Fingerprint!=d.Fingerprint{return v2.Form{},agentengine.ErrConflict};if e=validateAnswer(view,d.Answer);e!=nil{return v2.Form{},e};return f,nil};return v2.Form{},agentengine.ErrConflict}
 f,e:=find();if e!=nil{return e};if e=a.Forms.AuthorizeForm(ctx,ref,f,d.Answer);e!=nil{return e};digest,e:=operation.Digest(d);if e!=nil{return e};receipt,e:=a.Operations.Do(ctx,ref.Scope,ref.ConversationID,"form:"+d.FormID,"session.form",digest,func()(agentengine.SubmitReceipt,error){rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};if e:=a.authorize(ctx,ref.Scope,agentengine.ActionForm,ref.ConversationID);e!=nil{return rejected,e};f,e:=find();if e!=nil{return rejected,e};if e=a.Forms.AuthorizeForm(ctx,ref,f,d.Answer);e!=nil{return rejected,e};if e=r.Client.ReplyForm(ctx,ref.ExternalID,d.FormID,d.Answer);e!=nil{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},e};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted},nil});if e!=nil{return e};if receipt.Certainty!=agentengine.Accepted{return operation.ErrUnknown};return nil
}
