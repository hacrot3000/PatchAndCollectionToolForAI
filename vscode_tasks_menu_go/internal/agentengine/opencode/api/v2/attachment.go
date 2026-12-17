package v2

import (
 "net/url"
 "path/filepath"
 "strings"
)

// NativeFile is the V2 PromptInput.FileAttachment wire shape. The adapter
// constructs it only from a trusted attachment resolver, never user URLs.
type NativeFile struct { URI string `json:"uri"`; Name string `json:"name,omitempty"` }
func validNativeFiles(files []NativeFile)bool{
 if len(files)>16{return false};seen:=map[string]bool{}
 for _,f:=range files{u,e:=url.Parse(f.URI);if e!=nil||u.Scheme!="file"||u.Host!=""||u.User!=nil||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Opaque!=""||!filepath.IsAbs(u.Path)||filepath.Clean(u.Path)!=u.Path||u.Path=="/"||strings.ContainsRune(u.Path,0)||len(f.URI)>8192||len(f.Name)>256||strings.ContainsAny(f.Name,"\x00\r\n")||seen[f.URI]{return false};seen[f.URI]=true}
 return true
}
