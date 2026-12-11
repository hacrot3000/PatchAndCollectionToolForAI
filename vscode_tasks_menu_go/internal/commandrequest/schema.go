package commandrequest

// ToolSchema is provider-neutral Responses function metadata. Do not advertise
// this until the manual approval, executor, result review and owner-scoped
// journal are wired end-to-end. The server parser remains authoritative.
func ToolSchema() map[string]any {
	object:=func(required []string,properties map[string]any)map[string]any{
		return map[string]any{"type":"object","additionalProperties":false,"required":required,"properties":properties}
	}
	str:=func(n int)map[string]any{return map[string]any{"type":"string","maxLength":n}}
	enum:=func(values ...string)map[string]any{return map[string]any{"type":"string","enum":values}}
	integer:=func(max int)map[string]any{return map[string]any{"type":"integer","minimum":1,"maximum":max}}
	target:=object([]string{"type"},map[string]any{
		"type":enum("local","ssh"),"profile_id":str(128),
	})
	capture:=object([]string{"mode"},map[string]any{
		"mode":enum("full","head","tail","head_tail"),
		"lines":integer(MaxCaptureLines),"head_lines":integer(MaxCaptureLines),"tail_lines":integer(MaxCaptureLines),
	})
	block:=object([]string{"id","title","target","shell","script","timeout_seconds","capture"},map[string]any{
		"id":str(128),"title":str(500),"target":target,"shell":enum("bash","sh"),
		"script":str(MaxScriptBytes),"timeout_seconds":integer(MaxTimeoutSeconds),"capture":capture,
	})
	params:=object([]string{"title","reason","blocks"},map[string]any{
		"title":str(500),"reason":str(4000),
		"blocks":map[string]any{"type":"array","minItems":1,"maxItems":MaxBlocks,"items":block},
	})
	return map[string]any{"type":"function","name":ToolName,"description":Instructions,"strict":false,"parameters":params}
}
