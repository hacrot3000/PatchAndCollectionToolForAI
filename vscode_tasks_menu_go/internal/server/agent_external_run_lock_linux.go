//go:build linux

package server

import (
 "os"
 "syscall"
)

// Lock the actual private directory inode for the lifetime of the gate.
// Do not use a removable lock file that can be replaced while held.
// All daemon instances must use the same admin-provisioned directory.
func lockExternalRunLedger(root string)(func(),error){
 before,e:=os.Lstat(root);if e!=nil||!before.IsDir()||before.Mode().Perm()&0077!=0{return nil,errExternalRunBusy}
 fd,e:=syscall.Open(root,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return nil,errExternalRunBusy}
 f:=os.NewFile(uintptr(fd),root)
 actual,e:=f.Stat();if e!=nil||!os.SameFile(before,actual){f.Close();return nil,errExternalRunBusy}
 if e=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,errExternalRunBusy}
 after,e:=os.Lstat(root);if e!=nil||!os.SameFile(actual,after){f.Close();return nil,errExternalRunBusy}
 return func(){_ = f.Close()},nil
}
