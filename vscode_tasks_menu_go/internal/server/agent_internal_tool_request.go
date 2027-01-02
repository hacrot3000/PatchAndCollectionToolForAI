package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Provider call IDs are opaque, including literal CR/LF, spaces and URL
// delimiters. Never concatenate them into an HTTP request target or trim,
// sanitize or hash the ID used for canonical tool/feedback correlation.
// This is an in-process request to the existing approval handler, not a
// new network request or a grant. The caller still supplies the exact IDs
// as handler arguments and applies the existing ownership/consent checks.
func newAgentInternalToolRequest(ctx context.Context, method, scope, id, callID, operation string, body io.Reader) (*http.Request, error) {
	if (scope != "sessions" && scope != "runs") || id == "" || callID == "" || operation == "" {
		return nil, errors.New("invalid internal agent tool request")
	}
	target := "/api/agent/" + scope + "/" + url.PathEscape(id) + "/tools/" + url.PathEscape(callID) + "/" + url.PathEscape(operation)
	// Unlike httptest.NewRequest, NewRequestWithContext returns an error
	// instead of panicking in a background worker on an invalid target.
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.RequestURI = target
	return req, nil
}

// Snapshot source references are size-bounded single-line local metadata,
// not provider call IDs. A separate digest namespace avoids collisions with
// literal opaque IDs and preserves the canonical call in History unchanged.
func agentNativeToolResultSourceRef(callID string) string {
	const prefix = "native-tool-result:"
	if len(prefix)+len(callID) > 256 || strings.ContainsAny(callID, "\x00\r\n") {
		return "native-tool-result-sha256:" + agentchat.BodyDigest([]byte(callID))
	}
	return prefix + callID
}
