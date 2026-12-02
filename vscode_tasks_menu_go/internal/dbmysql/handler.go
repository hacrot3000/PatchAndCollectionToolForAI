package dbmysql

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/dbadapter"
)

type Handler struct {
	manifest    dbadapter.Manifest
	client      Client
	config      Config
	connected   bool
	transaction *mysqlTransactionWorker
}

func NewHandler(taskdeckExecutable string) (*Handler, error) {
	manifest, err := BuiltinManifest(taskdeckExecutable)
	if err != nil {
		return nil, err
	}
	return &Handler{manifest: manifest}, nil
}

func (h *Handler) Manifest() dbadapter.Manifest {
	return h.manifest
}

func (h *Handler) Handle(ctx context.Context, request dbadapter.Envelope) (interface{}, *dbadapter.ProtocolError) {
    // Older servers cannot enforce the transaction access mode. For the
    // COLLECT-only compatibility session, expose only SELECT/ping operations
    // through the adapter and reject all transaction/grid/mutation APIs.
    if h.config.CollectLegacyReadOnly {
        switch request.Operation {
        case dbadapter.OpExecute, dbadapter.OpPing, dbadapter.OpDisconnect,
            dbadapter.OpHello, dbadapter.OpCapabilities:
        default:
            return nil, &dbadapter.ProtocolError{
                Code: "READ_ONLY",
                Message: "legacy COLLECT adapter only permits SELECT operations",
            }
        }
    }
	switch request.Operation {
	case dbadapter.OpConnect:
		return h.connect(ctx, request)
	case dbadapter.OpDisconnect:
		h.disconnect()
		return map[string]bool{"disconnected": true}, nil
	case dbadapter.OpBegin:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction != nil {
			return nil, &dbadapter.ProtocolError{Code: "TRANSACTION_ACTIVE", Message: "MySQL transaction is already active"}
		}
		transaction, err := startMySQLTransaction(ctx, h.client, h.config)
		if err != nil {
			return nil, mysqlProtocolError("TRANSACTION_BEGIN_FAILED", err)
		}
		h.transaction = transaction
		return dbadapter.TransactionResult{Active: true, Message: "MySQL transaction started"}, nil
	case dbadapter.OpCommit:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction == nil {
			return nil, &dbadapter.ProtocolError{Code: "NO_TRANSACTION", Message: "MySQL transaction is not active"}
		}
		transaction := h.transaction
		result, err := transaction.Commit(ctx)
		if err != nil {
			transaction.forceClose()
			h.transaction = nil
			return nil, mysqlProtocolError("TRANSACTION_COMMIT_FAILED", err)
		}
		h.transaction = nil
		return result, nil
	case dbadapter.OpRollback:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction == nil {
			return nil, &dbadapter.ProtocolError{Code: "NO_TRANSACTION", Message: "MySQL transaction is not active"}
		}
		transaction := h.transaction
		result, err := transaction.Rollback(ctx)
		if err != nil {
			transaction.forceClose()
			h.transaction = nil
			return nil, mysqlProtocolError("TRANSACTION_ROLLBACK_FAILED", err)
		}
		h.transaction = nil
		return result, nil
	case dbadapter.OpPing:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		result, err := h.query(ctx, "SELECT 1 AS taskdeck_ping", 1)
		if err != nil {
			return nil, mysqlProtocolError("PING_FAILED", err)
		}
		if len(result.Rows) != 1 {
			return nil, &dbadapter.ProtocolError{Code: "PING_FAILED", Message: "MySQL ping returned no row"}
		}
		return map[string]bool{"ok": true}, nil
	case dbadapter.OpListCatalogs:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		return h.listCatalogs(ctx)
	case dbadapter.OpListObjects:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		var payload dbadapter.ListObjectsPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		return h.listObjects(ctx, payload)
	case dbadapter.OpDescribeObject:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		var payload dbadapter.DescribeObjectPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		return h.describeObject(ctx, payload)
	case dbadapter.OpBrowseRows:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction != nil {
			return nil, &dbadapter.ProtocolError{Code: "TRANSACTION_ACTIVE", Message: "Use Query SQL statements while the MySQL transaction is active; commit or rollback before using grid/object operations"}
		}
		var payload dbadapter.BrowseRowsPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		normalized, err := dbadapter.NormalizeBrowseRowsPayload(payload)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_BROWSE", err)
		}
		return h.browseRows(ctx, normalized)
	case dbadapter.OpAgentDiscoverDeleteEffects:
		return h.handleAgentEffectDiscovery(ctx, request)
 case dbadapter.OpAgentMutateDeleteEffects:
  return h.handleAgentDeleteEffectMutation(ctx,request)
	case dbadapter.OpMutateRows:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction != nil {
			return nil, &dbadapter.ProtocolError{Code: "TRANSACTION_ACTIVE", Message: "Use Query SQL statements while the MySQL transaction is active; commit or rollback before using grid/object operations"}
		}
		if h.config.ReadOnly {
			return nil, &dbadapter.ProtocolError{Code: "READ_ONLY", Message: "MySQL connection is read-only"}
		}
		var payload dbadapter.MutateRowsPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		normalized, err := dbadapter.NormalizeMutateRowsPayload(payload)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_MUTATION", err)
		}
		if normalized.AgentGuarded {return h.mutateRowsAgentGuarded(ctx,normalized)}
		return h.mutateRows(ctx, normalized)
	case dbadapter.OpObjectAction:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction != nil {
			return nil, &dbadapter.ProtocolError{Code: "TRANSACTION_ACTIVE", Message: "Use Query SQL statements while the MySQL transaction is active; commit or rollback before using grid/object operations"}
		}
		var payload dbadapter.ObjectActionPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		normalized, err := dbadapter.NormalizeObjectActionPayload(payload)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_OBJECT_ACTION", err)
		}
		return h.objectAction(ctx, normalized)
	case dbadapter.OpExecuteBatch:
		return h.executeBatch(ctx, request)
	case dbadapter.OpExecute:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		var payload dbadapter.ExecutePayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		normalized, err := dbadapter.NormalizeExecutePayload(payload)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_QUERY", err)
		}
		statement, err := normalizeSingleStatement(normalized.Statement)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_QUERY", err)
		}
		if h.config.ReadOnly {
			if err := readOnlyStatement(statement); err != nil {
				return nil, mysqlProtocolError("READ_ONLY", err)
			}
            if h.config.CollectLegacyReadOnly && firstSQLKeyword(statement) != "SELECT" {
                return nil, &dbadapter.ProtocolError{
                    Code: "READ_ONLY",
                    Message: "legacy COLLECT adapter accepts SELECT only",
                }
            }
		}
		config := h.config
		if catalog := firstNonEmpty(normalized.Catalog, normalized.Schema); catalog != "" {
			config.Database = catalog
		}
		var result dbadapter.ExecuteResult
		if h.transaction != nil {
			result, err = h.transaction.Execute(ctx, config, statement, normalized.MaxRows)
			if err != nil {
				if h.transaction.broken {
					h.transaction.forceClose()
					h.transaction = nil
				}
				return nil, mysqlProtocolError("QUERY_FAILED", err)
			}
		} else {
			result, err = h.queryWithConfig(ctx, config, statement, normalized.MaxRows)
			if err != nil {
				return nil, mysqlProtocolError("QUERY_FAILED", err)
			}
		}
		h.attachEditableSelectInfo(ctx, config, statement, &result)
		return result, nil
	case dbadapter.OpImportSQL:
		if protocolErr := h.requireConnected(); protocolErr != nil {
			return nil, protocolErr
		}
		if h.transaction != nil {
			return nil, &dbadapter.ProtocolError{Code: "TRANSACTION_ACTIVE", Message: "Use Query SQL statements while the MySQL transaction is active; commit or rollback before using grid/object operations"}
		}
		if h.config.ReadOnly {
			return nil, &dbadapter.ProtocolError{Code: "READ_ONLY", Message: "MySQL connection is read-only"}
		}
		var payload dbadapter.ImportSQLPayload
		if err := decodePayload(request.Payload, &payload); err != nil {
			return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
		}
		payload.Path = strings.TrimSpace(payload.Path)
		if payload.Path == "" || strings.ContainsRune(payload.Path, '\x00') {
			return nil, &dbadapter.ProtocolError{Code: "INVALID_IMPORT", Message: "MySQL import path is invalid"}
		}
		config := h.config
		if catalog := firstNonEmpty(payload.Catalog, payload.Schema); catalog != "" {
			config.Database = catalog
		}
		_, importedBytes, err := runClientFile(ctx, h.client, config, payload.Path)
		if err != nil {
			return nil, mysqlProtocolError("IMPORT_FAILED", err)
		}
		return dbadapter.ImportSQLResult{ImportedBytes: importedBytes, Message: "SQL import completed"}, nil
	default:
		return nil, &dbadapter.ProtocolError{
			Code:    "UNSUPPORTED_OPERATION",
			Message: fmt.Sprintf("MySQL adapter does not support operation %q", request.Operation),
		}
	}
}

func (h *Handler) connect(ctx context.Context, request dbadapter.Envelope) (interface{}, *dbadapter.ProtocolError) {
	var payload dbadapter.ConnectPayload
	if err := decodePayload(request.Payload, &payload); err != nil {
		return nil, mysqlProtocolError("INVALID_PAYLOAD", err)
	}
	config, err := ConfigFromConnectPayload(payload)
	if err != nil {
		return nil, mysqlProtocolError("INVALID_CONFIG", err)
	}
	client, err := FindClient()
	if err != nil {
		return nil, mysqlProtocolError("CLIENT_UNAVAILABLE", err)
	}

	output, err := runClient(ctx, client, config, "SELECT 1 AS taskdeck_connect")
	if err != nil {
		config.Secret = ""
		return nil, mysqlProtocolError("CONNECT_FAILED", err)
	}
	result, err := parseXMLResult(output.stdout, 1)
	if err != nil || len(result.Rows) != 1 {
		config.Secret = ""
		if err == nil {
			err = errors.New("MySQL connection probe returned no row")
		}
		return nil, mysqlProtocolError("CONNECT_FAILED", err)
	}

	h.disconnect()
	h.config = config
	h.client = client
	h.connected = true
	return map[string]interface{}{
		"connected": true,
		"client": map[string]string{
			"flavor":  client.Flavor,
			"version": client.Version,
		},
	}, nil
}

func (h *Handler) disconnect() {
	if h == nil {
		return
	}
	if h.transaction != nil {
		h.transaction.rollbackBestEffort()
		h.transaction = nil
	}
	h.config.Secret = ""
	h.config = Config{}
	h.client = Client{}
	h.connected = false
}

func (h *Handler) requireConnected() *dbadapter.ProtocolError {
	if h == nil || !h.connected {
		return &dbadapter.ProtocolError{Code: "NOT_CONNECTED", Message: "MySQL adapter is not connected"}
	}
	return nil
}

func (h *Handler) query(ctx context.Context, statement string, maxRows int) (dbadapter.ExecuteResult, error) {
	return h.queryWithConfig(ctx, h.config, statement, maxRows)
}


var mariaDBSimpleSelectStar = regexp.MustCompile("(?is)^([ \t\r\n]*SELECT[ \t\r\n]+)\\*([ \t\r\n]+FROM[ \t\r\n]+)")

// rewriteMariaDBBinarySelect applies lossless HEX to direct SELECT * queries.
// MariaDB CLI does not offer MySQL's --binary-as-hex flag; its raw BLOB bytes
// are not safe XML. Never rewrite joins, expressions, or non-SELECT statements.
func (h *Handler) rewriteMariaDBBinarySelect(ctx context.Context, config Config, statement string) string {
	if !strings.EqualFold(h.client.Flavor, "mariadb") &&
		!strings.Contains(strings.ToLower(h.client.Version), "mariadb") {
		return statement
	}
	matches := mariaDBSimpleSelectStar.FindStringSubmatch(statement)
	if len(matches) != 3 {
		return statement
	}
	target, err := analyzeEditableSelect(statement)
	if err != nil || !target.SelectAll {
		return statement
	}
	catalog := firstNonEmpty(target.Catalog, config.Database, h.config.Database)
	if catalog == "" {
		return statement
	}
	columns, _, err := h.browseMetadata(ctx, catalog, target.Table)
	if err != nil || len(columns) == 0 {
		return statement
	}
	anyBinary := false
	for _, col := range columns {
		if mysqlBlobColumnType(col.Type) {
			anyBinary = true
			break
		}
	}
	if !anyBinary {
		return statement
	}
	projection, err := mysqlBrowseProjection(columns, config.Charset)
	if err != nil {
		return statement
	}
	return matches[1] + projection + matches[2] + statement[len(matches[0]):]
}

func (h *Handler) queryWithConfig(ctx context.Context, config Config, statement string, maxRows int) (dbadapter.ExecuteResult, error) {
	statement = h.rewriteMariaDBBinarySelect(ctx, config, statement)
	output, err := runClient(ctx, h.client, config, statement)
	if err != nil {
		return dbadapter.ExecuteResult{}, err
	}
	return parseXMLResult(output.stdout, maxRows)
}

func (h *Handler) listCatalogs(ctx context.Context) (interface{}, *dbadapter.ProtocolError) {
	result, err := h.query(
		ctx,
		"SELECT SCHEMA_NAME AS name FROM information_schema.SCHEMATA ORDER BY SCHEMA_NAME",
		dbadapter.MaxRows,
	)
	if err != nil {
		return nil, mysqlProtocolError("LIST_CATALOGS_FAILED", err)
	}
	if len(result.Rows) == 0 {
		return []dbadapter.Object{}, nil
	}
	index, err := resultColumnIndex(result, "name")
	if err != nil {
		return nil, mysqlProtocolError("LIST_CATALOGS_FAILED", err)
	}
	objects := make([]dbadapter.Object, 0, len(result.Rows))
	for _, row := range result.Rows {
		name := resultCellString(row[index])
		if name == "" {
			continue
		}
		objects = append(objects, dbadapter.Object{Kind: "database", Name: name, Catalog: name})
	}
	return objects, nil
}

func (h *Handler) listObjects(ctx context.Context, payload dbadapter.ListObjectsPayload) (interface{}, *dbadapter.ProtocolError) {
	catalog := firstNonEmpty(payload.Catalog, payload.Schema, h.config.Database)
	if catalog == "" {
		return nil, &dbadapter.ProtocolError{
			Code:    "CATALOG_REQUIRED",
			Message: "MySQL catalog/database is required",
		}
	}
	query := "SELECT TABLE_SCHEMA AS catalog, TABLE_NAME AS name, " +
		"CASE WHEN TABLE_TYPE = 'VIEW' THEN 'view' ELSE 'table' END AS kind " +
		"FROM information_schema.TABLES WHERE TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" ORDER BY TABLE_NAME"
	result, err := h.query(ctx, query, dbadapter.MaxRows)
	if err != nil {
		return nil, mysqlProtocolError("LIST_OBJECTS_FAILED", err)
	}
	if len(result.Rows) == 0 {
		return map[string]interface{}{
			"objects":   []dbadapter.Object{},
			"truncated": result.Truncated,
		}, nil
	}
	catalogIndex, err := resultColumnIndex(result, "catalog")
	if err != nil {
		return nil, mysqlProtocolError("LIST_OBJECTS_FAILED", err)
	}
	nameIndex, err := resultColumnIndex(result, "name")
	if err != nil {
		return nil, mysqlProtocolError("LIST_OBJECTS_FAILED", err)
	}
	kindIndex, err := resultColumnIndex(result, "kind")
	if err != nil {
		return nil, mysqlProtocolError("LIST_OBJECTS_FAILED", err)
	}
	objects := make([]dbadapter.Object, 0, len(result.Rows))
	for _, row := range result.Rows {
		kind := resultCellString(row[kindIndex])
		if payload.Kind != "" && !strings.EqualFold(strings.TrimSpace(payload.Kind), kind) {
			continue
		}
		objects = append(objects, dbadapter.Object{
			Kind:    kind,
			Name:    resultCellString(row[nameIndex]),
			Catalog: resultCellString(row[catalogIndex]),
		})
	}
	return map[string]interface{}{
		"objects":   objects,
		"truncated": result.Truncated,
	}, nil
}

func (h *Handler) describeObject(ctx context.Context, payload dbadapter.DescribeObjectPayload) (interface{}, *dbadapter.ProtocolError) {
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_REQUIRED", Message: "MySQL object name is required"}
	}
	catalog := firstNonEmpty(payload.Catalog, payload.Schema, h.config.Database)
	if catalog == "" {
		return nil, &dbadapter.ProtocolError{Code: "CATALOG_REQUIRED", Message: "MySQL catalog/database is required"}
	}
	kind := strings.ToLower(firstNonEmpty(strings.TrimSpace(payload.Kind), "table"))
	createSQL, _ := h.describeCreateSQL(ctx, catalog, name, kind)
	query := "SELECT COLUMN_NAME AS name, COLUMN_TYPE AS type, IS_NULLABLE AS nullable, " +
		"COLUMN_DEFAULT AS default_value, EXTRA AS extra " +
		"FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" AND TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset) +
		" ORDER BY ORDINAL_POSITION"
	result, err := h.query(ctx, query, dbadapter.MaxRows)
	if err != nil {
		return nil, mysqlProtocolError("DESCRIBE_FAILED", err)
	}
	if len(result.Rows) == 0 {
		return map[string]interface{}{
			"kind":      firstNonEmpty(strings.TrimSpace(payload.Kind), "table"),
			"name":      name,
			"catalog":   catalog,
			"sql":       createSQL,
			"columns":       []map[string]interface{}{},
			"indexes":       []map[string]interface{}{},
			"foreign_keys":  []map[string]interface{}{},
			"referenced_by": []map[string]interface{}{},
			"truncated":     result.Truncated,
		}, nil
	}

	indexes := make(map[string]int)
	for _, column := range []string{"name", "type", "nullable", "default_value", "extra"} {
		index, err := resultColumnIndex(result, column)
		if err != nil {
			return nil, mysqlProtocolError("DESCRIBE_FAILED", err)
		}
		indexes[column] = index
	}
	columns := make([]map[string]interface{}, 0, len(result.Rows))
	for _, row := range result.Rows {
		column := map[string]interface{}{
			"name":     resultCellString(row[indexes["name"]]),
			"type":     resultCellString(row[indexes["type"]]),
			"nullable": strings.EqualFold(resultCellString(row[indexes["nullable"]]), "YES"),
			"extra":    resultCellString(row[indexes["extra"]]),
		}
		if row[indexes["default_value"]] != nil {
			column["default"] = resultCellString(row[indexes["default_value"]])
		} else {
			column["default"] = nil
		}
		columns = append(columns, column)
	}
	indexDetails, indexTruncated, err := h.describeIndexes(ctx, catalog, name)
	if err != nil {
		return nil, mysqlProtocolError("DESCRIBE_FAILED", err)
	}
	foreignKeys, foreignKeyTruncated, err := h.describeForeignKeys(ctx, catalog, name, false)
	if err != nil {
		return nil, mysqlProtocolError("DESCRIBE_FAILED", err)
	}
	referencedBy, referencedByTruncated, err := h.describeForeignKeys(ctx, catalog, name, true)
	if err != nil {
		return nil, mysqlProtocolError("DESCRIBE_FAILED", err)
	}
	return map[string]interface{}{
		"kind":          firstNonEmpty(strings.TrimSpace(payload.Kind), "table"),
		"name":          name,
		"catalog":       catalog,
		"sql":           createSQL,
		"columns":       columns,
		"indexes":       indexDetails,
		"foreign_keys":  foreignKeys,
		"referenced_by": referencedBy,
		"truncated":     result.Truncated || indexTruncated || foreignKeyTruncated || referencedByTruncated,
	}, nil
}

func (h *Handler) describeCreateSQL(ctx context.Context, catalog, name, kind string) (string, error) {
	objectSQL, err := mysqlQualifiedIdentifier(catalog, name)
	if err != nil {
		return "", err
	}
	statement := "/* taskdeck_describe_create */ SHOW CREATE TABLE " + objectSQL
	columnName := "Create Table"
	if kind == "view" {
		statement = "/* taskdeck_describe_create */ SHOW CREATE VIEW " + objectSQL
		columnName = "Create View"
	}
	result, err := h.query(ctx, statement, 1)
	if err != nil {
		return "", err
	}
	if len(result.Rows) == 0 {
		return "", nil
	}
	index, err := resultColumnIndex(result, columnName)
	if err != nil {
		if len(result.Columns) < 2 || len(result.Rows[0]) < 2 {
			return "", err
		}
		index = 1
	}
	return resultCellString(result.Rows[0][index]), nil
}

func (h *Handler) describeIndexes(ctx context.Context, catalog, name string) ([]map[string]interface{}, bool, error) {
	query := "/* taskdeck_describe_indexes */ SELECT INDEX_NAME AS name, NON_UNIQUE AS non_unique, " +
		"COLUMN_NAME AS column_name, SEQ_IN_INDEX AS seq, INDEX_TYPE AS index_type " +
		"FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" AND TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset) +
		" ORDER BY INDEX_NAME, SEQ_IN_INDEX"
	result, err := h.query(ctx, query, dbadapter.MaxRows)
	if err != nil {
		return nil, false, err
	}
	if len(result.Rows) == 0 {
		return []map[string]interface{}{}, result.Truncated, nil
	}
	fields := map[string]int{}
	for _, field := range []string{"name", "non_unique", "column_name", "seq", "index_type"} {
		index, err := resultColumnIndex(result, field)
		if err != nil {
			return nil, false, err
		}
		fields[field] = index
	}
	indexes := make([]map[string]interface{}, 0, len(result.Rows))
	for _, row := range result.Rows {
		indexes = append(indexes, map[string]interface{}{
			"name":        resultCellString(row[fields["name"]]),
			"column_name": resultCellString(row[fields["column_name"]]),
			"sequence":    resultCellString(row[fields["seq"]]),
			"unique":      resultCellString(row[fields["non_unique"]]) == "0",
			"type":        resultCellString(row[fields["index_type"]]),
		})
	}
	return indexes, result.Truncated, nil
}


func (h *Handler) describeForeignKeys(ctx context.Context, catalog, name string, incoming bool) ([]map[string]interface{}, bool, error) {
	marker := "/* taskdeck_describe_foreign_keys */ "
	where := "k.TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" AND k.TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset) +
		" AND k.REFERENCED_TABLE_NAME IS NOT NULL"
	if incoming {
		marker = "/* taskdeck_describe_referenced_by */ "
		where = "k.REFERENCED_TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
			" AND k.REFERENCED_TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset)
	}
	query := marker +
		"SELECT k.CONSTRAINT_NAME AS name, k.TABLE_SCHEMA AS catalog, k.TABLE_NAME AS table_name, " +
		"k.COLUMN_NAME AS column_name, k.REFERENCED_TABLE_SCHEMA AS referenced_catalog, " +
		"k.REFERENCED_TABLE_NAME AS referenced_table, k.REFERENCED_COLUMN_NAME AS referenced_column, " +
		"k.ORDINAL_POSITION AS seq, r.UPDATE_RULE AS update_rule, r.DELETE_RULE AS delete_rule " +
		"FROM information_schema.KEY_COLUMN_USAGE k " +
		"LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS r ON " +
		"r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME " +
		"AND r.TABLE_NAME = k.TABLE_NAME WHERE " + where +
		" ORDER BY k.CONSTRAINT_NAME, k.ORDINAL_POSITION"
	result, err := h.query(ctx, query, dbadapter.MaxRows)
	if err != nil {
		return nil, false, err
	}
	if len(result.Rows) == 0 {
		return []map[string]interface{}{}, result.Truncated, nil
	}
	fields := map[string]int{}
	for _, field := range []string{
		"name", "catalog", "table_name", "column_name", "referenced_catalog",
		"referenced_table", "referenced_column", "seq", "update_rule", "delete_rule",
	} {
		index, err := resultColumnIndex(result, field)
		if err != nil {
			return nil, false, err
		}
		fields[field] = index
	}
	rows := make([]map[string]interface{}, 0, len(result.Rows))
	for _, row := range result.Rows {
		rows = append(rows, map[string]interface{}{
			"name":              resultCellString(row[fields["name"]]),
			"catalog":           resultCellString(row[fields["catalog"]]),
			"table":             resultCellString(row[fields["table_name"]]),
			"column":            resultCellString(row[fields["column_name"]]),
			"referenced_catalog": resultCellString(row[fields["referenced_catalog"]]),
			"referenced_table":  resultCellString(row[fields["referenced_table"]]),
			"referenced_column": resultCellString(row[fields["referenced_column"]]),
			"sequence":          resultCellString(row[fields["seq"]]),
			"update_rule":       resultCellString(row[fields["update_rule"]]),
			"delete_rule":       resultCellString(row[fields["delete_rule"]]),
		})
	}
	return rows, result.Truncated, nil
}

type mysqlBrowseColumn struct {
	Name         string
	Type         string
	Nullable     bool
	CharacterSet string
	Collation    string
}

type mysqlIndexColumn struct {
	IndexName string
	Name      string
	Nullable  bool
}



func (h *Handler) objectAction(ctx context.Context, payload dbadapter.ObjectActionPayload) (interface{}, *dbadapter.ProtocolError) {
	kind := strings.ToLower(strings.TrimSpace(payload.Kind))
	if kind == "database" {
		return h.databaseAction(ctx, payload)
	}
	if kind != "" && kind != "table" && kind != "view" {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_TYPE_UNSUPPORTED", Message: "MySQL object action supports tables and views only"}
	}
	catalog := firstNonEmpty(payload.Catalog, payload.Schema, h.config.Database)
	if catalog == "" {
		return nil, &dbadapter.ProtocolError{Code: "CATALOG_REQUIRED", Message: "MySQL catalog/database is required"}
	}
	objectSQL, err := mysqlQualifiedIdentifier(catalog, payload.Name)
	if err != nil {
		return nil, mysqlProtocolError("INVALID_OBJECT", err)
	}
	switch payload.Action {
	case "count_rows":
		result, err := h.query(ctx, "/* taskdeck_count */ SELECT COUNT(*) AS row_count FROM "+objectSQL, 1)
		if err != nil {
			return nil, mysqlProtocolError("COUNT_FAILED", err)
		}
		if len(result.Rows) != 1 {
			return nil, &dbadapter.ProtocolError{Code: "COUNT_FAILED", Message: "MySQL count returned no row"}
		}
		index, err := resultColumnIndex(result, "row_count")
		if err != nil {
			return nil, mysqlProtocolError("COUNT_FAILED", err)
		}
		count, err := strconv.ParseInt(strings.TrimSpace(resultCellString(result.Rows[0][index])), 10, 64)
		if err != nil {
			return nil, mysqlProtocolError("COUNT_FAILED", err)
		}
		out := dbadapter.ObjectActionResult{Count: &count}
		return out, nil
	case "truncate":
		if h.config.ReadOnly {
			return nil, &dbadapter.ProtocolError{Code: "READ_ONLY", Message: "MySQL connection is read-only"}
		}
		if kind == "view" {
			return nil, &dbadapter.ProtocolError{Code: "OBJECT_TYPE_UNSUPPORTED", Message: "MySQL views cannot be truncated"}
		}
		if _, err := runClient(ctx, h.client, h.config, "/* taskdeck_object_action */ TRUNCATE TABLE "+objectSQL); err != nil {
			return nil, mysqlProtocolError("TRUNCATE_FAILED", err)
		}
		return dbadapter.ObjectActionResult{Message: "Table truncated"}, nil
	case "drop":
		if h.config.ReadOnly {
			return nil, &dbadapter.ProtocolError{Code: "READ_ONLY", Message: "MySQL connection is read-only"}
		}
		statement := "DROP TABLE " + objectSQL
		if kind == "view" {
			statement = "DROP VIEW " + objectSQL
		}
		if _, err := runClient(ctx, h.client, h.config, "/* taskdeck_object_action */ "+statement); err != nil {
			return nil, mysqlProtocolError("DROP_FAILED", err)
		}
		return dbadapter.ObjectActionResult{Message: "Object dropped"}, nil
	default:
		return nil, &dbadapter.ProtocolError{Code: "INVALID_OBJECT_ACTION", Message: "Unsupported MySQL object action"}
	}
}


func (h *Handler) databaseAction(ctx context.Context, payload dbadapter.ObjectActionPayload) (interface{}, *dbadapter.ProtocolError) {
	if payload.Action != "create" && payload.Action != "drop" && payload.Action != "inspect" {
		return nil, &dbadapter.ProtocolError{Code: "INVALID_OBJECT_ACTION", Message: "Database supports create, inspect and drop only"}
	}
	if h.config.ReadOnly && payload.Action != "inspect" {
		return nil, &dbadapter.ProtocolError{Code: "READ_ONLY", Message: "MySQL connection is read-only"}
	}
	if payload.Catalog != "" || payload.Schema != "" {
		return nil, &dbadapter.ProtocolError{Code: "INVALID_OBJECT_ACTION", Message: "Database action must not specify a parent catalog or schema"}
	}
	name := strings.TrimSpace(payload.Name)
	if len([]rune(name)) > 64 {
		return nil, &dbadapter.ProtocolError{Code: "INVALID_OBJECT", Message: "MySQL database name exceeds 64 characters"}
	}
	quoted, err := mysqlIdentifier(name)
	if err != nil {
		return nil, mysqlProtocolError("INVALID_OBJECT", err)
	}
	if payload.Action == "inspect" {
		return h.inspectDatabase(ctx, name)
	}
	command := "CREATE DATABASE " + quoted
	message := "Database created"
	if payload.Collation != "" {
		switch payload.Collation {
		case "utf8mb4_unicode_ci", "utf8mb4_general_ci", "utf8mb4_bin":
			command += " CHARACTER SET utf8mb4 COLLATE " + payload.Collation
		default:
			return nil, &dbadapter.ProtocolError{Code: "INVALID_OBJECT", Message: "Unsupported database collation"}
		}
	}
	if payload.Action == "drop" {
		switch strings.ToLower(name) {
		case "mysql", "information_schema", "performance_schema", "sys":
			return nil, &dbadapter.ProtocolError{Code: "PROTECTED_DATABASE", Message: "System databases cannot be dropped from TaskDeck"}
		}
		if h.config.Database != "" && strings.EqualFold(name, h.config.Database) {
			return nil, &dbadapter.ProtocolError{Code: "ACTIVE_DATABASE", Message: "The connection's configured database cannot be dropped. Connect using a different default database first"}
		}
		command = "DROP DATABASE " + quoted
		message = "Database dropped"
	}
	// DDL must not rely on the configured default schema; the target is an explicit identifier.
	config := h.config
	config.Database = ""
	if _, err := runClient(ctx, h.client, config, "/* taskdeck_object_action */ "+command); err != nil {
		if payload.Action == "create" {
			return nil, mysqlProtocolError("CREATE_DATABASE_FAILED", err)
		}
		return nil, mysqlProtocolError("DROP_DATABASE_FAILED", err)
	}
	return dbadapter.ObjectActionResult{Message: message}, nil
}

// inspectDatabase uses a hex-encoded identifier value in a fixed query. No user SQL
// is interpolated as executable syntax, including under NO_BACKSLASH_ESCAPES.
func (h *Handler) inspectDatabase(ctx context.Context, name string) (interface{}, *dbadapter.ProtocolError) {
	target := mysqlTextExpression(name, h.config.Charset)
	statement := "/* taskdeck_database_inspect */ SELECT " +
		"s.DEFAULT_CHARACTER_SET_NAME AS charset, s.DEFAULT_COLLATION_NAME AS collation, " +
		"(SELECT COUNT(*) FROM information_schema.TABLES t WHERE t.TABLE_SCHEMA=s.SCHEMA_NAME AND t.TABLE_TYPE='BASE TABLE') AS table_count, " +
		"(SELECT COUNT(*) FROM information_schema.TABLES t WHERE t.TABLE_SCHEMA=s.SCHEMA_NAME AND t.TABLE_TYPE='VIEW') AS view_count, " +
		"(SELECT COALESCE(SUM(t.DATA_LENGTH + t.INDEX_LENGTH),0) FROM information_schema.TABLES t WHERE t.TABLE_SCHEMA=s.SCHEMA_NAME AND t.TABLE_TYPE='BASE TABLE') AS size_bytes " +
		"FROM information_schema.SCHEMATA s WHERE s.SCHEMA_NAME=" + target + " LIMIT 1"
	result, err := h.query(ctx, statement, 1)
	if err != nil {
		return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err)
	}
	if len(result.Rows) == 0 {
		return nil, &dbadapter.ProtocolError{Code: "DATABASE_NOT_FOUND", Message: "Database not found or not visible to this account"}
	}
	row := result.Rows[0]
	cell := func(name string) (string, error) {
		index, err := resultColumnIndex(result, name)
		if err != nil { return "", err }
		if index >= len(row) { return "", fmt.Errorf("missing database info cell %q", name) }
		return resultCellString(row[index]), nil
	}
	charset, err := cell("charset")
	if err != nil { return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err) }
	collation, err := cell("collation")
	if err != nil { return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err) }
	readStat := func(column string) (int64, error) {
		value, err := cell(column)
		if err != nil { return 0, err }
		return strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	}
	tables, err := readStat("table_count")
	if err != nil { return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err) }
	views, err := readStat("view_count")
	if err != nil { return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err) }
	size, err := readStat("size_bytes")
	if err != nil { return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err) }
	info := dbadapter.DatabaseInfo{Charset:charset, Collation:collation, TableCount:tables, ViewCount:views, ApproxSizeBytes:size}
	if err := dbadapter.ValidateObjectActionResult(dbadapter.ObjectActionResult{DatabaseInfo:&info}); err != nil {
		return nil, mysqlProtocolError("INSPECT_DATABASE_FAILED", err)
	}
	return dbadapter.ObjectActionResult{DatabaseInfo:&info}, nil
}

func (h *Handler) mutateRows(ctx context.Context, payload dbadapter.MutateRowsPayload) (interface{}, *dbadapter.ProtocolError) {
	kind := strings.ToLower(strings.TrimSpace(payload.Kind))
	if kind == "view" {
		return nil, &dbadapter.ProtocolError{Code: "READ_ONLY_OBJECT", Message: "MySQL views are not mutated by the grid editor"}
	}
	if kind != "" && kind != "table" {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_TYPE_UNSUPPORTED", Message: "MySQL row mutations support tables only"}
	}
	catalog := firstNonEmpty(payload.Catalog, payload.Schema, h.config.Database)
	if catalog == "" {
		return nil, &dbadapter.ProtocolError{Code: "CATALOG_REQUIRED", Message: "MySQL catalog/database is required"}
	}
	columns, identityColumns, err := h.browseMetadata(ctx, catalog, payload.Name)
	if err != nil {
		return nil, mysqlProtocolError("MUTATION_METADATA_FAILED", err)
	}
	if len(columns) == 0 {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_NOT_FOUND", Message: "MySQL table has no visible columns"}
	}
	columnByName := make(map[string]mysqlBrowseColumn, len(columns))
	for _, column := range columns {
		columnByName[strings.ToLower(column.Name)] = column
	}
	tableSQL, err := mysqlQualifiedIdentifier(catalog, payload.Name)
	if err != nil {
		return nil, mysqlProtocolError("INVALID_OBJECT", err)
	}
	needsIdentity := false
	for _, mutation := range payload.Mutations {
		if mutation.Action == "update" || mutation.Action == "delete" {
			needsIdentity = true
			break
		}
	}
	if needsIdentity && len(identityColumns) == 0 {
		return nil, &dbadapter.ProtocolError{
			Code: "ROW_IDENTITY_UNAVAILABLE",
			Message: "MySQL table has no non-null primary or unique key for safe update/delete",
		}
	}

	results := make([]dbadapter.RowMutationResult, 0, len(payload.Mutations))
	for mutationIndex, mutation := range payload.Mutations {
		statement, buildErr := buildMySQLMutation(tableSQL, columnByName, identityColumns, mutation, h.config.Charset)
		item := dbadapter.RowMutationResult{Index: mutationIndex, Action: mutation.Action}
		if buildErr != nil {
			item.Error = mysqlProtocolError("INVALID_MUTATION", buildErr)
			results = append(results, item)
			continue
		}
		affected, runErr := h.executeAffectedRows(ctx, statement)
		if runErr != nil {
			item.Error = mysqlProtocolError("MUTATION_FAILED", runErr)
			results = append(results, item)
			continue
		}
		item.AffectedRows = affected
		if affected != 1 {
			item.Error = &dbadapter.ProtocolError{
				Code: "ROW_NOT_CHANGED",
				Message: fmt.Sprintf("MySQL %s affected %d rows; expected exactly 1", mutation.Action, affected),
			}
		}
		results = append(results, item)
	}
	out := dbadapter.MutateRowsResult{Results: results}
	if err := dbadapter.ValidateMutateRowsResult(out); err != nil {
		return nil, mysqlProtocolError("MUTATION_RESULT_FAILED", err)
	}
	return out, nil
}

func buildMySQLMutation(tableSQL string, columns map[string]mysqlBrowseColumn, identityColumns []string, mutation dbadapter.RowMutation, charset ...string) (string, error) {
	switch mutation.Action {
	case "insert":
		assignments, values, err := mysqlMutationValues(columns, mutation.Values, charset...)
		if err != nil {
			return "", err
		}
		return "INSERT INTO " + tableSQL + " (" + strings.Join(assignments, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")", nil
	case "update":
		where, err := mysqlMutationIdentity(columns, identityColumns, mutation.Identity, charset...)
		if err != nil {
			return "", err
		}
		names, values, err := mysqlMutationValues(columns, mutation.Values, charset...)
		if err != nil {
			return "", err
		}
		sets := make([]string, len(names))
		for i := range names {
			sets[i] = names[i] + " = " + values[i]
		}
		return "UPDATE " + tableSQL + " SET " + strings.Join(sets, ", ") + " WHERE " + where, nil
	case "delete":
		where, err := mysqlMutationIdentity(columns, identityColumns, mutation.Identity, charset...)
		if err != nil {
			return "", err
		}
		return "DELETE FROM " + tableSQL + " WHERE " + where, nil
	default:
		return "", fmt.Errorf("unsupported MySQL mutation %q", mutation.Action)
	}
}

func mysqlMutationValues(columns map[string]mysqlBrowseColumn, values map[string]interface{}, charset ...string) ([]string, []string, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	names := make([]string, 0, len(keys))
	expressions := make([]string, 0, len(keys))
	for _, key := range keys {
		column, ok := columns[strings.ToLower(strings.TrimSpace(key))]
		if !ok {
			return nil, nil, fmt.Errorf("unknown MySQL column %q", key)
		}
		quoted, err := mysqlIdentifier(column.Name)
		if err != nil {
			return nil, nil, err
		}
		value, err := mysqlValueExpression(values[key], charset...)
		if err != nil {
			return nil, nil, fmt.Errorf("column %q: %w", column.Name, err)
		}
		names = append(names, quoted)
		expressions = append(expressions, value)
	}
	return names, expressions, nil
}

func mysqlMutationIdentity(columns map[string]mysqlBrowseColumn, identityColumns []string, identity map[string]interface{}, charset ...string) (string, error) {
	if len(identityColumns) == 0 {
		return "", fmt.Errorf("MySQL row identity is unavailable")
	}
	provided := make(map[string]interface{}, len(identity))
	for key, value := range identity {
		provided[strings.ToLower(strings.TrimSpace(key))] = value
	}
	if len(provided) != len(identityColumns) {
		return "", fmt.Errorf("MySQL row identity does not match the stable key")
	}
	parts := make([]string, 0, len(identityColumns))
	for _, identityColumn := range identityColumns {
		column, ok := columns[strings.ToLower(identityColumn)]
		if !ok {
			return "", fmt.Errorf("MySQL identity column %q is unavailable", identityColumn)
		}
		value, ok := provided[strings.ToLower(identityColumn)]
		if !ok || value == nil {
			return "", fmt.Errorf("MySQL identity column %q is missing", identityColumn)
		}
		quoted, err := mysqlIdentifier(column.Name)
		if err != nil {
			return "", err
		}
		expression, err := mysqlIdentityValueExpression(column, value, charset...)
		if err != nil {
			return "", err
		}
		parts = append(parts, quoted+" = "+expression)
	}
	return strings.Join(parts, " AND "), nil
}

func (h *Handler) executeAffectedRows(ctx context.Context, statement string) (int64, error) {
	result, err := h.query(ctx, "/* taskdeck_mutation */ "+statement+"; SELECT ROW_COUNT() AS affected_rows", 1)
	if err != nil {
		return 0, err
	}
	if len(result.Rows) != 1 {
		return 0, fmt.Errorf("MySQL mutation did not return affected row count")
	}
	index, err := resultColumnIndex(result, "affected_rows")
	if err != nil {
		return 0, err
	}
	value := strings.TrimSpace(resultCellString(result.Rows[0][index]))
	affected, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse MySQL affected row count %q: %w", value, err)
	}
	return affected, nil
}


func mysqlBlobColumnType(columnType string) bool {
	typeName := strings.ToLower(strings.TrimSpace(columnType))
	switch {
	case typeName == "blob", typeName == "tinyblob", typeName == "mediumblob", typeName == "longblob":
		return true
	case strings.HasPrefix(typeName, "blob("),
		strings.HasPrefix(typeName, "tinyblob("),
		strings.HasPrefix(typeName, "mediumblob("),
		strings.HasPrefix(typeName, "longblob("),
		strings.HasPrefix(typeName, "binary("),
		strings.HasPrefix(typeName, "varbinary("):
		return true
	}
	return false
}

// mysqlBrowseProjection turns only binary columns into lossless hexadecimal
// text. Works with MySQL and MariaDB CLI, including clients that cannot
// transport raw BLOB bytes as valid XML. CONCAT preserves SQL NULL values.
func mysqlBrowseProjection(columns []mysqlBrowseColumn, charset ...string) (string, error) {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		quoted, err := mysqlIdentifier(column.Name)
		if err != nil {
			return "", err
		}
		if mysqlBlobColumnType(column.Type) {
			parts = append(parts, "CONVERT(CONCAT('0x', HEX("+quoted+")) USING "+mysqlSQLCharset(charset...)+") AS "+quoted)
		} else {
			parts = append(parts, quoted)
		}
	}
	return strings.Join(parts, ", "), nil
}

func (h *Handler) browseRows(ctx context.Context, payload dbadapter.BrowseRowsPayload) (interface{}, *dbadapter.ProtocolError) {
	catalog := firstNonEmpty(payload.Catalog, payload.Schema, h.config.Database)
	if catalog == "" {
		return nil, &dbadapter.ProtocolError{Code: "CATALOG_REQUIRED", Message: "MySQL catalog/database is required"}
	}
	kind := strings.ToLower(strings.TrimSpace(payload.Kind))
	if kind != "" && kind != "table" && kind != "view" {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_TYPE_UNSUPPORTED", Message: "MySQL row browser supports tables and views"}
	}
	columns, identity, err := h.browseMetadata(ctx, catalog, payload.Name)
	if err != nil {
		return nil, mysqlProtocolError("BROWSE_METADATA_FAILED", err)
	}
	if len(columns) == 0 {
		return nil, &dbadapter.ProtocolError{Code: "OBJECT_NOT_FOUND", Message: "MySQL table/view has no visible columns"}
	}
	columnByName := make(map[string]mysqlBrowseColumn, len(columns))
	for _, column := range columns {
		columnByName[strings.ToLower(column.Name)] = column
	}
	tableSQL, err := mysqlQualifiedIdentifier(catalog, payload.Name)
	if err != nil {
		return nil, mysqlProtocolError("INVALID_OBJECT", err)
	}

	whereParts := make([]string, 0, len(payload.Filters))
	for _, filter := range payload.Filters {
		column, ok := columnByName[strings.ToLower(filter.Column)]
		if !ok {
			return nil, &dbadapter.ProtocolError{Code: "INVALID_FILTER", Message: fmt.Sprintf("unknown MySQL filter column %q", filter.Column)}
		}
		expression, err := mysqlFilterExpression(column.Name, filter, h.config.Charset)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_FILTER", err)
		}
		whereParts = append(whereParts, expression)
	}

	orderParts := make([]string, 0, len(payload.Sort))
	for _, sortItem := range payload.Sort {
		column, ok := columnByName[strings.ToLower(sortItem.Column)]
		if !ok {
			return nil, &dbadapter.ProtocolError{Code: "INVALID_SORT", Message: fmt.Sprintf("unknown MySQL sort column %q", sortItem.Column)}
		}
		quoted, err := mysqlIdentifier(column.Name)
		if err != nil {
			return nil, mysqlProtocolError("INVALID_SORT", err)
		}
		orderParts = append(orderParts, quoted+" "+strings.ToUpper(sortItem.Direction))
	}
	if len(orderParts) == 0 {
		for _, name := range identity {
			quoted, err := mysqlIdentifier(name)
			if err != nil {
				return nil, mysqlProtocolError("INVALID_IDENTITY", err)
			}
			orderParts = append(orderParts, quoted+" ASC")
		}
	}

	fetchLimit := payload.Limit
	if fetchLimit < dbadapter.MaxRows {
		fetchLimit++
	}
	projection, err := mysqlBrowseProjection(columns, h.config.Charset)
	if err != nil {
		return nil, mysqlProtocolError("BROWSE_FAILED", err)
	}
	query := "/* taskdeck_browse */ SELECT " + projection + " FROM " + tableSQL
	if len(whereParts) != 0 {
		query += " WHERE " + strings.Join(whereParts, " AND ")
	}
	if len(orderParts) != 0 {
		query += " ORDER BY " + strings.Join(orderParts, ", ")
	}
	query += " LIMIT " + strconv.Itoa(fetchLimit) + " OFFSET " + strconv.Itoa(payload.Offset)

	result, err := h.query(ctx, query, fetchLimit)
	if err != nil {
		return nil, mysqlProtocolError("BROWSE_FAILED", err)
	}
	hasMore := len(result.Rows) > payload.Limit
	if hasMore {
		result.Rows = result.Rows[:payload.Limit]
	} else if payload.Limit == dbadapter.MaxRows && len(result.Rows) == payload.Limit {
		hasMore = true
	}

	identitySet := make(map[string]struct{}, len(identity))
	for _, name := range identity {
		identitySet[strings.ToLower(name)] = struct{}{}
	}
	editable := !h.config.ReadOnly && kind != "view" && len(identity) != 0
	reason := ""
	switch {
	case h.config.ReadOnly:
		reason = "Connection is read-only"
	case kind == "view":
		reason = "Views are opened read-only"
	case len(identity) == 0:
		reason = "No non-null primary or unique key is available for stable row identity"
	}

	browseColumns := make([]dbadapter.BrowseColumn, len(result.Columns))
	resultIndex := make(map[string]int, len(result.Columns))
	for i, resultColumn := range result.Columns {
		meta, ok := columnByName[strings.ToLower(resultColumn.Name)]
		if !ok {
			return nil, &dbadapter.ProtocolError{Code: "BROWSE_FAILED", Message: fmt.Sprintf("MySQL result returned unknown column %q", resultColumn.Name)}
		}
		_, isIdentity := identitySet[strings.ToLower(meta.Name)]
		browseColumns[i] = dbadapter.BrowseColumn{
			Name: meta.Name, Type: meta.Type, Nullable: meta.Nullable,
			Editable: editable, Identity: isIdentity,
		}
		resultIndex[strings.ToLower(meta.Name)] = i
	}
	rows := make([]dbadapter.BrowseRow, 0, len(result.Rows))
	for _, source := range result.Rows {
		row := dbadapter.BrowseRow{Values: append([]interface{}(nil), source...)}
		if len(identity) != 0 {
			row.Identity = make(map[string]interface{}, len(identity))
			for _, identityColumn := range identity {
				index, ok := resultIndex[strings.ToLower(identityColumn)]
				if !ok {
					return nil, &dbadapter.ProtocolError{Code: "BROWSE_FAILED", Message: "MySQL identity column is missing from row result"}
				}
				row.Identity[identityColumn] = source[index]
			}
		}
		rows = append(rows, row)
	}
	out := dbadapter.BrowseRowsResult{
		Columns: browseColumns, Rows: rows, Offset: payload.Offset, Limit: payload.Limit,
		HasMore: hasMore, Editable: editable, EditabilityReason: reason,
	}
	if err := dbadapter.ValidateBrowseRowsResult(out); err != nil {
		return nil, mysqlProtocolError("BROWSE_RESULT_FAILED", err)
	}
	return out, nil
}

func (h *Handler) browseMetadata(ctx context.Context, catalog, name string) ([]mysqlBrowseColumn, []string, error) {
	return h.browseMetadataWith(ctx,catalog,name,h.query,false)
}

func (h *Handler) browseMetadataWith(ctx context.Context,catalog,name string,query func(context.Context,string,int)(dbadapter.ExecuteResult,error), exact bool)([]mysqlBrowseColumn,[]string,error){
	binary := ""
	if exact {binary="BINARY "}
	columnsQuery := "SELECT COLUMN_NAME AS name, COLUMN_TYPE AS type, IS_NULLABLE AS nullable, " +
		"CHARACTER_SET_NAME AS character_set, COLLATION_NAME AS collation " +
		"FROM information_schema.COLUMNS WHERE "+binary+"TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" AND "+binary+"TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset) + " ORDER BY ORDINAL_POSITION"
	columnResult, err := query(ctx, columnsQuery, dbadapter.MaxRows)
	if err != nil {
		return nil, nil, err
	}
	if exact && columnResult.Truncated {
		return nil,nil,fmt.Errorf("incomplete column metadata")
	}
	if len(columnResult.Rows) == 0 {
		return []mysqlBrowseColumn{}, nil, nil
	}
	nameIndex, err := resultColumnIndex(columnResult, "name")
	if err != nil {
		return nil, nil, err
	}
	typeIndex, err := resultColumnIndex(columnResult, "type")
	if err != nil {
		return nil, nil, err
	}
	nullableIndex, err := resultColumnIndex(columnResult, "nullable")
	if err != nil {
		return nil, nil, err
	}
	characterSetIndex, err := resultColumnIndex(columnResult, "character_set")
	if err != nil {
		return nil, nil, err
	}
	collationIndex, err := resultColumnIndex(columnResult, "collation")
	if err != nil {
		return nil, nil, err
	}
	columns := make([]mysqlBrowseColumn, 0, len(columnResult.Rows))
	for _, row := range columnResult.Rows {
		columns = append(columns, mysqlBrowseColumn{
			Name:         resultCellString(row[nameIndex]),
			Type:         resultCellString(row[typeIndex]),
			Nullable:     strings.EqualFold(resultCellString(row[nullableIndex]), "YES"),
			CharacterSet: resultCellString(row[characterSetIndex]),
			Collation:    resultCellString(row[collationIndex]),
		})
	}

	indexQuery := "SELECT INDEX_NAME AS index_name, COLUMN_NAME AS column_name, SEQ_IN_INDEX AS seq, " +
		"NULLABLE AS nullable FROM information_schema.STATISTICS WHERE "+binary+"TABLE_SCHEMA = " + mysqlTextExpression(catalog, h.config.Charset) +
		" AND "+binary+"TABLE_NAME = " + mysqlTextExpression(name, h.config.Charset) + " AND NON_UNIQUE = 0 " +
		"ORDER BY CASE WHEN INDEX_NAME = 'PRIMARY' THEN 0 ELSE 1 END, INDEX_NAME, SEQ_IN_INDEX"
	indexResult, err := query(ctx, indexQuery, dbadapter.MaxRows)
	if err != nil {
		return nil, nil, err
	}
	if exact && indexResult.Truncated {return nil,nil,fmt.Errorf("incomplete index metadata")}
	identity, err := chooseMySQLIdentity(indexResult)
	if err != nil {
		return nil, nil, err
	}
	return columns, identity, nil
}

func mysqlIdentityCandidates(result dbadapter.ExecuteResult) ([][]string, error) {
	if len(result.Rows) == 0 {
		return nil, nil
	}
	indexNameIndex, err := resultColumnIndex(result, "index_name")
	if err != nil {
		return nil, err
	}
	columnNameIndex, err := resultColumnIndex(result, "column_name")
	if err != nil {
		return nil, err
	}
	nullableIndex, err := resultColumnIndex(result, "nullable")
	if err != nil {
		return nil, err
	}
	var (
		current           string
		candidate         []string
		candidateNullable bool
		candidates        [][]string
	)
	flush := func() {
		if len(candidate) != 0 && !candidateNullable {
			candidates = append(candidates, append([]string(nil), candidate...))
		}
		candidate = nil
		candidateNullable = false
	}
	for _, row := range result.Rows {
		indexName := resultCellString(row[indexNameIndex])
		if current != "" && indexName != current {
			flush()
		}
		current = indexName
		candidate = append(candidate, resultCellString(row[columnNameIndex]))
		candidateNullable = candidateNullable || strings.EqualFold(resultCellString(row[nullableIndex]), "YES")
	}
	flush()
	return candidates, nil
}

func chooseMySQLIdentity(result dbadapter.ExecuteResult) ([]string, error) {
	candidates, err := mysqlIdentityCandidates(result)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	return append([]string(nil), candidates[0]...), nil
}

func mysqlQualifiedIdentifier(catalog, name string) (string, error) {
	catalogSQL, err := mysqlIdentifier(catalog)
	if err != nil {
		return "", err
	}
	nameSQL, err := mysqlIdentifier(name)
	if err != nil {
		return "", err
	}
	return catalogSQL + "." + nameSQL, nil
}

func mysqlIdentifier(value string) (string, error) {
	value = strings.TrimSpace(value)
	if err := validateMySQLIdentifier(value); err != nil {
		return "", err
	}
	return "`" + strings.ReplaceAll(value, "`", "``") + "`", nil
}

func validateMySQLIdentifier(value string) error {
	if value == "" {
		return fmt.Errorf("MySQL identifier is required")
	}
	if len(value) > 512 {
		return fmt.Errorf("MySQL identifier exceeds 512 bytes")
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return fmt.Errorf("MySQL identifier contains unsupported control characters")
	}
	return nil
}

func mysqlFilterExpression(column string, filter dbadapter.RowFilter, charset ...string) (string, error) {
	quoted, err := mysqlIdentifier(column)
	if err != nil {
		return "", err
	}
	switch filter.Operator {
	case "is_null":
		return quoted + " IS NULL", nil
	case "not_null":
		return quoted + " IS NOT NULL", nil
	}
	value, err := mysqlValueExpression(filter.Value, charset...)
	if err != nil {
		return "", err
	}
	if filter.Value == nil {
		switch filter.Operator {
		case "eq":
			return quoted + " IS NULL", nil
		case "ne":
			return quoted + " IS NOT NULL", nil
		default:
			return "", fmt.Errorf("MySQL NULL filter supports only eq/ne/is_null/not_null")
		}
	}
	switch filter.Operator {
	case "eq":
		return quoted + " = " + value, nil
	case "ne":
		return quoted + " <> " + value, nil
	case "lt":
		return quoted + " < " + value, nil
	case "lte":
		return quoted + " <= " + value, nil
	case "gt":
		return quoted + " > " + value, nil
	case "gte":
		return quoted + " >= " + value, nil
	case "contains":
		return quoted + " LIKE CONCAT('%', " + value + ", '%')", nil
	case "starts_with":
		return quoted + " LIKE CONCAT(" + value + ", '%')", nil
	default:
		return "", fmt.Errorf("unsupported MySQL filter operator %q", filter.Operator)
	}
}

func mysqlIdentityValueExpression(column mysqlBrowseColumn, value interface{}, charset ...string) (string, error) {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(column.CharacterSet) == "" {
		return mysqlValueExpression(value, charset...)
	}
	characterSet := strings.TrimSpace(column.CharacterSet)
	if err := validateMySQLCollationToken(characterSet); err != nil {
		return "", fmt.Errorf("column %q character set: %w", column.Name, err)
	}
	expression := "CONVERT(0x" + hex.EncodeToString([]byte(text)) + " USING " + characterSet + ")"
	if collation := strings.TrimSpace(column.Collation); collation != "" {
		if err := validateMySQLCollationToken(collation); err != nil {
			return "", fmt.Errorf("column %q collation: %w", column.Name, err)
		}
		expression += " COLLATE " + collation
	}
	return expression, nil
}

func validateMySQLCollationToken(value string) error {
	if value == "" {
		return fmt.Errorf("MySQL character set/collation is required")
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return fmt.Errorf("unsupported MySQL character set/collation %q", value)
	}
	return nil
}

func mysqlValueExpression(value interface{}, charset ...string) (string, error) {
	switch typed := value.(type) {
	case nil:
		return "NULL", nil
	case string:
		return mysqlTextExpression(typed, charset...), nil
	case bool:
		if typed {
			return "1", nil
		}
		return "0", nil
	case float64:
		return strconv.FormatFloat(typed, 'g', -1, 64), nil
	case float32:
		return strconv.FormatFloat(float64(typed), 'g', -1, 32), nil
	case int:
		return strconv.Itoa(typed), nil
	case int64:
		return strconv.FormatInt(typed, 10), nil
	case int32:
		return strconv.FormatInt(int64(typed), 10), nil
	case uint:
		return strconv.FormatUint(uint64(typed), 10), nil
	case uint64:
		return strconv.FormatUint(typed, 10), nil
	case uint32:
		return strconv.FormatUint(uint64(typed), 10), nil
	case json.Number:
		if _, err := typed.Float64(); err != nil {
			return "", fmt.Errorf("invalid numeric MySQL value %q", typed)
		}
		return string(typed), nil
	default:
		return "", fmt.Errorf("unsupported MySQL scalar value type %T", value)
	}
}

func decodePayload(raw json.RawMessage, target interface{}) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	if _,ok:=target.(*dbadapter.MutateRowsPayload);ok{decoder.UseNumber()}
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid MySQL adapter payload: %w", err)
	}
	return nil
}

func mysqlProtocolError(code string, err error) *dbadapter.ProtocolError {
	message := strings.TrimSpace(err.Error())
	if len(message) > 4096 {
		message = message[:4096]
	}
	return &dbadapter.ProtocolError{Code: code, Message: message}
}

// Hex-encoded string values contain UTF-8 bytes. Applying the transport
// charset (e.g. latin1) to these bytes would corrupt table names and filters.
// Legacy servers support utf8 even if they cannot parse utf8mb4.
func mysqlSQLCharset(configured ...string) string {
	if len(configured) == 0 || strings.TrimSpace(configured[0]) == "" {
		return defaultCharset
	}
	if strings.EqualFold(strings.TrimSpace(configured[0]), "utf8mb4") {
		return "utf8mb4"
	}
	return "utf8"
}

func mysqlTextExpression(value string, charset ...string) string {
	return "CONVERT(0x" + hex.EncodeToString([]byte(value)) + " USING " + mysqlSQLCharset(charset...) + ")"
}

func resultColumnIndex(result dbadapter.ExecuteResult, name string) (int, error) {
	for index, column := range result.Columns {
		if strings.EqualFold(column.Name, name) {
			return index, nil
		}
	}
	names := make([]string, 0, len(result.Columns))
	for _, column := range result.Columns {
		names = append(names, column.Name)
	}
	sort.Strings(names)
	return -1, fmt.Errorf("MySQL result missing column %q; got %v", name, names)
}

func resultCellString(value interface{}) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func RunAdapter(ctx context.Context, taskdeckExecutable string) error {
	handler, err := NewHandler(taskdeckExecutable)
	if err != nil {
		return err
	}
	return dbadapter.Serve(ctx, os.Stdin, os.Stdout, handler)
}
