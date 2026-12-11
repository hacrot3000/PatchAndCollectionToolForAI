package commandrequest

// ValidSubmission checks the provider-facing result structure against its
// proposal. It does not grant permission or replace private receipt checking.
func ValidSubmission(req Request,p Submission)bool{
	if req.Validate()!=nil||p.Status!="completed"||len(p.Results)!=len(req.Blocks)||
		(p.UserNote!=""&&!validText(p.UserNote,MaxNoteBytes)){return false}
	for i,r:=range p.Results{
		b:=req.Blocks[i]
		if r.ID!=b.ID||r.Target!=b.Target||r.DurationMS<0||(r.Note!=""&&!validText(r.Note,MaxNoteBytes)){return false}
		switch r.Status{
		case Success,Failed:
			if r.ExitCode==nil||!validText(r.ExecutedScript,MaxScriptBytes)||r.ReviewedScript!=""||
				(r.Status==Success&&*r.ExitCode!=0)||(r.Status==Failed&&*r.ExitCode==0){return false}
		case Unknown,Cancelled,NotStarted:
			if r.ExitCode!=nil||r.ExecutedScript!=""||!validText(r.ReviewedScript,MaxScriptBytes){return false}
		case Rejected:
			if r.ExitCode!=nil||r.ExecutedScript!=""||r.ReviewedScript!=""||r.Console!=nil||
				r.ConsoleOmitted||r.ConsoleRedacted||r.DurationMS!=0{return false}
		default:return false
		}
		if r.ConsoleOmitted&&r.Console!=nil{return false}
		if c:=r.Console;c!=nil{
			if c.TotalLines<0||c.TotalBytes<0||c.ReturnedLines<0||int64(c.ReturnedLines)>c.TotalLines||
				(c.TotalLines!=int64(c.ReturnedLines)&&!c.Truncated)||len(c.Console)>2*MaxConsoleBytes{return false}
			switch c.CaptureMode{case "full","head","tail","head_tail":default:return false}
		}
	}
	return true
}
