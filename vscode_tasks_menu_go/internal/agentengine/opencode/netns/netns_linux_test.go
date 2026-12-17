//go:build linux && (amd64 || arm64)

package netns
import("context";"net";"testing")
func TestNamespaceRefAndLoopbackAdmission(t *testing.T){
 r:=Ref{Path:"/run/netns/td-fixture",Dev:1,Ino:2};if !r.Valid()||r.Marker()!="net:[2]"{t.Fatal(r)}
 for _,p:=range []string{"/proc/self/ns/net","/run/netns/../other","/run/netns/a/b","/tmp/netns"}{bad:=r;bad.Path=p;if bad.Valid(){t.Fatal(p)}}
 called:=false;if e:=Run(context.Background(),Ref{},func()error{called=true;return nil});e==nil||called{t.Fatal("invalid namespace entered")}
 lo:=net.Interface{Name:"lo",Flags:net.FlagUp|net.FlagLoopback}
 addresses:=func(_ net.Interface)([]net.Addr,error){_,n,_:=net.ParseCIDR("127.0.0.1/32");return []net.Addr{n},nil}
 if e:=onlyLoopback([]net.Interface{lo},addresses);e!=nil{t.Fatal(e)}
 if e:=onlyLoopback([]net.Interface{lo,{Name:"eth0"}},addresses);e==nil{t.Fatal("external interface admitted")}
 if e:=onlyLoopback([]net.Interface{{Name:"lo",Flags:net.FlagLoopback}},addresses);e==nil{t.Fatal("down loopback")}
 if _,e:=Pin("/proc/self/ns/net");e==nil{t.Fatal("host namespace accepted")}
}
