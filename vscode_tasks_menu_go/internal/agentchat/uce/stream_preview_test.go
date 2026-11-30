package uce

import (
 "context"
 "encoding/json"
 "testing"
)

func TestOMPStreamPreviewWithholdsOpenOperation(t *testing.T){
 ctx:=context.Background()
 for _,raw:=range []string{
  `{"e":"r F1:2\n+incomplete`,
  `{"e":"r F1:2\n+incomplete\n`,
  `{"e":"r F1:2\n+incomplete\u12`,
  `{"other":"d F1:1"}`,
  `{"e":"d F1:1","e":"d F1:2"}`,
 }{
  p:=ProvisionalStreamPreview(ctx,raw,nil)
  if !p.Provisional||p.Ops!=0{t.Fatalf("open/invalid input previewed: %q %+v",raw,p)}
 }
 raw:=`{"e":"r F1:2\n+replacement\nd F1:3\n`
 p:=ProvisionalStreamPreview(ctx,raw,nil)
 if !p.Provisional||p.State!="parsed"||p.Ops!=1{t.Fatalf("closed prefix unavailable: %+v",p)}
 raw=`{"e":"r F1:2\n+replacement\nd F1:3"}`
 p=ProvisionalStreamPreview(ctx,raw,nil)
 if !p.Provisional||p.Ops!=2{t.Fatalf("closed object not previewed provisionally: %+v",p)}
 cancelled,cancel:=context.WithCancel(ctx);cancel()
 if p=ProvisionalStreamPreview(cancelled,raw,nil);p.State!="cancelled"||p.Ops!=0{t.Fatal(p)}
}

func TestOMPStreamPreviewVirtualNoSourceOrAuthority(t *testing.T){
 ref:=Ref{Kind:RefFile,ID:"1"}
 raw:=[]byte("head\nalpha\ntail\n")
 s:=&Snapshot{Ref:ref,Path:"a.txt",Bytes:raw,SHA256:digestBytes(raw),Coverage:Coverage{Full:true,ProofVersion:1,Digest:digestBytes(raw)}}
 loader:=func(r Ref)(*Snapshot,error){return s,nil}
 args,_:=json.Marshal(map[string]string{"e":"r F1:2\n+beta"})
 p:=ProvisionalStreamPreview(context.Background(),string(args),loader)
 if !p.Provisional||p.State!="virtual"||p.Added!=1||p.Removed!=1||p.Counted!=1||string(s.Bytes)!="head\nalpha\ntail\n"{t.Fatalf("bad virtual result: %+v",p)}
 s.Coverage.Full=false
 if p=ProvisionalStreamPreview(context.Background(),string(args),loader);p.State!="snapshot_unavailable"||p.Counted!=0{t.Fatal(p)}
}
