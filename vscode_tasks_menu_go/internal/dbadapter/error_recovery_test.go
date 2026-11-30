package dbadapter

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDatabaseErrorResponseNormalizesClientDiagnostics(t *testing.T) {
	request, err := NewRequest("test-error", OpExecute, nil)
	if err != nil { t.Fatal(err) }
	for _, message := range []string{"ERROR 1064\nnear select a == b\r\nline 1", "\x00", strings.Repeat("界", 2000)} {
		response, err := NewErrorResponse(request, "QUERY_FAILED", message)
		if err != nil { t.Fatal(err) }
		if err := ValidateEnvelope(response); err != nil { t.Fatal(err) }
		if !utf8.ValidString(response.Error.Message) || response.Error.Message == "" {
			t.Fatalf("invalid diagnostic: %q", response.Error.Message)
		}
	}
}

type panicDatabaseHandler struct{}
func (panicDatabaseHandler) Manifest() Manifest { return Manifest{} }
func (panicDatabaseHandler) Handle(context.Context, Envelope) (interface{}, *ProtocolError) { panic("test panic") }

func TestDatabaseHandlerPanicBecomesError(t *testing.T) {
	_, err := handleSafely(panicDatabaseHandler{}, context.Background(), Envelope{})
	if err == nil || err.Code != "INTERNAL_ERROR" { t.Fatalf("unexpected error: %v", err) }
}
