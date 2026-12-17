// Package netns connects a trusted host service to a dedicated Linux
// loopback-only network namespace. Namespace creation and ownership are
// administrator responsibilities; this package never changes host routes.
package netns

import("errors";"fmt";"path/filepath";"strings")
var ErrBoundary=errors.New("isolated network namespace unavailable")
type Ref struct{Path string;Dev,Ino uint64}
func(r Ref)Valid()bool{return filepath.IsAbs(r.Path)&&filepath.Clean(r.Path)==r.Path&&strings.HasPrefix(r.Path,"/run/netns/")&&filepath.Dir(r.Path)=="/run/netns"&&r.Dev!=0&&r.Ino!=0}
func(r Ref)Marker()string{return fmt.Sprintf("net:[%d]",r.Ino)}
