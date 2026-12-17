//go:build !linux

package operation
func lock(string)(func(),error){return nil,ErrStorage}
