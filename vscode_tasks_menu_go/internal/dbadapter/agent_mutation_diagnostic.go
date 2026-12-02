package dbadapter

import "fmt"

// AgentMutationDiagnostic is deliberately limited to error classification
// and request coordinates. It never carries raw SQL, stderr or row values.
type AgentMutationDiagnostic struct {
	Cause string `json:"cause"`
	Index int `json:"index,omitempty"` // one-based index in the original batch
	Table string `json:"table,omitempty"`
	Action string `json:"action,omitempty"`
	MySQLNumber int `json:"mysql_errno,omitempty"`
	SQLState string `json:"sqlstate,omitempty"`
	AffectedRows *int64 `json:"affected_rows,omitempty"`
}

func (d *AgentMutationDiagnostic) Valid() bool {
	if d == nil { return false }
	switch d.Cause {
	case "AGENT_DATABASE_MUTATION_FAILED", "AGENT_DATABASE_ROW_NOT_CHANGED", "AGENT_DATABASE_INTERRUPTED", "AGENT_DATABASE_ROW_IDENTITY", "AGENT_DATABASE_INVALID_MUTATION":
		if d.Index < 1 || d.Index > MaxAgentBatchRows || validateText("table",d.Table,512,true)!=nil { return false }
		switch d.Action { case "insert","update","delete": default: return false }
	case "AGENT_DATABASE_RESULT_INVALID","AGENT_DATABASE_COMMIT_UNKNOWN":
		if d.Index!=0 || d.Table!="" || d.Action!="" { return false }
	default: return false
	}
	if d.MySQLNumber==0 { if d.SQLState!="" { return false } } else {
		if d.MySQLNumber<1 || d.MySQLNumber>99999 || len(d.SQLState)!=5 { return false }
		for _,c:=range d.SQLState { if !(c>='0'&&c<='9'||c>='A'&&c<='Z') { return false } }
	}
	return d.AffectedRows==nil || d.Cause=="AGENT_DATABASE_ROW_NOT_CHANGED"
}

// Summary uses fixed descriptions; the numeric code and SQLSTATE are observed,
// not inferred from a failed transaction or a row-count mismatch.
func (d *AgentMutationDiagnostic) Summary(includeTable bool) string {
	if !d.Valid() { return "" }
	s:=d.Cause
	if d.Index>0 {
		s+=fmt.Sprintf("; mutation #%d (%s",d.Index,d.Action)
		if includeTable { s+=", "+d.Table }
		s+=")"
	}
	if d.MySQLNumber!=0 {
		s+=fmt.Sprintf("; MySQL ERROR %d (%s)",d.MySQLNumber,d.SQLState)
		switch d.MySQLNumber {
		case 1048: s+=": NULL in a non-nullable column"
		case 1054: s+=": unknown column"
		case 1062: s+=": duplicate key"
		case 1064: s+=": SQL syntax error"
		case 1146: s+=": table does not exist"
		case 1205: s+=": lock wait timeout"
		case 1213: s+=": deadlock"
		case 1264: s+=": value out of range"
		case 1265: s+=": data truncated"
		case 1292: s+=": incorrect value"
		case 1364: s+=": required field has no default"
		case 1366: s+=": incorrect value for column"
		case 1406: s+=": data too long for column"
		case 1451: s+=": referenced parent row cannot be deleted or updated"
		case 1452: s+=": missing referenced parent row"
		case 1644: s+=": user-defined SQL exception"
		case 3819,4025: s+=": check constraint violated"
		}
	} else if d.Cause=="AGENT_DATABASE_MUTATION_FAILED" || d.Cause=="AGENT_DATABASE_COMMIT_UNKNOWN" {
		s+="; MySQL errno/SQLSTATE unavailable"
	}
	if d.Cause=="AGENT_DATABASE_ROW_NOT_CHANGED" {
		if d.AffectedRows!=nil { s+=fmt.Sprintf("; expected 1 affected row, observed %d",*d.AffectedRows) } else { s+="; affected-row count unavailable" }
	}
	return s
}
