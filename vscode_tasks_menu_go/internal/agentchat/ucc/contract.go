// Package ucc implements TaskDeck Ultra-Compact Collection (UCC). It parses and
// compiles read-only collection intent; execution stays in the native Python
// Patch Tool COLLECT engine after existing approval and queue gates.
package ucc

import "errors"

const (
	ContractVersion = "ucc-1"
	ToolName        = "taskdeck_collect_workspace"

	MaxPayloadBytes = 256 << 10
	MaxActions      = 64
	MaxPackPaths    = 512
	MaxPathsPerLine = 64
	MaxQueryBytes   = 64 << 10
	MaxPathBytes    = 512
)

var ErrInvalidPayload = errors.New("invalid UCC payload")

type ErrorCode string

const (
	CodeSyntax      ErrorCode = "UCC_SYNTAX"
	CodeUnknown     ErrorCode = "UCC_UNKNOWN"
	CodeLimit       ErrorCode = "UCC_LIMIT"
	CodeBadRef      ErrorCode = "UCC_BAD_REF"
	CodeUnsupported ErrorCode = "UCC_UNSUPPORTED"
)

type UCError struct {
	Code   ErrorCode `json:"code"`
	Line   int       `json:"line,omitempty"`
	Action int       `json:"action,omitempty"`
	Msg    string    `json:"msg"`
}

func (e *UCError) Error() string { return string(e.Code) + ": " + e.Msg }

func newError(code ErrorCode, line, action int, msg string) *UCError {
	return &UCError{Code: code, Line: line, Action: action, Msg: msg}
}
