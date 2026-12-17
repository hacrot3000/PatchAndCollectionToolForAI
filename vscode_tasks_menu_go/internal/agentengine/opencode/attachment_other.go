//go:build !linux

package opencode

import "os"
func singleLink(os.FileInfo)bool{return false}
