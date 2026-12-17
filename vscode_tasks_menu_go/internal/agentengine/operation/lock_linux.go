package operation
import("errors";"os";"syscall")
func lock(path string)(func(),error){fd,e:=syscall.Open(path,syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,ErrStorage};f:=os.NewFile(uintptr(fd),path);st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0{f.Close();return nil,ErrStorage};if e=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();if errors.Is(e,syscall.EWOULDBLOCK){return nil,ErrBusy};return nil,ErrStorage};return func(){f.Close()},nil}
