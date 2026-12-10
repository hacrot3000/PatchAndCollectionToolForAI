package agentchat

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// A projection is a compact, checksummed index of exact native observations
// physically present in ONE provider payload. It records no source bytes,
// paths, raw arguments, provider credentials or prompt text. It is NOT an
// ACK or mutation receipt. The Store exposes it as active evidence only after
// the exact attempt returned and its provider run was committed.
type UCEWireReceipt struct {
	CallID            string `json:"call_id"`
	ObservationSHA256 string `json:"observation_sha256"`
	CatalogSHA256     string `json:"catalog_sha256"`
}

type UCEWireProjection struct {
	Version       int              `json:"version"`
	RunID         string           `json:"run_id"`
	Attempt       uint64           `json:"attempt"`
	PayloadSHA256 string           `json:"payload_sha256"`
	Receipts      []UCEWireReceipt `json:"receipts"`
	SHA256        string           `json:"sha256"`
}

const maxUCEWireReceipts = uce.MaxWireDeliveryReceipts

func uceWireDigest(p UCEWireProjection) string {
	p.SHA256 = ""
	b, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return ProviderPayloadDigest(b)
}

func validUCEWireProjection(p *UCEWireProjection, runID string, a ProviderAttempt) bool {
	if p == nil || p.Version != 1 || p.RunID != runID || p.Attempt != a.Attempt || p.PayloadSHA256 != a.PayloadSHA256 ||
		len(p.Receipts) == 0 || len(p.Receipts) > maxUCEWireReceipts || p.SHA256 != uceWireDigest(*p) {
		return false
	}
	last := ""
	for _, v := range p.Receipts {
		if v.CallID == "" || len(v.CallID) > 256 || v.CallID <= last || !validGuardDigest(v.ObservationSHA256) || !validGuardDigest(v.CatalogSHA256) {
			return false
		}
		last = v.CallID
	}
	return true
}

func uceNativeObservation(raw, projectID, toolName string) (UCEWireReceipt, bool) {
	var proof UCEWireReceipt
	if raw == "" || len(raw) > 512<<10 || projectID == "" {
		return proof, false
	}
	var v struct {
		Source    string `json:"source"`
		Status    string `json:"status"`
		Verified  bool   `json:"evidence_verified"`
		Truncated *bool  `json:"text_excerpt_truncated"`
		Excerpt   string `json:"text_excerpt"`
		ResultZip string `json:"result_zip"`
		Catalog   string `json:"uce_catalog"`
		Project   struct {
			ID string `json:"id"`
		} `json:"project"`
		PostProjectID string `json:"uce_project_id"`
		PostVerified  bool   `json:"uce_post_state_verified"`
		RunID         string `json:"run_id"`
	}
	if json.Unmarshal([]byte(raw), &v) != nil {
		return proof, false
	}
	// Compact UCE post-state is only a candidate observation. Its exact
	// bytes must match a pending registry binding created by the verified
	// native producer. It cannot mint F or certify direct source coverage.
	if v.Status == "" && v.Catalog == "" && (toolName == "taskdeck_edit" || toolName == "taskdeck_submit_patch") {
		var compact struct {
			Status    string `json:"s"`
			Catalog   string `json:"c"`
			LocalOnly bool   `json:"z"`
		}
		if json.Unmarshal([]byte(raw), &compact) == nil && compact.Status == "PASS" && compact.LocalOnly &&
			len(compact.Catalog) <= 64<<10 && strings.HasPrefix(compact.Catalog, "UCE post-state refs (historical carry only):\n") {
			proof.ObservationSHA256 = ProviderPayloadDigest([]byte(raw))
			proof.CatalogSHA256 = ProviderPayloadDigest([]byte(compact.Catalog))
			return proof, true
		}
	}
	if v.Status != "PASS" || len(v.Catalog) > 64<<10 {
		return proof, false
	}
	switch toolName {
	case "taskdeck_collect_workspace":
		if v.Source != "native_patch_tool_collect" || !v.Verified || v.Truncated == nil || v.Excerpt == "" || v.ResultZip == "" || v.Project.ID != projectID || !strings.HasPrefix(v.Catalog, "UCE refs (immutable; delivered coverage only):\n") {
			return proof, false
		}
	case "taskdeck_submit_patch", "taskdeck_edit":
		if (v.Source != "native_patch_history" && v.Source != "native_patch_history_manual" && v.Source != "native_patch_history_unconfirmed_selection") || !v.PostVerified || v.PostProjectID != projectID || v.RunID == "" || !strings.HasPrefix(v.Catalog, "UCE post-state refs (historical carry only):\n") {
			return proof, false
		}
	default:
		return proof, false
	}
	proof.ObservationSHA256 = ProviderPayloadDigest([]byte(raw))
	proof.CatalogSHA256 = ProviderPayloadDigest([]byte(v.Catalog))
	return proof, true
}

// Only a unique native function call/output in the committed conversation
// qualifies. User/assistant narration, synthetic text fallback, or reused
// ambiguous provider call IDs cannot masquerade as native read evidence.
func uceCanonicalObservations(x Session) map[string][]UCEWireReceipt {
	type pair struct {
		called, done, bad bool
		name              string
		proof             UCEWireReceipt
		compact           *UCEWireReceipt
	}
	pairs := map[string]pair{}
	for _, item := range x.History {
		if item.CallID == "" || len(item.CallID) > 256 {
			continue
		}
		if item.Type != "function_call" && item.Type != "function_call_output" {
			continue
		}
		p := pairs[item.CallID]
		switch item.Type {
		case "function_call":
			if p.called || p.done || (item.Name != "taskdeck_collect_workspace" && item.Name != "taskdeck_submit_patch" && item.Name != "taskdeck_edit") {
				p.bad = true
			}
			p.called = true
			p.name = item.Name
		case "function_call_output":
			if !p.called || p.done {
				p.bad = true
			}
			p.done = true
			proof, ok := uceNativeObservation(item.Content, x.ProjectID, p.name)
			if !ok {
				p.bad = true
			} else {
				proof.CallID = item.CallID
				p.proof = proof
				if compact, compactOK := CompactNativeCollectionObservation(item.Content); compactOK {
					compactProof := proof
					compactProof.ObservationSHA256 = ProviderPayloadDigest([]byte(compact))
					p.compact = &compactProof
				}
			}
		}
		pairs[item.CallID] = p
	}
	out := map[string][]UCEWireReceipt{}
	for id, p := range pairs {
		if !p.called || !p.done || p.bad {
			continue
		}
		out[id] = append(out[id], p.proof)
		if p.compact != nil {
			out[id] = append(out[id], *p.compact)
		}
	}
	return out
}

// TaskDeck's canonical Responses serializer preserves function_call_output
// strings; Chat Completions translates them to role=tool, content unchanged.
// Accept either exact format, not instructions/assistant text or summaries.
func buildUCEWireProjection(x Session, runID string, attempt uint64, digest string, payload []byte) *UCEWireProjection {
	if runID == "" || len(runID) > 128 || attempt == 0 || len(payload) == 0 || len(payload) > maxProviderRunPayload || digest != ProviderPayloadDigest(payload) {
		return nil
	}
	canonical := uceCanonicalObservations(x)
	if len(canonical) == 0 {
		return nil
	}
	var wire struct {
		Input []struct {
			Type   string `json:"type"`
			CallID string `json:"call_id"`
			Output string `json:"output"`
		} `json:"input"`
		Messages []struct {
			Role    string          `json:"role"`
			CallID  string          `json:"tool_call_id"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(payload, &wire) != nil || (len(wire.Input) > 0 && len(wire.Messages) > 0) {
		return nil
	}
	out := map[string]UCEWireReceipt{}
	seen := map[string]bool{}
	// Track actual wire order, not lexical call IDs. Long histories must
	// never discard the newest valid native observation merely due to count.
	var order []string
	add := func(id, raw string) {
		if seen[id] {
			delete(out, id)
			return
		}
		seen[id] = true
		for _, proof := range canonical[id] {
			if proof.ObservationSHA256 == ProviderPayloadDigest([]byte(raw)) {
				out[id] = proof
				order = append(order, id)
				return
			}
		}
	}
	for _, item := range wire.Input {
		if item.Type == "function_call_output" {
			add(item.CallID, item.Output)
		}
	}
	for _, item := range wire.Messages {
		if item.Role == "tool" {
			var raw string
			// Malformed/non-string duplicate tool outputs also invalidate
			// the call identity; do not skip them and keep the earlier proof.
			if json.Unmarshal(item.Content, &raw) != nil {
				raw = ""
			}
			add(item.CallID, raw)
		}
	}
	if len(out) == 0 {
		return nil
	}
	p := &UCEWireProjection{Version: 1, RunID: runID, Attempt: attempt, PayloadSHA256: digest}
	// Keep the newest bounded exact observations. Older references already
	// confirmed remain historical; an omitted one gains no new authority.
	for i := len(order)-1; i >= 0 && len(p.Receipts)<maxUCEWireReceipts; i-- {
		if proof, ok := out[order[i]]; ok { p.Receipts = append(p.Receipts, proof) }
	}
	sort.Slice(p.Receipts, func(i, j int) bool { return p.Receipts[i].CallID < p.Receipts[j].CallID })
	p.SHA256 = uceWireDigest(*p)
	return p
}

// Only restore archived evidence when the actual attempt includes a tool
// output absent from the active journal. A compacted summary or an omitted
// output does not qualify; the exact digest match is still required later.
func uceWireNeedsArchive(history []HistoryItem,payload []byte)bool{
 active:=map[string]bool{}
 for _,h:=range history{if h.Type=="function_call_output"{active[h.CallID]=true}}
 var wire struct{
  Input []struct{Type string;CallID string `json:"call_id"`} `json:"input"`
  Messages []struct{Role string;CallID string `json:"tool_call_id"`} `json:"messages"`
 }
 // Legacy string input has no tool outputs. No archive proof is needed.
 if json.Unmarshal(payload,&wire)!=nil{return false}
 for _,h:=range wire.Input{if h.Type=="function_call_output"&&h.CallID!=""&&!active[h.CallID]{return true}}
 for _,h:=range wire.Messages{if h.Role=="tool"&&h.CallID!=""&&!active[h.CallID]{return true}}
 return false
}

// ProjectUCEWire is a read-only projection of exact canonical tool outputs
// present in a payload. It is not a proof that the provider returned.
func ProjectUCEWire(projectID string, history []HistoryItem, runID string, attempt uint64, payload []byte) *UCEWireProjection {
	return buildUCEWireProjection(Session{ProjectID: projectID, History: history}, runID, attempt, ProviderPayloadDigest(payload), payload)
}

type uceWireObserverKey struct{}
type uceWireObserver struct {
	projectID string
	observe   func(*UCEWireProjection)
}

// WithUCEWireObserver is an internal diagnostic seam for Unified runs. The
// callback receives no wire bytes, prompt, credentials or output text.
func WithUCEWireObserver(ctx context.Context, projectID string, observe func(*UCEWireProjection)) context.Context {
	return context.WithValue(ctx, uceWireObserverKey{}, uceWireObserver{projectID, observe})
}

func observeUCEWireResponse(ctx context.Context, spec RunSpec, history []HistoryItem, attempt int, payload []byte) {
	v, ok := ctx.Value(uceWireObserverKey{}).(uceWireObserver)
	if !ok || v.observe == nil || ctx.Err() != nil {
		return
	}
	v.observe(ProjectUCEWire(v.projectID, history, spec.RunID, uint64(attempt), payload))
}
