package uce

import (
 "bytes"
 "errors"
)

// Recheck the virtual result at the native package boundary. This is not
// an authorization or live filesystem check: native preflight still owns
// those. Reject inconsistent internal IR rather than emitting a package
// whose target set or raw byte hashes differ from the resolved intent.
func validateResolvedChanges(res *Resolution) error {
 if res==nil || len(res.Files)!=len(res.Changes) {
  return errors.New("UCE inconsistent resolved file set")
 }
 seen:=map[string]bool{}
 for _,change:=range res.Changes {
  if _,err:=validateRelativePath(change.Path,0);err!=nil{return err}
  f:=res.Files[change.Path]
  if seen[change.Path]||f==nil||f.Path!=change.Path {
   return errors.New("UCE duplicate or missing resolved target")
  }
  seen[change.Path]=true
  if !utf8Valid(f.Bytes)||!validDigest(f.SHA256)||digestBytes(f.Original)!=f.SHA256 {
   return errors.New("UCE invalid resolved baseline or text bytes")
  }
  switch change.Action {
  case "create":
   if !f.Local||len(f.Original)!=0||f.NewSHA!=digestBytes(f.Bytes){return errors.New("UCE inconsistent create")}
  case "delete":
   if f.Local||len(f.Bytes)!=0||f.NewSHA!=""{return errors.New("UCE inconsistent delete")}
  case "modify","unchanged":
   if f.Local||f.NewSHA!=digestBytes(f.Bytes)||(bytes.Equal(f.Original,f.Bytes)!=(change.Action=="unchanged")){
    return errors.New("UCE inconsistent resolved modification")
   }
  default:return errors.New("UCE unknown resolved action")
  }
 }
 return boundedExpansion(res,0)
}
