package server

import (
 "context"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestPrivateTemporaryRetentionOnlyExactOldTemp(t *testing.T){
 dir:=t.TempDir()
 if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 now:=time.Now()
 old:=now.Add(-8*24*time.Hour)
 for _,name:=range []string{".package-123",".package-456","package.zip","package.zip.dispatch",".package-not-temp"}{
  path:=filepath.Join(dir,name)
  if e:=os.WriteFile(path,[]byte("bytes"),0600);e!=nil{t.Fatal(e)}
  if name!=".package-456"{if e:=os.Chtimes(path,old,old);e!=nil{t.Fatal(e)}}
 }
 var v privateTempInventory
 v.scan(context.Background(),dir,privateVaultTempName,now.Add(-privateTempRetention))
 if len(v.candidates)!=1||v.candidates[0].name!=".package-123"{t.Fatalf("unexpected candidates: %+v",v.candidates)}
 if e:=removePrivateTemp(v.candidates[0],now.Add(-privateTempRetention));e!=nil{t.Fatal(e)}
 for _,name:=range []string{".package-456","package.zip","package.zip.dispatch",".package-not-temp"}{
  if _,e:=os.Stat(filepath.Join(dir,name));e!=nil{t.Fatal(e)}
 }
}
