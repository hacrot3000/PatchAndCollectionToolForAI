//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "strings"
 "testing"
)
func TestCgroupRejectsInvalidBudgetAndUntrustedTree(t *testing.T){
 l:=CgroupLimits{MemoryBytes:512<<20,PIDs:128,CPUQuota:200000}
 if !validCgroupLimits(l){t.Fatal("valid limit")}
 for _,bad:=range []CgroupLimits{{},{MemoryBytes:1<<30,PIDs:1,CPUQuota:10000},{MemoryBytes:1<<30,PIDs:128,CPUQuota:0}}{if validCgroupLimits(bad){t.Fatal("invalid limit",bad)}}
 for _,root:=range []string{"/sys/fs/cgroup",t.TempDir(),"/sys/fs/cgroup/../other"}{if _,e:=OpenCgroups(root,l);e==nil{t.Fatal("untrusted root accepted",root)}}
 i:=LaunchIntent{Key:strings.Repeat("a",64),LaunchID:strings.Repeat("b",32),RuntimeID:"r",Generation:1,Version:"2.5.1",BinarySHA256:strings.Repeat("c",64)}
 n,e:=cgroupName(i);if e!=nil||n!="td-"+i.Key+"-"+i.LaunchID{t.Fatal(n,e)}
 i.LaunchID=strings.Repeat("/",32);if _,e=cgroupName(i);e==nil{t.Fatal("invalid name")}
}
func TestCgroupPopulationEvidenceStrict(t *testing.T){
 for _,tc:=range []struct{raw string;populated,ok bool}{{"populated 1\nfrozen 0",true,true},{"populated 0",false,true},{"frozen 0",false,false},{"populated 2",false,false},{"populated 0\npopulated 1",false,false}}{
  p,e:=parsePopulated(tc.raw);if (e==nil)!=tc.ok||(tc.ok&&p!=tc.populated){t.Fatal(tc,p,e)}
 }
}

func TestCgroupSoleProcessEvidence(t *testing.T){
 for _,tc:=range []struct{raw string;pid int;ok bool}{
  {"123\n",123,true},{"123\n456\n",123,false},{"456",123,false},{"",123,false},
  {"123\n123",123,false},{"0123",123,false},{"123x",123,false},{"0",0,false},
 }{if got:=soleCgroupProcess(tc.raw,tc.pid);got!=tc.ok{t.Fatal(tc,got)}}
}
