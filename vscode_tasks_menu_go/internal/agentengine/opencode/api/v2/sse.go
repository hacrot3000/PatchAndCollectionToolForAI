// Package v2 implements transport primitives for the experimental V2 API.
// API capabilities must be verified against the pinned binary before use.
package v2

import (
 "bufio"
 "errors"
 "io"
 "strings"
)

const MaxEventBytes = 1 << 20
var ErrEventTooLarge = errors.New("opencode SSE event exceeds limit")
var ErrIncompleteEvent = errors.New("opencode SSE stream ended during event")

type Frame struct { Event, ID, Data string }
type Decoder struct { reader *bufio.Reader }
func NewDecoder(r io.Reader) *Decoder { return &Decoder{reader:bufio.NewReaderSize(r,4096)} }

// Next emits only complete SSE frames. Cursor strings are wire metadata, not
// proof that a reconnect can replay events. Reconcile with snapshots on EOF.
func (d *Decoder) Next() (Frame,error) {
 var f Frame;var data strings.Builder;size:=0;hasData:=false
 for {
  line,err:=d.reader.ReadSlice('\n');size+=len(line)
  if size>MaxEventBytes{return Frame{},ErrEventTooLarge}
  if errors.Is(err,bufio.ErrBufferFull) {
   var buf strings.Builder;buf.Write(line)
   for errors.Is(err,bufio.ErrBufferFull){line,err=d.reader.ReadSlice('\n');size+=len(line);if size>MaxEventBytes{return Frame{},ErrEventTooLarge};buf.Write(line)}
   line=[]byte(buf.String())
  }
  if err!=nil {if errors.Is(err,io.EOF)&&(size!=0||hasData){return Frame{},ErrIncompleteEvent};return Frame{},err}
  s:=strings.TrimSuffix(strings.TrimSuffix(string(line),"\n"),"\r")
  if s=="" {if hasData{f.Data=strings.TrimSuffix(data.String(),"\n");return f,nil};f=Frame{};size=0;continue}
  if strings.HasPrefix(s,":"){continue}
  key,val,_:=strings.Cut(s,":");val=strings.TrimPrefix(val," ")
  switch key {case "event":f.Event=val;case "id":if !strings.ContainsRune(val,0){f.ID=val};case "data":hasData=true;data.WriteString(val);data.WriteByte('\n')}
 }
}
