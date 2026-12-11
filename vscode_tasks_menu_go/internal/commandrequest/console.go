package commandrequest

import (
	"errors"
	"strings"
	"sync"
)

const (
	MaxConsoleBytes = 1 << 20
	MaxConsoleLineBytes = 16 << 10
)

type consoleLine struct {
	number int64
	text string
	clipped bool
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
	head, tail []consoleLine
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
	line := consoleLine{number:c.totalLines,text:text,clipped:clipped}
	c.current = c.current[:0]
	c.clipped = false
	n := len(text)+1
	if !c.headClosed && len(c.head)<MaxCaptureLines && c.headBytes+n<=MaxConsoleBytes {
		c.head=append(c.head,line)
		c.headBytes+=n
	} else { c.headClosed=true }
	for len(c.tail)>0 && (len(c.tail)>=MaxCaptureLines || c.tailBytes+n>MaxConsoleBytes) {
		c.tailBytes-=len(c.tail[0].text)+1
		c.tail[0]=consoleLine{}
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

// Project returns the exact available selected lines, without duplicating
// overlaps. Truncated also indicates deliberate head/tail selection. The
// caller must surface this flag and line counts to the reviewer and provider.
func (c *Console) Project(spec Capture) (ConsoleResult,error) {
	if err:=spec.Validate();err!=nil{return ConsoleResult{},err}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.finished{return ConsoleResult{},errors.New("console is still running")}
	out:=ConsoleResult{CaptureMode:spec.Mode,TotalLines:c.totalLines,TotalBytes:c.totalBytes}
	var b strings.Builder
	last:=int64(0)
	appendLine:=func(line consoleLine){
		if line.number<=last{return}
		b.WriteString(line.text)
		last=line.number
		out.ReturnedLines++
		out.Truncated=out.Truncated||line.clipped
	}
	switch spec.Mode {
	case "full":
		for _,line:=range c.head {appendLine(line)}
		// A complete short console is represented entirely by head. For a
		// long console, full is a bounded prefix; suffix remains available
		// through tail/head_tail and never masquerades as contiguous output.
	case "head":
		for _,line:=range c.head {if line.number<=int64(spec.Lines){appendLine(line)}}
	case "tail":
		for _,line:=range c.tail {if line.number>c.totalLines-int64(spec.Lines){appendLine(line)}}
	case "head_tail":
		for _,line:=range c.head {if line.number<=int64(spec.HeadLines){appendLine(line)}}
		for _,line:=range c.tail {if line.number>c.totalLines-int64(spec.TailLines){appendLine(line)}}
	}
	out.Console=b.String()
	out.Truncated=out.Truncated||int64(out.ReturnedLines)!=out.TotalLines
	return out,nil
}
