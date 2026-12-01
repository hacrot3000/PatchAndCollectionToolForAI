package ucc

import (
	"strings"
	"testing"
)

func TestCompactCatalogNonEmpty(t *testing.T) {
	out := CompactCatalog()
	if !strings.Contains(out, "UCC ucc-1") || !strings.Contains(out, "pack=") {
		t.Fatalf("catalog: %q", out)
	}
}

func TestDatabaseSelectAdvertisedExampleCompiles(t *testing.T) {
 if !strings.Contains(CompactCatalog(),DatabaseSelectExample){t.Fatal("UCC Manifest omitted the SELECT example")}
 p,err:=Parse(DatabaseSelectExample);if err!=nil{t.Fatal(err)}
 if len(p.Actions)!=1||p.Actions[0]["type"]!="database_select"{t.Fatalf("wrong lowered action: %+v",p.Actions)}
 if _,err=CompileRequest(DatabaseSelectExample);err!=nil{t.Fatalf("advertised SELECT example rejected: %v",err)}
 for _,bad:=range []string{`db SELECT id FROM t`,`db {"profile":"p","select":[],"from":{"table":"t"},"raw_sql":"SELECT 1"}`, "db\n"+strings.TrimPrefix(DatabaseSelectExample,"db ")}{if _,err:=CompileRequest(bad);err==nil{t.Fatalf("invalid SELECT accepted: %s",bad)}}
}
