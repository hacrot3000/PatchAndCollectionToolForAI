//go:build linux && (amd64 || arm64)

package runtimehost

import(
 "os"
 "path/filepath"
 "strings"
 "syscall"
 "testing"
)
func TestKernelRuntimeIdentityFixture(t *testing.T){
 if os.Getenv("TD_REQUIRE_ROOTFS")!="1"{t.Skip("requires privileged isolated fixture")}
 if os.Geteuid()!=0{t.Fatal("root required")}
 parent:=t.TempDir();if e:=os.Chmod(parent,0700);e!=nil{t.Fatal(e)}
 journal:=t.TempDir();if e:=os.Chmod(journal,0700);e!=nil{t.Fatal(e)}
 scope:=fixtureScope(t.TempDir());l,e:=PrepareLayout(parent,scope);if e!=nil{t.Fatal(e)}
 p,e:=OpenIdentityPool(journal,60001,60002);if e!=nil{t.Fatal(e)}
 i:=LaunchIntent{Key:l.Key,LaunchID:strings.Repeat("a",32),RuntimeID:"r",Generation:1,Version:"2.5.1",BinarySHA256:strings.Repeat("b",64)}
 if e=p.Reserve(i,60001,60001);e!=nil{t.Fatal(e)}
 if e=p.Reserve(i,60001,60001);e!=nil{t.Fatal(e)}
 other:=i;other.LaunchID=strings.Repeat("c",32);if e=p.Reserve(other,60001,60001);e==nil{t.Fatal("UID reused")}
 if e=p.Reserve(i,60002,60001);e==nil{t.Fatal("foreign GID")}
 // Prevent silently adopting existing data. No recursive chown.
 old:=filepath.Join(l.Home,"old");if e=os.WriteFile(old,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 if e=p.PrepareLayoutIdentity(i,l,60001,60001);e==nil{t.Fatal("nonempty root-owned home adopted")}
 if e=os.Remove(old);e!=nil{t.Fatal(e)}
 if e=p.PrepareLayoutIdentity(i,l,60001,60001);e!=nil{t.Fatal(e)}
 if e=p.VerifyLayoutIdentity(i,l,60001,60001);e!=nil{t.Fatal(e)}
 st,e:=os.Stat(l.Workspace);if e!=nil||st.Sys().(*syscall.Stat_t).Uid!=0{t.Fatal("workspace ownership changed",e)}
 if e=os.Chmod(l.Data,0755);e!=nil{t.Fatal(e)};if e=p.VerifyLayoutIdentity(i,l,60001,60001);e==nil{t.Fatal("unsafe mode accepted")}
}
