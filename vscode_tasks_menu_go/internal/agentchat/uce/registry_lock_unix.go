//go:build linux || darwin

package uce

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Same stable-inode advisory locking pattern as Agent Store. Not a
// distributed lock and not protection against a hostile same-UID process.
func lockRegistryDir(dir string)(func(),error){
	path:=filepath.Join(dir,".uce-registry.lock")
	f,err:=os.OpenFile(path,os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
	if err!=nil{return nil,err}
	validate:=func()error{
		info,err:=f.Stat();if err!=nil{return err}
		st,ok:=info.Sys().(*syscall.Stat_t)
		named,err:=os.Lstat(path)
		if err!=nil||!ok||st.Nlink!=1||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||!named.Mode().IsRegular()||!os.SameFile(info,named){return errors.New("unsafe UCE registry lock inode")}
		return nil
	}
	if err=validate();err!=nil{f.Close();return nil,err}
	if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX);err!=nil{f.Close();return nil,err}
	done:=func(){_ = syscall.Flock(int(f.Fd()),syscall.LOCK_UN);_ = f.Close()}
	if err=validate();err!=nil{done();return nil,err}
	return done,nil
}
