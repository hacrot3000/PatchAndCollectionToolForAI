package commandrequest

import (
 "context"
 "unicode/utf8"
	"errors"
	"strings"
	"sync"
)

const (
	// Two bounded windows per block; allows all eight receipts to fit the
	// private request journal even after JSON escaping.
	MaxConsoleBytes = 128 << 10
	MaxConsoleLineBytes = 16 << 10
)

type ConsoleLine struct {
	Number int64 `json:"number"`
	Text string `json:"text"`
	Clipped bool `json:"clipped,omitempty"`
}

type ConsoleArchive struct {
	Head []ConsoleLine `json:"head"`
	Tail []ConsoleLine `json:"tail"`
	TotalLines int64 `json:"total_lines"`
	TotalBytes int64 `json:"total_bytes"`
}

type ConsoleResult struct {
	Console string `json:"console"`
	TotalLines int64 `json:"total_lines"`
	ReturnedLines int `json:"returned_lines"`
	TotalBytes int64 `json:"total_bytes"`
	Truncated bool `json:"truncated"`
	CaptureMode string `json:"capture_mode"`
}

// Console is a bounded, thread-safe combined stdout/stderr writer. Retain
// independent prefix and suffix windows so changing the projection after
// execution does not require running the script again. An oversized line is
// explicitly marked clipped. This is evidence, not terminal markup or policy.
type Console struct {
	mu sync.Mutex
	head, tail []ConsoleLine
	headBytes, tailBytes int
	headClosed bool
	current []byte
	clipped bool
	totalLines, totalBytes int64
	finished bool
}

func (c *Console) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished { return 0, errors.New("console already finalized") }
	c.totalBytes += int64(len(p))
	for _, b := range p {
		if len(c.current) < MaxConsoleLineBytes {
			c.current = append(c.current,b)
		} else {
			c.clipped = true
		}
		if b == '\n' { c.flush(true) }
	}
	return len(p), nil
}

func (c *Console) flush(terminated bool) {
	c.totalLines++
	// Preserve line separation even if the newline fell outside the retained
	// window. Mark any lossy UTF-8 conversion as a clipped line too.
	raw := string(c.current)
	text := strings.ToValidUTF8(raw, "\uFFFD")
	clipped := c.clipped || text != raw
	if terminated && c.clipped && !strings.HasSuffix(text,"\n") { text += "\n" }
	line := ConsoleLine{Number:c.totalLines,Text:text,Clipped:clipped}
	c.current = c.current[:0]
	c.clipped = false
	n := len(text)+1
	if !c.headClosed && len(c.head)<MaxCaptureLines && c.headBytes+n<=MaxConsoleBytes {
		c.head=append(c.head,line)
		c.headBytes+=n
	} else { c.headClosed=true }
	for len(c.tail)>0 && (len(c.tail)>=MaxCaptureLines || c.tailBytes+n>MaxConsoleBytes) {
		c.tailBytes-=len(c.tail[0].Text)+1
		c.tail[0]=ConsoleLine{}
		c.tail=c.tail[1:]
	}
	c.tail=append(c.tail,line)
	c.tailBytes+=n
}

// Finish must be called only when all writers are done. Repeated calls are
// harmless. No empty phantom line is added after a trailing newline.
func (c *Console) Finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished { return }
	if len(c.current)>0 || c.clipped { c.flush(false) }
	c.finished=true
}

// Snapshot stores bounded private windows independently of the requested
// output projection. The returned archive owns its slices and never aliases
// the writer. Do not serialize this archive to provider or shared views.
func (c *Console) Snapshot() (ConsoleArchive,error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished{return ConsoleArchive{},errors.New("console is still running")}
	return ConsoleArchive{Head:append([]ConsoleLine(nil),c.head...),Tail:append([]ConsoleLine(nil),c.tail...),TotalLines:c.totalLines,TotalBytes:c.totalBytes},nil
}

func (a ConsoleArchive) Validate() error {
	if a.TotalLines<0||a.TotalBytes<0||a.TotalLines>a.TotalBytes{return errors.New("invalid console totals")}
	check:=func(lines []ConsoleLine,start int64)error{
		if len(lines)>MaxCaptureLines||int64(len(lines))>a.TotalLines{return errors.New("invalid console window size")}
		n:=0
		for i,line:=range lines{
			if line.Number!=start+int64(i)||line.Number<1||line.Number>a.TotalLines||len(line.Text)>3*MaxConsoleLineBytes+1||line.Text==""{return errors.New("invalid console window line")}
			if strings.Count(line.Text,"\n")>1||strings.Contains(strings.TrimSuffix(line.Text,"\n"),"\n"){return errors.New("invalid console line boundary")}
			n+=len(line.Text)+1
		}
		if n>MaxConsoleBytes{return errors.New("console window too large")}
		return nil
	}
	if err:=check(a.Head,1);err!=nil{return err}
	if err:=check(a.Tail,a.TotalLines-int64(len(a.Tail))+1);err!=nil{return err}
	if a.TotalLines>0&&(len(a.Head)==0||len(a.Tail)==0){return errors.New("missing console window")}
	if a.TotalLines==0&&a.TotalBytes!=0{return errors.New("inconsistent empty console")}
	for _,line:=range a.Tail{
		if line.Number<=int64(len(a.Head))&&line!=a.Head[line.Number-1]{return errors.New("inconsistent overlapping windows")}
	}
	return nil
}

// Project returns the exact available selected lines, without duplicating
// overlaps. Truncated indicates selection or capture loss.
func (c *Console) Project(spec Capture) (ConsoleResult,error) {
	a,err:=c.Snapshot()
	if err!=nil{return ConsoleResult{},err}
	return a.Project(spec)
}

func (a ConsoleArchive) Project(spec Capture) (ConsoleResult,error) {
	if err:=spec.Validate();err!=nil{return ConsoleResult{},err}
	if err:=a.Validate();err!=nil{return ConsoleResult{},err}
	out:=ConsoleResult{CaptureMode:spec.Mode,TotalLines:a.TotalLines,TotalBytes:a.TotalBytes}
	var b strings.Builder
	last:=int64(0)
	appendLine:=func(line ConsoleLine){
		if line.Number<=last{return}
		b.WriteString(line.Text)
		last=line.Number
		out.ReturnedLines++
		out.Truncated=out.Truncated||line.Clipped
	}
	switch spec.Mode {
	case "full":
		for _,line:=range a.Head {appendLine(line)}
		// A complete short console is represented entirely by head. For a
		// long console, full is a bounded prefix; suffix remains available
		// through tail/head_tail and never masquerades as contiguous output.
	case "head":
		for _,line:=range a.Head {if line.Number<=int64(spec.Lines){appendLine(line)}}
	case "tail":
		for _,line:=range a.Tail {if line.Number>a.TotalLines-int64(spec.Lines){appendLine(line)}}
	case "head_tail":
		for _,line:=range a.Head {if line.Number<=int64(spec.HeadLines){appendLine(line)}}
		for _,line:=range a.Tail {if line.Number>a.TotalLines-int64(spec.TailLines){appendLine(line)}}
	}
	out.Console=b.String()
	out.Truncated=out.Truncated||int64(out.ReturnedLines)!=out.TotalLines
	return out,nil
}


// LiveTail is a private, bounded browser preview, independent of the final
// receipt's capture selection. It never finishes or mutates the writer.
const LiveTailLines=4
const LiveTailLineBytes=2048
type LiveConsoleTail struct{
 Lines []string `json:"lines"`
}
func(c *Console) LiveTail()LiveConsoleTail{
 c.mu.Lock();defer c.mu.Unlock()
 out:=LiveConsoleTail{Lines:make([]string,0,LiveTailLines)}
 partial:=len(c.current)>0||c.clipped
 n:=LiveTailLines;if partial{n--}
 start:=len(c.tail)-n;if start<0{start=0}
 add:=func(text string,clipped bool){
  text=strings.TrimSuffix(strings.TrimSuffix(text,"\n"),"\r")
  if len(text)>LiveTailLineBytes-3{
   text=text[:LiveTailLineBytes-3]
   // Do not split a UTF-8 character at the preview boundary.
   for !utf8.ValidString(text)&&len(text)>0{text=text[:len(text)-1]}
   clipped=true
  }
  if clipped{text+="..."}
  out.Lines=append(out.Lines,text)
 }
 for _,line:=range c.tail[start:]{add(line.Text,line.Clipped)}
 if partial{add(strings.ToValidUTF8(string(c.current),"\uFFFD"),c.clipped)}
 return out
}
func(t LiveConsoleTail) Validate()error{
 if t.Lines==nil||len(t.Lines)>LiveTailLines{return errors.New("invalid live console lines")}
 for _,line:=range t.Lines{if len(line)>LiveTailLineBytes||!utf8.ValidString(line)||strings.ContainsRune(line,'\n'){return errors.New("invalid live console line")}}
 return nil
}

// Only trusted executor adapters attach a console to a context.
type liveConsoleKey struct{}
func WithLiveConsole(ctx context.Context,c *Console)context.Context{
 return context.WithValue(ctx,liveConsoleKey{},c)
}
func liveConsole(ctx context.Context)*Console{
 if c,ok:=ctx.Value(liveConsoleKey{}).(*Console);ok&&c!=nil{return c}
 return &Console{}
}
