//go:build linux && (amd64 || arm64)

package server

import (
 "bytes"
 "context"
 "encoding/json"
 "reflect"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

// LocalExternalControls is an optional administrator-pinned policy. Permission
// allow rules are exact native action/resource pairs, never glob grants or
// a shell-command security boundary. Metadata-bearing requests cannot be
// approved by this restricted UI. Reject remains available.
type LocalExternalControls struct{
 Permissions,Forms,Selection bool
 AllowOnce []LocalExternalPermissionRule
 Agents []string
 Variants map[string][]string
}
type LocalExternalPermissionRule struct{Action string;Resources []string}
type localExternalControls struct{authority *LocalExternalAuthority;dialect *pinnedExternalDialect}
var _ opencode.PermissionPolicy=(*localExternalControls)(nil)
var _ opencode.PermissionProjectionPolicy=(*localExternalControls)(nil)
var _ opencode.FormPolicy=(*localExternalControls)(nil)
var _ opencode.FormProjectionPolicy=(*localExternalControls)(nil)
var _ opencode.SelectionPolicy=(*localExternalControls)(nil)

func exactControlString(s string)bool{
 return s!=""&&len(s)<=4096&&strings.TrimSpace(s)==s&&!strings.ContainsAny(s,"\x00\r\n*?[]")
}
func validateLocalControls(c LocalExternalControls)error{
 if len(c.AllowOnce)>128||len(c.Agents)>2||len(c.Variants)>128||
  !c.Permissions&&len(c.AllowOnce)!=0||!c.Selection&&(len(c.Agents)!=0||len(c.Variants)!=0){return agentengine.ErrScope}
 for _,rule:=range c.AllowOnce{
  if !exactControlString(rule.Action)||len(rule.Action)>256||len(rule.Resources)==0||len(rule.Resources)>100{return agentengine.ErrScope}
  for _,v:=range rule.Resources{if !exactControlString(v){return agentengine.ErrScope}}
 }
 seen:=map[string]bool{}
 for _,agent:=range c.Agents{if (agent!="build"&&agent!="plan")||seen[agent]{return agentengine.ErrScope};seen[agent]=true}
 for model,variants:=range c.Variants{
  if !exactControlString(model)||len(model)>128||len(variants)>16{return agentengine.ErrScope}
  for _,v:=range variants{if !exactControlString(v)||len(v)>128{return agentengine.ErrScope}}
 }
 return nil
}
func newLocalExternalControls(a *LocalExternalAuthority,d *pinnedExternalDialect)(*localExternalControls,error){
 if a==nil||d==nil{return nil,agentengine.ErrDisabled}
 c:=a.profile.Controls
 if e:=validateLocalControls(c);e!=nil{return nil,e}
 if !c.Permissions&&!c.Forms&&!c.Selection{return nil,nil}
 for _,capability:=range []struct{enabled bool;name string}{{c.Permissions,"permission"},{c.Forms,"form"},{c.Selection,"selection"}}{
  if capability.enabled{if e:=d.controlEvidence(capability.name);e!=nil{return nil,e}}
 }
 return &localExternalControls{a,d},nil
}
func(p *localExternalControls) live(ctx context.Context,s agentengine.Scope,capability string)(LocalExternalProfile,egress.ManagedProvider,error){
 if p==nil||p.authority==nil||p.dialect==nil||ctx==nil||ctx.Err()!=nil{return LocalExternalProfile{},egress.ManagedProvider{},agentengine.ErrDisabled}
 current,_,catalog,e:=p.authority.current(ctx)
 if e!=nil||s!=current.scope(p.authority.digest)||!reflect.DeepEqual(current.Controls,p.dialect.profile.Controls){return LocalExternalProfile{},egress.ManagedProvider{},agentengine.ErrScope}
 c:=current.Controls
 if capability=="permission"&&!c.Permissions||capability=="form"&&!c.Forms||capability=="selection"&&!c.Selection{return LocalExternalProfile{},egress.ManagedProvider{},agentengine.ErrDisabled}
 if e=p.dialect.controlEvidence(capability);e!=nil{return LocalExternalProfile{},egress.ManagedProvider{},e}
 return current,catalog,nil
}
func(p *localExternalControls) verify(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime,capability string)error{
 if _,_,e:=p.live(ctx,s,capability);e!=nil{return e};_,_,e:=p.dialect.Verify(ctx,s,r);return e
}
func(p *localExternalControls) VerifyPermissions(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)error{return p.verify(ctx,s,r,"permission")}
func(p *localExternalControls) VerifyForms(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)error{return p.verify(ctx,s,r,"form")}
func(p *localExternalControls) VerifySelection(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)error{return p.verify(ctx,s,r,"selection")}
func(p *localExternalControls) ref(ctx context.Context,ref agentengine.SessionRef,action agentengine.Action,id string)error{
 if p==nil||p.authority==nil||ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||ref.ConversationID==""||
  ref.RuntimeID!=p.authority.profile.RuntimeID||ref.RuntimeGeneration!=p.authority.profile.RuntimeGeneration||id!=ref.ExternalID{return agentengine.ErrScope}
 return p.authority.Authorize(ctx,ref.Scope,action,ref.ConversationID)
}
func emptyControlJSON(v json.RawMessage)bool{
 v=bytes.TrimSpace(v);return len(v)==0||bytes.Equal(v,[]byte("null"))||bytes.Equal(v,[]byte("{}"))||bytes.Equal(v,[]byte("[]"))
}
func localPermissionAllowed(c LocalExternalControls,r v2.PermissionRequest)bool{
 if !c.Permissions||!emptyControlJSON(r.Metadata)||!emptyControlJSON(r.Save)||!emptyControlJSON(r.Source)||!emptyControlJSON(r.Message){return false}
 for _,rule:=range c.AllowOnce{if rule.Action==r.Action&&reflect.DeepEqual(rule.Resources,r.Resources){return true}}
 return false
}
func(p *localExternalControls) ReviewPermission(ctx context.Context,ref agentengine.SessionRef,r v2.PermissionRequest)(bool,error){
 if e:=p.ref(ctx,ref,agentengine.ActionPermission,r.SessionID);e!=nil{return false,e}
 current,_,e:=p.live(ctx,ref.Scope,"permission");if e!=nil{return false,e}
 raw,e:=json.Marshal(r);if e!=nil||len(raw)>128<<10||inspectExternalJSON(ctx,raw)!=nil{return false,agentengine.ErrScope}
 return localPermissionAllowed(current.Controls,r),nil
}
func(p *localExternalControls) AuthorizePermission(ctx context.Context,ref agentengine.SessionRef,r v2.PermissionRequest,allow bool)error{
 if e:=p.ref(ctx,ref,agentengine.ActionPermission,r.SessionID);e!=nil{return e}
 if _,_,e:=p.live(ctx,ref.Scope,"permission");e!=nil{return e}
 if !allow{return nil}
 ok,e:=p.ReviewPermission(ctx,ref,r);if e!=nil{return e};if !ok{return agentengine.ErrScope};return nil
}
func(p *localExternalControls) ReviewForm(ctx context.Context,ref agentengine.SessionRef,f v2.Form)error{
 if e:=p.ref(ctx,ref,agentengine.ActionForm,f.SessionID);e!=nil{return e}
 if _,_,e:=p.live(ctx,ref.Scope,"form");e!=nil{return e}
 if !emptyControlJSON(f.Metadata){return agentengine.ErrUnsupported}
 raw,e:=json.Marshal(f);if e!=nil||len(raw)>128<<10||inspectExternalJSON(ctx,raw)!=nil{return agentengine.ErrScope};return nil
}
func(p *localExternalControls) AuthorizeForm(ctx context.Context,ref agentengine.SessionRef,f v2.Form,answer map[string]json.RawMessage)error{
 if e:=p.ReviewForm(ctx,ref,f);e!=nil{return e}
 raw,e:=json.Marshal(answer);if e!=nil||len(raw)>128<<10||inspectExternalJSON(ctx,raw)!=nil{return agentengine.ErrScope};return nil
}
func localSelectionAllowed(c LocalExternalControls,catalog egress.ManagedProvider,m agentengine.ModelRef,agent string)bool{
 if !c.Selection{return false}
 if agent!=""{found:=false;for _,v:=range c.Agents{if v==agent{found=true}};if !found{return false}}
 if m==(agentengine.ModelRef{}){return agent!=""}
 if m.Provider!=catalog.ProviderID{return false}
 for _,model:=range catalog.Models{
  if model.ID!=m.Model{continue}
  if m.Variant==""{return true}
  for _,v:=range c.Variants[m.Model]{if v==m.Variant{return true}}
 }
 return false
}
func(p *localExternalControls) AuthorizeSelection(ctx context.Context,s agentengine.Scope,id string,m agentengine.ModelRef,agent string)error{
 if p==nil||p.authority==nil{return agentengine.ErrDisabled}
 if e:=p.authority.Authorize(ctx,s,agentengine.ActionSelection,id);e!=nil{return e}
 current,catalog,e:=p.live(ctx,s,"selection");if e!=nil{return e}
 if !localSelectionAllowed(current.Controls,catalog,m,agent){return agentengine.ErrScope};return nil
}

var _ opencode.SelectionOptionPolicy=(*localExternalControls)(nil)
func(p *localExternalControls) SelectionOptions(ctx context.Context,scope agentengine.Scope,id string)(agentengine.SelectionOptions,error){
 empty:=agentengine.SelectionOptions{}
 if p==nil||p.authority==nil{return empty,agentengine.ErrDisabled}
 if e:=p.authority.Authorize(ctx,scope,agentengine.ActionSelection,id);e!=nil{return empty,e}
 current,catalog,e:=p.live(ctx,scope,"selection");if e!=nil{return empty,e}
 return localSelectionOptions(current.Controls,catalog),nil
}
func localSelectionOptions(c LocalExternalControls,catalog egress.ManagedProvider)agentengine.SelectionOptions{
 out:=agentengine.SelectionOptions{Models:[]agentengine.ModelRef{},Agents:[]string{}}
 if !c.Selection{return out}
 seen:=map[agentengine.ModelRef]bool{}
 for _,model:=range catalog.Models{
  for _,variant:=range append([]string{""},c.Variants[model.ID]...){
   m:=agentengine.ModelRef{Provider:catalog.ProviderID,Model:model.ID,Variant:variant}
   if !seen[m]&&localSelectionAllowed(c,catalog,m,""){seen[m]=true;out.Models=append(out.Models,m)}
  }
 }
 for _,agent:=range c.Agents{if localSelectionAllowed(c,catalog,agentengine.ModelRef{},agent){out.Agents=append(out.Agents,agent)}}
 return out
}
