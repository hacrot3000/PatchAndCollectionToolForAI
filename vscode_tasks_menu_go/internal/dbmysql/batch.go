package dbmysql

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/dbadapter"
)

var batchClientDirective = regexp.MustCompile("(?im)^[ \\t]*(delimiter|charset|source|system|connect|quit|exit|tee|notee|pager|nopager|\\\\[Cc.!q])([ \\t\\r]|$)")

// ValidateBatchStatement is also used at the browser authorization boundary.
// Reject ambiguous client syntax rather than let it turn a checked statement
// into multiple unchecked commands. A separate import path handles delimiters.
func ValidateBatchStatement(statement string) (string,error) {
	if strings.ContainsRune(statement,0) || batchClientDirective.MatchString(statement) || containsMySQLExecutableComment(statement) {
		return "",errors.New("SQL block does not support MySQL client directives or executable comments")
	}
	s,err:=normalizeSingleStatement(statement)
	if err!=nil{return "",err}
	other,err:=normalizeSingleStatementMode(statement,false)
	if err!=nil || other!=s {return "",errors.New("ambiguous SQL quoting across SQL modes in block")}
	switch firstSQLKeyword(s) {
	case "USE":
		catalog, _, err := BatchUseCatalog(s)
		if err != nil { return "", err }
		identifier, err := mysqlIdentifier(catalog)
		if err != nil { return "", err }
		return "USE " + identifier, nil
	case "DELIMITER","CHARSET","SOURCE","SYSTEM","CONNECT","QUIT","EXIT","TEE","NOTEE","PAGER","NOPAGER","":
		return "",errors.New("SQL block does not support MySQL client directives")
	}
	if strings.Contains(strings.ToLower(s), "\\c") {return "",errors.New("SQL block does not support MySQL client charset directives")}
	return s,nil
}


// BatchUseCatalog parses a validated USE statement without executing it.
// Keep the grammar identical at the authorization and adapter boundaries.
// Backticks support escaped backticks; unquoted names support Unicode.
func BatchUseCatalog(statement string) (catalog string, isUse bool, err error) {
	s := strings.TrimSpace(stripLeadingSQLComments(statement))
	if firstSQLKeyword(s) != "USE" { return "", false, nil }
	s = strings.TrimSpace(s[3:])
	if s == "" { return "", true, errors.New("USE requires a database name") }
	if s[0] == 96 {
		var b strings.Builder
		closed := false
		i := 1
		for i < len(s) {
			if s[i] == 96 {
				if i+1 < len(s) && s[i+1] == 96 { b.WriteByte(96); i += 2; continue }
				i++; closed = true; break
			}
			b.WriteByte(s[i]); i++
		}
		if !closed || strings.TrimSpace(stripLeadingSQLComments(s[i:])) != "" {
			return "", true, errors.New("USE requires exactly one database identifier")
		}
		catalog = b.String()
	} else {
		// Match a bare identifier, then allow only whitespace/comments.
		match := batchBareCatalog.FindStringIndex(s)
		if match == nil || strings.TrimSpace(stripLeadingSQLComments(s[match[1]:])) != "" {
			return "", true, errors.New("USE requires exactly one database identifier")
		}
		catalog = s[:match[1]]
	}
	if catalog != strings.TrimSpace(catalog) || strings.ContainsAny(catalog, "\\") {
		return "", true, errors.New("USE database identifier contains unsupported characters")
	}
	if err := validateMySQLIdentifier(catalog); err != nil { return "", true, err }
	return catalog, true, nil
}

var batchBareCatalog = regexp.MustCompile("^[\\p{L}\\p{N}_$]+")

func (h *Handler) executeBatch(ctx context.Context, request dbadapter.Envelope) (interface{}, *dbadapter.ProtocolError) {
	if e:=h.requireConnected();e!=nil{return nil,e}
	var p dbadapter.ExecuteBatchPayload
	if err:=decodePayload(request.Payload,&p);err!=nil{return nil,mysqlProtocolError("INVALID_PAYLOAD",err)}
	p,err:=dbadapter.NormalizeExecuteBatchPayload(p)
	if err!=nil{return nil,mysqlProtocolError("INVALID_QUERY",err)}
	if h.config.CollectLegacyReadOnly {return nil,mysqlProtocolError("READ_ONLY",errors.New("legacy COLLECT accepts individual SELECT statements only"))}
	config:=h.config
	if catalog:=firstNonEmpty(p.Catalog,p.Schema);catalog!=""{config.Database=catalog}
	for i,statement:=range p.Statements {
		s,err:=ValidateBatchStatement(statement)
		if err==nil && config.ReadOnly && firstSQLKeyword(s)!="USE" {err=readOnlyStatement(s)}
		if err!=nil {return nil,mysqlProtocolError("INVALID_QUERY",fmt.Errorf("statement %d: %w",i+1,err))}
		p.Statements[i]=s
	}
	result:=dbadapter.ExecuteBatchResult{Results:[]dbadapter.BatchResultSet{}}
	if h.transaction!=nil {
		// Preserve the explicitly opened workbench transaction. Its controls
		// own the lifetime; the worker uses its existing statement boundaries.
		for _,s:=range p.Statements {
			switch firstSQLKeyword(s) {
			case "BEGIN","START","COMMIT","ROLLBACK","SET","CREATE","ALTER","DROP","TRUNCATE","RENAME","LOCK","UNLOCK":
				return nil,mysqlProtocolError("TRANSACTION_ACTIVE",errors.New("finish the active workbench transaction before running a block containing transaction/session or DDL commands"))
			}
		}
		for i,s:=range p.Statements {
			r,err:=h.transaction.Execute(ctx,config,s,p.MaxRows)
			if err!=nil{
				if h.transaction.broken { h.transaction.forceClose();h.transaction=nil }
				result.Error=dbadapter.NormalizeErrorMessage(err.Error());result.ErrorIndex=i+1;break
			}
			if catalog, isUse, _ := BatchUseCatalog(s); isUse {
				// Subsequent Execute calls must not switch back to the initial
				// dropdown database after a successful USE.
				config.Database = catalog
				h.transaction.config.Database = catalog
			}
			result.Results=append(result.Results,dbadapter.BatchResultSet{Statement:s,Index:i+1,Result:r})
		}
		return result,nil
	}
	// One CLI process, one physical DB connection. Do not insert SQL markers
	// between statements (they alter ROW_COUNT, FOUND_ROWS and warning state).
	// Noninteractive CLI stops at the first SQL error; no auto-reconnect.
	var script strings.Builder
	for _,s:=range p.Statements {script.WriteString(s);script.WriteString("\n;\n")}
	output,runErr:=runClientReader(ctx,h.client,config,strings.NewReader(script.String()),"--binary-mode","--skip-force","--skip-reconnect")
	if ctx.Err()!=nil{return nil,mysqlProtocolError("CANCELED",ctx.Err())}
	sets,parseErr:=parseBatchXML(output.stdout,p.MaxRows)
	result.Results=sets
	if runErr!=nil {result.Error=dbadapter.NormalizeErrorMessage(runErr.Error())}
	if parseErr!=nil {
		if result.Error!=""{result.Error+="; "}
		result.Error=dbadapter.NormalizeErrorMessage(result.Error+parseErr.Error())
	}
	return result,nil
}

// The CLI XML resultset attribute supplies the actual query label.
// DML without resultsets is reported via block status, not fabricated row counts.
func parseBatchXML(data []byte,maxRows int)([]dbadapter.BatchResultSet,error){
	data=escapeUnsafeXMLFields(data)
	decoder:=xml.NewDecoder(bytes.NewReader(data))
	sets:=[]dbadapter.BatchResultSet{}
	for {
		startOffset:=decoder.InputOffset()
		token,err:=decoder.Token()
		if errors.Is(err,io.EOF){return sets,nil}
		if err!=nil{return sets,fmt.Errorf("parse SQL block XML: %w",err)}
		start,ok:=token.(xml.StartElement)
		if !ok {continue}
		if start.Name.Local!="resultset"{return sets,fmt.Errorf("unexpected SQL block XML element %q",start.Name.Local)}
		if len(sets)>=dbadapter.MaxBatchResults{return sets,errors.New("SQL block produced too many result sets")}
		query:=""
		for _,attr:=range start.Attr{if attr.Name.Local=="statement" || attr.Name.Local=="query"{query=attr.Value;break}}
		if err:=decoder.Skip();err!=nil{return sets,fmt.Errorf("parse SQL block result set: %w",err)}
		r,err:=parseXMLResult(data[startOffset:decoder.InputOffset()],maxRows)
		if err!=nil{return sets,err}
		sets=append(sets,dbadapter.BatchResultSet{Statement:query,Result:r})
	}
}
