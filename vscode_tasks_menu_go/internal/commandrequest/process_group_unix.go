//go:build linux || darwin

package commandrequest

import (
 "errors"
 "os"
 "os/exec"
 "syscall"
)

// On timeout or cancellation kill the admitted shell/client process group,
// not just its immediate PID. Detached or remote descendants remain unknown.
func configureProcessGroup(cmd *exec.Cmd) {
 // Preserve credential dropping and other trusted attributes supplied by
 // an isolated executor; never replace them with a fresh struct.
 if cmd.SysProcAttr==nil{cmd.SysProcAttr=&syscall.SysProcAttr{}}
 cmd.SysProcAttr.Setpgid=true
 cmd.Cancel=func()error{
  if cmd.Process==nil{return os.ErrProcessDone}
  err:=syscall.Kill(-cmd.Process.Pid,syscall.SIGKILL)
  if errors.Is(err,syscall.ESRCH){return os.ErrProcessDone}
  return err
 }
}
