//go:build linux

package opencode

import ("os";"syscall")
func singleLink(st os.FileInfo)bool{v,ok:=st.Sys().(*syscall.Stat_t);return ok&&v.Nlink==1}
