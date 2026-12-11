//go:build !linux && !darwin

package commandrequest

import "os/exec"

// Other platforms are not advertised by the current server capability.
func configureProcessGroup(cmd *exec.Cmd){}
