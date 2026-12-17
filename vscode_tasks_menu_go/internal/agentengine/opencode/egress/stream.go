package egress

import (
 "bufio"
 "bytes"
 "context"
 "io"
 "net/http"
)

const maxStreamEvent=1<<20

// Forward complete SSE frames unchanged, only after checking all data lines.
// Partial, malformed or secret-bearing frames are errors, not clean EOF.
func copyStream(ctx context.Context,w http.ResponseWriter,src io.Reader,key string,requireDone ...bool)error{
 r:=bufio.NewReaderSize(src,4096);total:=0;var frame,data []byte;strict:=len(requireDone)>0&&requireDone[0];done:=false
 for{if e:=ctx.Err();e!=nil{return e};var line []byte;for{part,e:=r.ReadSlice('\n');if len(frame)+len(line)+len(part)>maxStreamEvent{return ErrDenied};line=append(line,part...);if e==bufio.ErrBufferFull{continue};if e!=nil&&e!=io.EOF{return e};if e==io.EOF{if len(line)!=0||len(frame)!=0||(strict&&!done){return io.ErrUnexpectedEOF};return nil};break}
 total+=len(line);if total>maxStreamResponse||bytes.Contains(line,[]byte(key)){return ErrDenied};frame=append(frame,line...);trim:=bytes.TrimSuffix(bytes.TrimSuffix(line,[]byte("\n")),[]byte("\r"));if bytes.HasPrefix(trim,[]byte("data:")){value:=trim[5:];if bytes.HasPrefix(value,[]byte(" ")){value=value[1:]};data=append(data,value...);data=append(data,'\n')}
 if len(trim)!=0{continue};if len(data)>0{value:=bytes.TrimSpace(data);if strict&&done&&len(value)>0{return ErrDenied};if bytes.Equal(value,[]byte("[DONE]")){done=true}else if len(value)>0&&containsCredential(value,key){return ErrDenied}}
 if e:=ctx.Err();e!=nil{return e};if _,e:=w.Write(frame);e!=nil{return e};if f,ok:=w.(http.Flusher);ok{f.Flush()};frame=frame[:0];data=data[:0]
 }
}
