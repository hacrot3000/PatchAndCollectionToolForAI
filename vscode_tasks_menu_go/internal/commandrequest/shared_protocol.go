package commandrequest

import (
 "encoding/json"
 "errors"
 "fmt"
 "path/filepath"
 "strings"
)

// Shared CER has a separate, administrator-provisioned trusted executor.
// Scope identity is supplied by TaskDeck, never by a provider or browser.
const SharedProtocolVersion=1
const MaxSharedReceiptBytes=8<<20

type SharedBinding struct{
 Owner string `json:"owner"`
 SharedProjectID string `json:"shared_project_id"`
 ProjectID string `json:"project_id"`
 Workspace string `json:"workspace"`
}
func(b SharedBinding)Validate()error{
 if !strings.HasPrefix(b.Owner,"user:")||!identifier.MatchString(strings.TrimPrefix(b.Owner,"user:"))||
  !identifier.MatchString(b.SharedProjectID)||!identifier.MatchString(b.ProjectID)||
  !filepath.IsAbs(b.Workspace)||filepath.Clean(b.Workspace)!=b.Workspace||b.Workspace=="/"||!validText(b.Workspace,4096){return errors.New("invalid shared command binding")}
 return nil
}
type SharedTarget struct{
 Target Target `json:"target"`
 Label string `json:"label"`
 Name string `json:"name,omitempty"`
 Revision string `json:"revision"`
}
type SharedResolution struct{
 Version int `json:"version"`
 Binding SharedBinding `json:"binding"`
 Generation string `json:"generation"`
 Local SharedTarget `json:"local"`
 SSH []SharedTarget `json:"ssh"`
}
func(r SharedResolution)Validate(b SharedBinding)error{
 if b.Validate()!=nil||r.Version!=SharedProtocolVersion||r.Binding!=b||!identifier.MatchString(r.Generation)||r.Local.Target!=(Target{Type:"local"})||!validText(r.Local.Label,4096)||!identifier.MatchString(r.Local.Revision)||len(r.SSH)>32{return errors.New("invalid shared executor resolution")}
 seen:=map[string]bool{}
 for _,t:=range r.SSH{
  if t.Target.Type!="ssh"||!identifier.MatchString(t.Target.ProfileID)||seen[t.Target.ProfileID]||!validText(t.Label,4096)||!validText(t.Name,128)||!identifier.MatchString(t.Revision){return errors.New("invalid shared SSH resolution")}
  seen[t.Target.ProfileID]=true
 }
 return nil
}
func(r SharedResolution)Target(t Target)(SharedTarget,bool){
 if t==r.Local.Target{return r.Local,true}
 for _,p:=range r.SSH{if p.Target==t{return p,true}}
 return SharedTarget{},false
}
func(b SharedBinding)Matches(s Scope)bool{
 return b.Owner==s.Owner&&b.SharedProjectID==s.SharedProjectID&&b.ProjectID==s.ProjectID&&b.Workspace==s.Workspace
}
type SharedExecution struct{
 Scope Scope `json:"scope"`
 Block Block `json:"block"`
 ApprovalDigest string `json:"approval_digest"`
}
func(e SharedExecution)Validate(r SharedResolution)error{
 t,ok:=r.Target(e.Block.Target)
 if !ok||!r.Binding.Matches(e.Scope)||r.Generation!=e.Scope.Generation||t.Revision!=e.Scope.TargetRevision||t.Label!=e.Scope.TargetLabel{return errors.New("shared target changed")}
 d,err:=ApprovalDigest(e.Scope,e.Block)
 if err!=nil||d!=e.ApprovalDigest{return errors.New("shared approval changed")}
 return nil
}
func(e SharedExecution)Binding()SharedBinding{return SharedBinding{e.Scope.Owner,e.Scope.SharedProjectID,e.Scope.ProjectID,e.Scope.Workspace}}

// A malformed or ambiguous executor reply is not proof of non-execution.
func ValidateSharedReceipt(r ExecutionReceipt,b Block)error{
 switch r.Status{
 case Success:
  if r.ExitCode==nil||*r.ExitCode!=0{return errors.New("invalid success")}
 case Failed:
  if r.ExitCode==nil||*r.ExitCode<=0{return errors.New("invalid failure")}
 case Unknown,NotStarted,Cancelled:
  if r.ExitCode!=nil{return errors.New("invalid uncertain receipt")}
 default:return errors.New("invalid shared receipt state")
 }
 if r.EndedAt.IsZero()||r.StartedAt.IsZero()||r.EndedAt.Before(r.StartedAt)||r.Archive.Validate()!=nil{return errors.New("invalid shared receipt")}
 p,err:=r.Archive.Project(b.Capture);if err!=nil{return err}
 a,_:=json.Marshal(p);z,_:=json.Marshal(r.Console)
 if string(a)!=string(z){return fmt.Errorf("shared console projection differs")}
 if len(r.Diagnostic)>128||strings.ContainsAny(r.Diagnostic,"\x00\r\n"){return errors.New("invalid shared diagnostic")}
 return nil
}
