//go:build linux

package sharing
import("errors";"os";"path/filepath";"syscall";"bletonfc/vscode_tasks_menu/internal/agentengine/operation")
func lock(root string)(func(),error){
 fd,e:=syscall.Open(filepath.Join(root,".shares.lock"),syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,operation.ErrStorage}
 f:=os.NewFile(uintptr(fd),"share-lock");st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0{f.Close();return nil,operation.ErrStorage}
 if e=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();if errors.Is(e,syscall.EWOULDBLOCK){return nil,operation.ErrBusy};return nil,operation.ErrStorage};return func(){f.Close()},nil
}
