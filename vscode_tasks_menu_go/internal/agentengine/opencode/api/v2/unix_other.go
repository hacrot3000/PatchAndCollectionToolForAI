//go:build !linux

package v2

type UnixEndpoint struct { Path string; PeerPID int; PeerUID uint32 }
func ValidUnixEndpoint(UnixEndpoint)bool{return false}
func NewUnixClient(UnixEndpoint,ExpectedIdentity,RuntimeGuard)(*Client,error){return nil,ErrIdentity}
