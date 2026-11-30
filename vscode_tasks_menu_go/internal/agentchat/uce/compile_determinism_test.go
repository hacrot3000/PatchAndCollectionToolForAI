package uce

import (
 "bytes"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestNativePackageRecompileKeepsApprovalIdentity(t *testing.T){
 f:=Ref{Kind:RefFile,ID:"1"}
 snap,r:=testSnapshot(f,"before\n");r.Files[f]=snap
 p,e:=Parse("r F1:1\n+after");if e!=nil{t.Fatal(e)}
 res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
 opts:=CompileOptions{Identity:patchtool.ProjectIdentity{Key:"k",ID:"id"},PatchID:"same",ProposalID:"proposal",CallID:"invocation-1",Resolved:res}
 first,e:=Compile(opts);if e!=nil{t.Fatal(e)}
 for i:=0;i<4;i++{next,e:=Compile(opts);if e!=nil||next.SHA256!=first.SHA256||!bytes.Equal(next.Bytes,first.Bytes){t.Fatalf("approval bytes drift: %v",e)}}
 opts.CallID="invocation-2"
 next,e:=Compile(opts);if e!=nil||next.SHA256==first.SHA256{t.Fatalf("different invocation reused package identity: %v",e)}
}
