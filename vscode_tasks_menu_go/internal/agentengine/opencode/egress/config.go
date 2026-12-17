package egress

import (
 "context"
 "encoding/json"
 "regexp"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// ManagedProvider is a host-curated catalog for the native V2
// OpenAI-compatible chat-completions package. No raw config, custom package,
// upstream credentials, headers, URLs or body overrides are accepted here.
type ModelConfig struct {
 ID, Name string
 Context, Input, Output int
 Tools, Images bool
 ReasoningEfforts []string
}
type ManagedProvider struct {
 ProviderID string
 DefaultModel string
 Models []ModelConfig
}
var providerID=regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var modelID=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)

func(m ManagedProvider) validate(g Grant,port uint16,token string)error{
 if e:=validatePrivate(g,token);e!=nil{return e}
 if !providerID.MatchString(m.ProviderID)||m.ProviderID!=g.ProviderID||g.Route!="/v1/chat/completions"||port<1024||len(m.Models)==0||len(m.Models)>128{return ErrDenied}
 seen:=map[string]bool{}
 for _,v:=range m.Models{
  if !modelID.MatchString(v.ID)||seen[v.ID]||v.Name==""||len(v.Name)>128||strings.ContainsAny(v.Name,"\x00\r\n")||v.Context<=0||v.Context>10000000||v.Input<=0||v.Input>v.Context||v.Output<=0||v.Output>v.Context{return ErrDenied};seen[v.ID]=true
  efforts:=map[string]bool{};for _,s:=range v.ReasoningEfforts{switch s{case "minimal","low","medium","high","xhigh","max","default":default:return ErrDenied};if efforts[s]{return ErrDenied};efforts[s]=true}
 }
 if !seen[m.DefaultModel]{return ErrDenied};return nil
}

// ManagedJSON renders the exact settings intended for the curated runtime's
// /etc/opencode/opencode.json (a per-runtime read-only mount, NOT host /etc).
// The token is deliberately synthetic and visible to the runtime. The actual
// API key never enters this function. The pinned binary must be tested for
// config precedence, effective provider and native capabilities before use.
// Policy is defense in depth; the isolated gateway is the enforcement point.
func(m ManagedProvider) ManagedJSON(g Grant,port uint16,token string)([]byte,error){
 if e:=m.validate(g,port,token);e!=nil{return nil,e}
 models:=map[string]any{}
 for _,v:=range m.Models{
  inputs:=[]string{"text"};if v.Images{inputs=append(inputs,"image")}
  capabilities:=map[string]any{"tools":v.Tools,"input":inputs,"output":[]string{"text"},"freeform":[]string{}}
  if len(v.ReasoningEfforts)>0{capabilities["reasoning"]=map[string]any{"supported":true,"effort":v.ReasoningEfforts}}
  models[v.ID]=map[string]any{"name":v.Name,"capabilities":capabilities,"limit":map[string]int{"context":v.Context,"input":v.Input,"output":v.Output}}
 }
 policy:=[]map[string]string{{"action":"provider.use","resource":"*","effect":"deny"},{"action":"provider.use","resource":m.ProviderID,"effect":"allow"}}
 // No arbitrary extension/integration loading in this initial profile.
 // Trusted specialized MCP/skills may be added by a future typed host
 // configuration; do not grant them implicitly from project files.
 for _,action:=range []string{"integration.connect","mcp.use","plugin.use","websearch.use","experimental.server.pair"}{policy=append(policy,map[string]string{"action":action,"resource":"*","effect":"deny"})}
 config:=map[string]any{"model":m.ProviderID+"/"+m.DefaultModel,"update":"disable","policies":policy,
  "providers":map[string]any{m.ProviderID:map[string]any{"name":m.ProviderID,"package":"@opencode/ai/providers/openai-compatible","settings":map[string]string{"baseURL":"http://127.0.0.1:"+strconv.Itoa(int(port))+"/v1","apiKey":token,"encoding":"none"},"models":models}}}
 raw,e:=json.MarshalIndent(config,"","  ");if e!=nil||len(raw)>256<<10{return nil,ErrDenied};return append(raw,'\n'),nil
}
type modelPolicy struct{ inner Policy; grant Grant; models map[string]bool }
func(p modelPolicy) CheckLive(ctx context.Context,g Grant)error{if g!=p.grant{return ErrDenied};return p.inner.CheckLive(ctx,g)}
func(p modelPolicy) Inspect(ctx context.Context,g Grant,raw []byte)error{
 if g!=p.grant||!safeJSON(raw,""){return ErrDenied}
 var body struct{Model string `json:"model"`}
 if json.Unmarshal(raw,&body)!=nil||!p.models[body.Model]{return ErrDenied}
 return p.inner.Inspect(ctx,g,raw)
}
// RestrictedPolicy constrains the exact upstream model even if project config
// or a tool changes the native provider settings. Inner host policy still
// checks active run, redaction, and all other payload controls.
func(m ManagedProvider) RestrictedPolicy(g Grant,port uint16,token string,inner Policy)(Policy,error){
 if inner==nil{return nil,ErrDenied};if e:=m.validate(g,port,token);e!=nil{return nil,e}
 ids:=map[string]bool{};for _,v:=range m.Models{ids[v.ID]=true}
 return modelPolicy{inner:inner,grant:g,models:ids},nil
}
// ListenConfigured connects the same typed catalog used by ManagedJSON to the
// private listener. Host must install and attest the config before launch;
// this function never starts OpenCode or publishes configuration to disk.
func(m ManagedProvider) ListenConfigured(ctx context.Context,ns netns.Ref,port uint16,g Grant,token string,inner Policy,credentials CredentialBroker)(*PrivateGateway,error){
 policy,e:=m.RestrictedPolicy(g,port,token,inner);if e!=nil{return nil,e}
 return ListenPrivate(ctx,ns,port,g,token,policy,credentials)
}

func(p modelPolicy) BeginRequest(ctx context.Context,g Grant)(context.Context,func(),error){
 if g!=p.grant{return nil,nil,ErrDenied}
 if a,ok:=p.inner.(RequestAdmission);ok{return a.BeginRequest(ctx,g)}
 return ctx,func(){},nil
}

func(p modelPolicy) BeginAttempt(ctx context.Context,g Grant,digest string)(func(AttemptOutcome)error,error){
 if g!=p.grant{return nil,ErrDenied}
 if a,ok:=p.inner.(AttemptJournal);ok{return a.BeginAttempt(ctx,g,digest)}
 return func(AttemptOutcome)error{return nil},nil
}
