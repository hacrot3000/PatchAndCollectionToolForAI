package server

import "encoding/json"

// Shared conversation egress must never reuse provider-side state. Capability
// probes are separate, synthetic and use their own explicitly admitted route.
func agentSharedStatelessPayload(payload []byte) bool {
	var v map[string]json.RawMessage
	if json.Unmarshal(payload,&v)!=nil || v==nil { return false }
	if _,ok:=v["previous_response_id"];ok {return false}
	if _,ok:=v["conversation"];ok {return false}
	if raw,ok:=v["store"];ok {
		var store bool
		if string(raw)!="false" || json.Unmarshal(raw,&store)!=nil || store {return false}
	}
	return true
}
