package commandrequest

import (
 "reflect"
 "strings"
 "testing"
)

func TestLiveConsoleTailWhileWriting(t *testing.T){
 var c Console
 if got:=c.LiveTail();got.Validate()!=nil||len(got.Lines)!=0{t.Fatal("invalid empty preview",got)}
 _,_=c.Write([]byte("one\ntwo\nthree\nfour\nfive\npartial"))
 got:=c.LiveTail()
 if got.Validate()!=nil||!reflect.DeepEqual(got.Lines,[]string{"three","four","five","partial"}){t.Fatalf("wrong live tail: %+v",got)}
 _,_=c.Write([]byte(" rest\nsix\n"))
 got=c.LiveTail()
 if !reflect.DeepEqual(got.Lines,[]string{"four","five","partial rest","six"}){t.Fatal(got)}
 c.Finish()
 archive,err:=c.Snapshot();if err!=nil{t.Fatal(err)}
 final,err:=archive.Project(Capture{Mode:"full"})
 if err!=nil||final.Console!="one\ntwo\nthree\nfour\nfive\npartial rest\nsix\n"{t.Fatal("live preview changed receipt",final,err)}
}

func TestLiveConsoleTailBounds(t *testing.T){
 var c Console
 _,_=c.Write([]byte(strings.Repeat("é",MaxConsoleLineBytes)+"\n"+strings.Repeat("界",MaxConsoleLineBytes)))
 got:=c.LiveTail()
 if got.Validate()!=nil||len(got.Lines)!=2{t.Fatal("invalid bounded preview")}
 for _,line:=range got.Lines{if len(line)>LiveTailLineBytes||!strings.HasSuffix(line,"..."){t.Fatal("line not clipped")}}
}
