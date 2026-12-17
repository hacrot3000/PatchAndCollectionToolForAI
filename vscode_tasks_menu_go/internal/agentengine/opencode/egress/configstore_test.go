package egress
import("os";"path/filepath";"strings";"testing")
func TestConfigStoreDurableExactLaunchAndImmutableCatalog(t *testing.T){
 _,_,g:=fixture(t);root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 s,e:=OpenConfigStore(root);if e!=nil{t.Fatal(e)}
 m:=ManagedProvider{ProviderID:g.ProviderID,DefaultModel:"coder",Models:[]ModelConfig{{ID:"coder",Name:"Coder",Context:1000,Input:800,Output:100}}}
 launch:=strings.Repeat("a",32)
 ref,e:=s.Provision(g,launch,m,18081);if e!=nil{t.Fatal(e)}
 s,e=OpenConfigStore(root);if e!=nil{t.Fatal(e)}
 same,e:=s.Provision(g,launch,m,18081);if e!=nil||same!=ref{t.Fatal(same,e)}
 raw,e:=os.ReadFile(ref.Path);if e!=nil||hashBytes(raw)!=ref.SHA256||strings.Contains(string(raw),g.Upstream){t.Fatal(e)}
 st,e:=os.Stat(ref.Path);if e!=nil||st.Mode().Perm()!=0444{t.Fatal(e)}
 other:=m;other.Models=append([]ModelConfig{},m.Models...);other.Models[0].Name="changed"
 if _,e=s.Provision(g,launch,other,18081);e==nil{t.Fatal("changed catalog accepted")}
 if _,e=s.Lookup(g,launch,m,18082);e==nil{t.Fatal("changed port")}
 if e=os.Chmod(ref.Path,0644);e!=nil{t.Fatal(e)}
 if _,e=s.Lookup(g,launch,m,18081);e==nil{t.Fatal("writable config accepted")}
 incomplete:=strings.Repeat("b",32);dir,e:=s.paths(g,incomplete);if e!=nil{t.Fatal(e)}
 if e=os.Mkdir(dir,0700);e!=nil{t.Fatal(e)}
 if _,e=s.Provision(g,incomplete,m,18081);e==nil{t.Fatal("partial provision replaced")}
 if _,e=os.Stat(filepath.Join(dir,"opencode.json"));!os.IsNotExist(e){t.Fatal("created replacement")}
}
