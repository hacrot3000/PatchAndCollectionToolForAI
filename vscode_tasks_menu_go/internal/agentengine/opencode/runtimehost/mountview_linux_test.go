//go:build linux && (amd64 || arm64)

package runtimehost
import("strings";"testing")
func TestMountViewExactPrivateTopology(t *testing.T){
 v:=MountView{Namespace:"mnt:[123]",Rules:[]MountRule{{"/","0:12","/","tmpfs",true},{"/workspace","8:1","/projects/a","ext4",false}}}
 root:="1 0 0:12 / / ro,nosuid,nodev - tmpfs tmpfs ro\n"
 work:="2 1 8:1 /projects/a /workspace rw,nosuid,nodev - ext4 /dev/sda rw\n"
 if e:=v.check(strings.NewReader(root+work));e!=nil{t.Fatal(e)}
 for _,bad:=range []string{
  strings.Replace(root,"ro,nosuid,nodev","rw,nosuid,nodev",1)+work,
  root+strings.Replace(work,"/projects/a","/projects/b",1),
  root+strings.Replace(work,"rw,nosuid,nodev","rw,nodev",1),
  root+strings.Replace(work," - ext4"," shared:2 - ext4",1),
  root+work+"3 1 8:1 /private /secret rw,nosuid,nodev - ext4 /dev/sda rw\n",
  root+work+work,
 }{if e:=v.check(strings.NewReader(bad));e==nil{t.Fatal("unexpected topology admitted",bad)}}
 v.Rules=append(v.Rules,MountRule{"/proc","0:9","/","proc",true});if v.Validate()==nil{t.Fatal("proc admitted")}
}
func TestMountEscapeStrict(t *testing.T){p,e:=mountUnescape("/a\\040b");if e!=nil||p!="/a b"{t.Fatal(p,e)};if _,e=mountUnescape("/a\\999");e==nil{t.Fatal("unknown escape")}}
