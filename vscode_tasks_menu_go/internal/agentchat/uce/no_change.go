package uce

import (
 "encoding/json"
 "errors"
)

// provenNoChange is called only after validateResolvedChanges and the
// compiler's empty mutation-target check. Identity ignores proposal IDs,
// reference aliases, wire framing and operation spelling. It binds the
// actual raw unchanged file set and read dependencies in this project.
// It proves virtual equality only, never live source or task completion.
func provenNoChange(opts CompileOptions) error {
 res:=opts.Resolved
 if len(res.Files)==0 {
  return newError(CodeNoChange,0,"","no mutation targets; no package created")
 }
 baselines:=make(map[string]string,len(res.Files))
 for _,c:=range res.Changes {
  if c.Action!="unchanged"{return errors.New("UCE inconsistent no-change target")}
  baselines[c.Path]=res.Files[c.Path].SHA256
 }
 for path,sha:=range res.ReadSources {
  if _,err:=validateRelativePath(path,0);err!=nil{return err}
  if !validDigest(sha){return errors.New("invalid UCE no-change dependency digest")}
  if prior,ok:=baselines[path];ok&&prior!=sha{return errors.New("UCE no-change dependency conflicts with baseline")}
 }
 raw,err:=json.Marshal(struct{
  Version,ProjectKey,ProjectID string
  Files,ReadSources map[string]string
 }{"uce-no-change-1",opts.Identity.Key,opts.Identity.ID,baselines,res.ReadSources})
 if err!=nil{return err}
 e:=newError(CodeNoChange,0,"","virtual result equals original; no mutation package created")
 e.NoChangeSHA256=digestBytes(raw)
 return e
}
