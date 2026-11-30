package dbmysql

import "testing"

func TestSQLBlockXMLKeepsMultipleResultSets(t *testing.T) {
	xml:=`<?xml version="1.0"?><resultset statement="SELECT @a"><row><field name="a">42</field></row></resultset>
<?xml version="1.0"?><resultset statement="SELECT 2"><row><field name="b">2</field></row></resultset>`
	sets,err:=parseBatchXML([]byte(xml),10)
	if err!=nil{t.Fatal(err)}
	if len(sets)!=2 || sets[0].Result.Rows[0][0]!="42" || sets[1].Statement!="SELECT 2"{t.Fatalf("unexpected result: %#v",sets)}
}
func TestSQLBlockRejectsClientDirectivesAndExtraStatements(t *testing.T) {
	for _,s:=range []string{"DELIMITER $$","SELECT 1; DELETE FROM t","/*! DELETE FROM t */","SELECT 1\n\\! whoami"} {
		if _,err:=ValidateBatchStatement(s);err==nil{t.Fatalf("accepted %q",s)}
	}
	for _,s:=range []string{"SET @a = 42","SELECT @a","SELECT ';'","START TRANSACTION","ROLLBACK"}{
		if _,err:=ValidateBatchStatement(s);err!=nil{t.Fatalf("rejected %q: %v",s,err)}
	}
}

func TestBatchUseCatalog(t *testing.T) {
	for _, tc := range []struct{ sql, want string }{
		{"USE config_tool", "config_tool"},
		{"use other;", "other"},
		{"/* switch */ USE `config-tool`", "config-tool"},
		{"USE `a``b`", "a`b"},
		{"USE config_tool -- comment", "config_tool"},
		{"USE config_tool; ", "config_tool"},
	} {
		s, err := ValidateBatchStatement(tc.sql)
		if err != nil { t.Fatalf("%q: %v", tc.sql, err) }
		got, use, err := BatchUseCatalog(s)
		if err != nil || !use || got != tc.want { t.Fatalf("%q: %q %v %v", tc.sql, got, use, err) }
	}
	for _, sql := range []string{"USE", "USE db extra", "USE db; DROP TABLE t", "USE 'db'", "USE db.other", "USE `a\\b`"} {
		if _, err := ValidateBatchStatement(sql); err == nil { t.Fatalf("accepted invalid USE: %q", sql) }
	}
}
