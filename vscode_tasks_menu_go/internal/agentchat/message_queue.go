package agentchat

import (
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "time"
 "unicode/utf8"
)

// The queue is independent of Session.Revision: a user can enqueue while a
// provider or native operation owns the turn lease. Only the existing message
// admission commits history and PREPARED. A queue ID is also the request ID.
const MaxMessageQueueEntries = 16
const maxMessageQueueBytes = 10 << 20

type QueuedMessageAttachment struct {
 Name string `json:"name"`
 MIME string `json:"mime"`
 Text string `json:"text"`
}
type QueuedMessage struct {
 ID string `json:"id"`
 Message string `json:"message"`
 Attachments []QueuedMessageAttachment `json:"attachments,omitempty"`
 ProviderID string `json:"provider_id"`
 ModelID string `json:"model_id"`
 ReasoningEffort string `json:"reasoning_effort,omitempty"`
 ConfigVersion string `json:"config_version"`
 CredentialFingerprint string `json:"credential_fingerprint"`
 Priority bool `json:"priority"`
 State string `json:"state"`
 QueuedAt time.Time `json:"queued_at"`
}
type MessageQueue struct {
 Version int `json:"version"`
 Owner string `json:"owner"`
 ProjectID string `json:"project_id"`
 Workspace string `json:"workspace"`
 Revision uint64 `json:"revision"`
 Mode string `json:"mode"`
 Paused bool `json:"paused"`
 Entries []QueuedMessage `json:"entries"`
 Admitted []string `json:"admitted,omitempty"`
}
func ValidQueuedMessageID(id string) bool {
 if !strings.HasPrefix(id,"mq-") || len(id)<12 || len(id)>128 {return false}
 for _,c:=range id {if !(c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||c=='-'||c=='_'){return false}}
 return true
}
func validQueuedMessage(e QueuedMessage) bool {
 if !ValidQueuedMessageID(e.ID)||strings.TrimSpace(e.Message)==""||len(e.Message)>16<<10||
 !utf8.ValidString(e.Message)||strings.ContainsRune(e.Message,0)||len(e.Attachments)>4||
 e.ProviderID==""||len(e.ProviderID)>128||e.ModelID==""||len(e.ModelID)>128||len(e.ReasoningEffort)>32||
 e.ConfigVersion==""||len(e.ConfigVersion)>128||!validSHA256(e.CredentialFingerprint)||e.QueuedAt.IsZero(){return false}
 if e.State!="queued"&&e.State!="dispatching"&&e.State!="blocked"{return false}
 total:=0
 for _,a:=range e.Attachments{
  if strings.TrimSpace(a.Name)==""||len(a.Name)>120||strings.ContainsAny(a.Name,"\x00\r\n")||
   len(a.MIME)>256||!(strings.HasPrefix(a.MIME,"text/")||a.MIME=="application/json"||a.MIME=="")||
   !utf8.ValidString(a.Text)||strings.ContainsRune(a.Text,0)||len(a.Text)>32<<10{return false}
  total+=len(a.Text)
 }
 return total<=64<<10
}
func validMessageQueue(q MessageQueue,x Session)bool{
 if q.Version!=1||q.Owner!=x.Owner||q.ProjectID!=x.ProjectID||q.Workspace!=x.Workspace||
 (q.Mode!="send"&&q.Mode!="queue")||len(q.Entries)>MaxMessageQueueEntries||len(q.Admitted)>128{return false}
 seen:=map[string]bool{}
 for _,id:=range q.Admitted{if !ValidQueuedMessageID(id)||seen[id]{return false};seen[id]=true}
 for _,e:=range q.Entries{if !validQueuedMessage(e)||seen[e.ID]{return false};seen[e.ID]=true}
 return true
}
func(s *Store) messageQueuePath(x Session)string{
 return filepath.Join(s.dir,x.ID+".message-queue."+BodyDigest([]byte(x.Owner))+".json")
}
func(s *Store) readMessageQueueLocked(x Session)(MessageQueue,error){
 q:=MessageQueue{Version:1,Owner:x.Owner,ProjectID:x.ProjectID,Workspace:x.Workspace,Mode:"send",Entries:[]QueuedMessage{}}
 path:=s.messageQueuePath(x)
 info,err:=os.Lstat(path)
 if os.IsNotExist(err){return q,nil}
 if err!=nil{return q,err}
 if !info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()>maxMessageQueueBytes{return q,ErrInvalidSession}
 raw,err:=os.ReadFile(path);if err!=nil{return q,err}
 if err=json.Unmarshal(raw,&q);err!=nil{return q,err}
 if !validMessageQueue(q,x){return q,ErrInvalidSession}
 return q,nil
}
// Admission is proved by canonical request identity, NOT the HTTP result or
// a text match. Retire the queued copy once history owns the message, even if
// provider delivery subsequently fails or becomes UNKNOWN.
func reconcileMessageQueue(q *MessageQueue,x Session)bool{
 admitted:=map[string]bool{}
 if x.LastRequestKey!=""{admitted[x.LastRequestKey]=true}
 for _,h:=range x.History{if h.Type=="user"&&h.UserRequestID!=""{admitted[h.UserRequestID]=true}}
 kept:=make([]QueuedMessage,0,len(q.Entries));changed:=false
 for _,e:=range q.Entries{
  if admitted[e.ID]{q.Admitted=append(q.Admitted,e.ID);changed=true}else{kept=append(kept,e)}
 }
 if changed{q.Entries=kept;if len(q.Admitted)>128{q.Admitted=q.Admitted[len(q.Admitted)-128:]}}
 return changed
}
func(s *Store) writeMessageQueueLocked(x Session,q MessageQueue)error{
 if !validMessageQueue(q,x){return ErrInvalidSession}
 raw,err:=json.Marshal(q);if err!=nil{return err}
 if len(raw)>maxMessageQueueBytes{return errors.New("message queue storage limit")}
 f,err:=os.CreateTemp(s.dir,".agent-message-queue-*");if err!=nil{return err}
 defer os.Remove(f.Name())
 if err=f.Chmod(0600);err!=nil{f.Close();return err}
 if _,err=f.Write(raw);err!=nil{f.Close();return err}
 if err=f.Sync();err!=nil{f.Close();return err}
 if err=f.Close();err!=nil{return err}
 if err=os.Rename(f.Name(),s.messageQueuePath(x));err!=nil{return err}
 return s.syncDirectory()
}
// EditMessageQueue is an owner/project-checked, serialized mutation. It does
// not hold the provider turn lease and never grants provider or tool authority.
// The callback must not call back into Store or perform external I/O.
func(s *Store) EditMessageQueue(id,owner string,edit func(*MessageQueue,Session)(bool,error))(MessageQueue,error){
 var q MessageQueue
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  q,e=s.readMessageQueueLocked(x);if e!=nil{return e}
  changed:=reconcileMessageQueue(&q,x)
  if edit!=nil{
   if x.Archived{return ErrInvalidSession}
   edited,e:=edit(&q,x);if e!=nil{return e};changed=changed||edited
  }
  if changed{q.Revision++;return s.writeMessageQueueLocked(x,q)}
  return nil
 })
 return q,err
}
func(s *Store) GetMessageQueue(id,owner string)(MessageQueue,error){return s.EditMessageQueue(id,owner,nil)}
// Priority is FIFO within each class. Explicit promotion never interrupts a
// claimed request; its lease/receipt must first be reconciled.
func(q *MessageQueue) Insert(e QueuedMessage){
 if !e.Priority{q.Entries=append(q.Entries,e);return}
 i:=0
 for i<len(q.Entries)&&(q.Entries[i].Priority||q.Entries[i].State=="dispatching"){i++}
 q.Entries=append(q.Entries,QueuedMessage{})
 copy(q.Entries[i+1:],q.Entries[i:])
 q.Entries[i]=e
}
func(q MessageQueue) Next() (QueuedMessage,bool){
 if q.Paused||len(q.Entries)==0||q.Entries[0].State!="queued"{return QueuedMessage{},false}
 for _,e:=range q.Entries{if e.State=="dispatching"{return QueuedMessage{},false}}
 return q.Entries[0],true
}

// AdmitMessageQueueTurn closes the race between Stop/promotion and PREPARED.
// The existing canonical journal is the admission receipt; queue retirement
// can be recovered without replay if a process dies between the two files.
func(s *Store) AdmitMessageQueueTurn(x Session,owner string,expectedRevision uint64,queueID string,automatic bool)(Session,error){
 var saved Session
 err:=s.withLock(func()error{
  current,e:=s.readLocked(x.ID);if e!=nil{return e}
  if current.Owner!=owner||!s.matchesProject(current)||current.Revision!=expectedRevision{return ErrStaleRevision}
  q,e:=s.readMessageQueueLocked(current);if e!=nil{return e}
  reconcileMessageQueue(&q,current)
  if queueID!=""{
   if q.Paused||len(q.Entries)==0||q.Entries[0].ID!=queueID||q.Entries[0].State!="dispatching"||x.LastRequestKey!=queueID{return ErrStaleRevision}
  }else if automatic&&!q.Paused&&len(q.Entries)>0{return ErrStaleRevision}
  saved,e=s.saveSessionWithAdmissionLocked(x,expectedRevision,"",nil,owner)
  return e
 })
 return saved,err
}
