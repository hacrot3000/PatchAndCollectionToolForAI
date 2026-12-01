package server

import (
	"errors"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// agentUCRRecallUCE returns only an already-delivered immutable UCE snapshot
// or handle. It never reads current workspace bytes or widens verified ranges.
func (s *Server) agentUCRRecallUCE(owner, sessionID string, request agentUCRRecallRequest) (string, bool, error) {
	ref, ok := uce.ParseRef(request.Ref)
	if !ok || (ref.Kind != uce.RefFile && ref.Kind != uce.RefHandle) {
		return "", false, errors.New("recall requires an immutable F/H snapshot")
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", false, err
	}
	entry, data, err := reg.Lookup(scope, ref)
	if err != nil || !entry.HasHistoricalDelivery() || entry.Path == "" {
		return "", false, errors.New("snapshot is expired, unverified or outside this conversation")
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	end := request.End
	partial := false
	if request.Start > len(lines) {
		return "", false, errors.New("recall start is outside the immutable snapshot")
	}
	if end > len(lines) {
		end = len(lines)
		partial = true
	}
	if !entry.Coverage.Full && !agentUCRRangeCovered(entry.Coverage.Ranges, request.Start, end) {
		return "", false, errors.New("requested lines exceed verified snapshot coverage")
	}
	text := strings.Join(lines[request.Start-1:end], "\n")
	if len(text) > 16<<10 {
		text = text[:16<<10]
		partial = true
	}
	return text, partial, nil
}

func agentUCRRangeCovered(ranges []uce.Span, start, end int) bool {
	for _, span := range ranges {
		if span.Start <= start && span.End >= end {
			return true
		}
	}
	return false
}
