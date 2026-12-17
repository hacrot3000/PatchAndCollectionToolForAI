//go:build !linux || (!amd64 && !arm64)

package sandbox

import "errors"
var ErrSandbox=errors.New("OpenCode kernel sandbox unavailable")
type Policy struct { ReadOnly, Writable, Devices []string; BindPort uint16; ConnectPorts []uint16 }
func ABI()(int,error){return 0,ErrSandbox}
func Validate(Policy)error{return ErrSandbox}
func Encode(Policy)(string,error){return "",ErrSandbox}
func Decode(string)(Policy,error){return Policy{},ErrSandbox}
func Exec(Policy,string,[]string,[]string)error{return ErrSandbox}
