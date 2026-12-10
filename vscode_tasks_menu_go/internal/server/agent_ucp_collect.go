package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
)

func agentUCPCompactCollectEnabled() bool { return !agentLegacyPatchToolEnabled() }

// agentExpandCollectionToolArguments lowers compact {"c":"..."} tool calls to
// native COLLECT JSON before the existing Python validator runs.
func agentExpandCollectionToolArguments(raw string, resolvers ...ucc.PathResolver) (string, error) {
	var opts ucc.ResolveOptions
	if len(resolvers) > 0 {
		opts.Dir = resolvers[0]
	}
	if len(resolvers) > 1 {
		opts.Current = resolvers[1]
	}
	if strings.TrimSpace(raw) == "" {
		return raw, nil
	}
	var envelope map[string]json.RawMessage
	dec := json.NewDecoder(strings.NewReader(raw))
	if err := dec.Decode(&envelope); err != nil {
		return raw, nil
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", errors.New("collection tool arguments must be one JSON object")
	}
	if err:=ucc.ValidateUniqueJSON(raw);err!=nil{return "",fmt.Errorf("invalid collection JSON: %w",err)}
	if _, ok := envelope["actions"]; ok {
		return raw, nil
	}
	cField, ok := envelope["c"]
	if !ok {
		return raw, nil
	}
	if !agentUCPCompactCollectEnabled() {
		return "", errors.New("compact collection field c requires UCP mode")
	}
	for field:=range envelope{
		if field!="c"&&field!="limits"&&field!="ai_context"{return "",fmt.Errorf("unsupported compact collection field %q",field)}
	}
	var compact string
	if err := json.Unmarshal(cField, &compact); err != nil || strings.TrimSpace(compact) == "" {
		return "", errors.New("invalid compact collection field c")
	}
	compiled, err := ucc.CompileRequest(compact)
	if err != nil {
		return "", fmt.Errorf("ucc: %s", ucc.FormatRepairHint(err))
	}
	if opts.Dir != nil || opts.Current != nil {
		compiled, err = ucc.ResolveActionPathsWithOptions(compiled, opts)
		if err != nil {
			return "", err
		}
	}
	var limits map[string]any
	if lim, present := envelope["limits"]; present && len(lim) > 0 {
		if err := json.Unmarshal(lim, &limits); err != nil {
			return "", errors.New("invalid collection limits")
		}
		compiled, err = ucc.MergeLimits(compiled, limits)
		if err != nil {
			return "", err
		}
	}
	if rawContext,present:=envelope["ai_context"];present{
		var syncContext map[string]json.RawMessage
		if json.Unmarshal(rawContext,&syncContext)!=nil||syncContext==nil{return "",errors.New("compact ai_context must be an object")}
		for k,v:=range syncContext{
			if k!="request_full_sync"{return "",fmt.Errorf("unsupported compact ai_context field %q",k)}
			var flag *bool
			if json.Unmarshal(v,&flag)!=nil||flag==nil{return "",errors.New("request_full_sync must be boolean")}
		}
		var body map[string]json.RawMessage
		if err=json.Unmarshal(compiled,&body);err!=nil{return "",err}
		body["ai_context"]=rawContext
		compiled,err=json.Marshal(body)
		if err!=nil{return "",err}
	}
	return string(compiled), nil
}
