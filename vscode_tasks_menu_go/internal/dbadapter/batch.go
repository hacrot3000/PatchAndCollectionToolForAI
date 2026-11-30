package dbadapter

import (
	"fmt"
	"strings"
)

const MaxBatchStatements = 256
const MaxBatchResults = 512

type ExecuteBatchPayload struct {
	Catalog string `json:"catalog,omitempty"`
	Schema string `json:"schema,omitempty"`
	Statements []string `json:"statements"`
	MaxRows int `json:"max_rows"`
}

// A result set need not correspond one-to-one with a statement.
type BatchResultSet struct {
	Statement string `json:"statement,omitempty"`
	Index int `json:"index,omitempty"`
	Result ExecuteResult `json:"result"`
}

type ExecuteBatchResult struct {
	Results []BatchResultSet `json:"results"`
	Error string `json:"error,omitempty"`
	ErrorIndex int `json:"error_index,omitempty"`
}

func NormalizeExecuteBatchPayload(p ExecuteBatchPayload) (ExecuteBatchPayload, error) {
	if len(p.Statements) < 1 || len(p.Statements) > MaxBatchStatements {
		return ExecuteBatchPayload{}, fmt.Errorf("SQL block must contain 1 to %d statements", MaxBatchStatements)
	}
	statements := make([]string, len(p.Statements))
	total := 0
	for i, statement := range p.Statements {
		s, err := NormalizeExecutePayload(ExecutePayload{Catalog:p.Catalog, Schema:p.Schema, Statement:statement, MaxRows:p.MaxRows})
		if err != nil { return ExecuteBatchPayload{}, fmt.Errorf("statement %d: %w", i+1, err) }
		if strings.ContainsRune(s.Statement, 0) { return ExecuteBatchPayload{}, fmt.Errorf("statement %d contains NUL", i+1) }
		total += len(s.Statement)+2
		if total > MaxMessageBytes/2 { return ExecuteBatchPayload{}, fmt.Errorf("SQL block exceeds size limit") }
		statements[i] = s.Statement
		p.Catalog, p.Schema, p.MaxRows = s.Catalog, s.Schema, s.MaxRows
	}
	p.Statements = statements
	return p,nil
}

func ValidateExecuteBatchResult(r ExecuteBatchResult) error {
	if len(r.Results)>MaxBatchResults { return fmt.Errorf("too many SQL result sets") }
	if r.Error!="" { if err:=validateText("batch error",r.Error,4096,true);err!=nil{return err} }
	if r.ErrorIndex<0 || r.ErrorIndex>MaxBatchStatements { return fmt.Errorf("invalid SQL error index") }
	for _, item := range r.Results {
		if item.Index<0 || item.Index>MaxBatchStatements { return fmt.Errorf("invalid SQL result index") }
		if len(item.Statement)>MaxMessageBytes/2 { return fmt.Errorf("SQL result statement exceeds size limit") }
		if err:=ValidateExecuteResult(item.Result);err!=nil{return err}
	}
	return nil
}
