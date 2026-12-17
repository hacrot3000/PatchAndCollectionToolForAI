package server

import (
 "testing"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
)
func TestExternalMCPDatabaseExactReadBinding(t *testing.T){
 p:=dbprofile.Profile{ID:"db",AdapterID:dbmysql.AdapterID,ReadOnly:true,Transport:dbprofile.TransportDirect,Database:"catalog",Host:"fixture",Username:"reader"}
 m:=dbadapter.Manifest{ID:dbmysql.AdapterID,Kind:dbmysql.AdapterKind,Args:[]string{"--db-adapter","mysql"},Capabilities:dbadapter.CapabilitySet{Connect:true,Execute:true}}
 if !externalReadProfileAllowed(p,m){t.Fatal("read-only fixture denied")}
 a,e:=externalReadBinding("op","SELECT 1",p,m,[]byte("one"));if e!=nil{t.Fatal(e)}
 b,e:=externalReadBinding("op","SELECT 2",p,m,[]byte("one"));if e!=nil||a==b{t.Fatal("query not bound")}
 b,e=externalReadBinding("op","SELECT 1",p,m,[]byte("two"));if e!=nil||a.ProfileFingerprint==b.ProfileFingerprint{t.Fatal("credential not bound")}
 p.ReadOnly=false;if externalReadProfileAllowed(p,m){t.Fatal("writable profile admitted")}
 p.ReadOnly=true;p.Transport=dbprofile.TransportSSHTunnel;if externalReadProfileAllowed(p,m){t.Fatal("unapproved SSH tunnel")}
 for _,raw:=range []string{`{"profile_id":"db","query":"SELECT 1","query":"SELECT 2"}`,`{"profile_id":"db","query":"SELECT 1","owner":"local"}`,`{"profile_id":"../db","query":"SELECT 1"}`}{if _,_,e:=externalMCPDatabaseArguments([]byte(raw));e==nil{t.Fatal(raw)}}
 if id,q,e:=externalMCPDatabaseArguments([]byte(`{"profile_id":"db","query":"SELECT 1"}`));e!=nil||id!="db"||q!="SELECT 1"{t.Fatal(id,q,e)}
 for _,q:=range []string{"DELETE FROM x","SELECT 1; DROP TABLE x","SELECT 1 INTO OUTFILE '/tmp/x'","/*!50000 SELECT 1 */"}{if dbmysql.ValidateExternalReadOnlyStatement(q)==nil{t.Fatal("unsafe statement",q)}}
}
