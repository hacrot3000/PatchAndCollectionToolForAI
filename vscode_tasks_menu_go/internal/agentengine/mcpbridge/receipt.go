package mcpbridge
import("encoding/json";"errors";"io";"os";"path/filepath";"bletonfc/vscode_tasks_menu/internal/agentengine";"bletonfc/vscode_tasks_menu/internal/agentengine/operation")

const maxResult=256<<10
type ReceiptStore struct{root string}
type resultRecord struct{Ref agentengine.SessionRef;OperationID,Tool string;Result json.RawMessage}
func OpenReceipts(root string)(*ReceiptStore,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,operation.ErrStorage};real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,operation.ErrStorage};st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,operation.ErrStorage};return &ReceiptStore{root},nil
}
func(s *ReceiptStore) path(ref agentengine.SessionRef,id string)(string,error){if s==nil{return "",operation.ErrStorage};key,e:=operation.Digest(struct{Ref agentengine.SessionRef;ID string}{ref,id});if e!=nil{return "",e};return filepath.Join(s.root,key+".json"),nil}
func(s *ReceiptStore) Put(ref agentengine.SessionRef,id,name string,result []byte)(string,error){
 if len(result)>maxResult||!validJSON(result){return "",operation.ErrStorage};record:=resultRecord{ref,id,name,result};raw,e:=json.Marshal(record);if e!=nil||len(raw)>maxResult+16384{return "",operation.ErrStorage};digest,e:=operation.Digest(record);if e!=nil{return "",e};path,e:=s.path(ref,id);if e!=nil{return "",e};f,e:=os.CreateTemp(s.root,".receipt-");if e!=nil{return "",operation.ErrStorage};defer os.Remove(f.Name());if _,e=f.Write(raw);e!=nil{f.Close();return "",operation.ErrStorage};if e=f.Sync();e!=nil{f.Close();return "",operation.ErrStorage};if e=f.Close();e!=nil{return "",operation.ErrStorage};if e=os.Link(f.Name(),path);e!=nil{if !errors.Is(e,os.ErrExist){return "",operation.ErrStorage};if _,e=s.Get(ref,id,name,digest);e!=nil{return "",e}}
 d,e:=os.Open(s.root);if e!=nil{return "",operation.ErrStorage};defer d.Close();if e=d.Sync();e!=nil{return "",operation.ErrStorage};return digest,nil
}
// read verifies the exact private immutable result file without projecting it.
func(s *ReceiptStore) read(ref agentengine.SessionRef,id,name string,syncFile bool)([]byte,string,error){
 path,e:=s.path(ref,id);if e!=nil{return nil,"",e};st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxResult+16384{return nil,"",operation.ErrStorage};f,e:=os.Open(path);if e!=nil{return nil,"",operation.ErrStorage};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return nil,"",operation.ErrStorage};raw,e:=io.ReadAll(io.LimitReader(f,maxResult+16385));if e!=nil||len(raw)>maxResult+16384{return nil,"",operation.ErrStorage};var record resultRecord;if !strict(raw,&record)||record.Ref!=ref||record.OperationID!=id||record.Tool!=name||len(record.Result)>maxResult||!validJSON(record.Result){return nil,"",operation.ErrStorage};actual,e:=operation.Digest(record);if e!=nil{return nil,"",operation.ErrStorage}
 if syncFile{if e=f.Sync();e!=nil{return nil,"",operation.ErrStorage};d,e:=os.Open(s.root);if e!=nil{return nil,"",operation.ErrStorage};defer d.Close();if e=d.Sync();e!=nil{return nil,"",operation.ErrStorage}}
 return record.Result,actual,nil
}
func(s *ReceiptStore) Get(ref agentengine.SessionRef,id,name,digest string)([]byte,error){
 raw,actual,e:=s.read(ref,id,name,false);if e!=nil{return nil,e};if actual!=digest{return nil,operation.ErrStorage};return raw,nil
}
