package server
import(
 "testing"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
)
func TestExternalMCPDatabaseMutationUsesNativeGuard(t *testing.T){
 req,e:=parseExternalDBMutation([]byte(`{"profile_id":"db","database":"catalog","table":"items","mutations":[{"action":"update","identity":{"id":1},"values":{"name":"fixture"}}]}`))
 if e!=nil||!req.MutatePayload().AgentGuarded||len(req.Required())!=1{t.Fatal(req,e)}
 for _,raw:=range []string{
 `{"profile_id":"db","query":"DELETE FROM items"}`,
 `{"profile_id":"db","database":"catalog","table":"items","mutations":[{"action":"delete"}]}`,
 `{"profile_id":"db","database":"catalog","table":"items","mutations":[{"action":"delete","identity":{"id":1}}],"use_reviewed_delete_effects":true}`,
 `{"profile_id":"db","database":"catalog","table":"items","create":{"columns":[{"name":"id","type":"integer"}]}}`,
 }{if _,e=parseExternalDBMutation([]byte(raw));e==nil{t.Fatal(raw)}}
 p:=dbprofile.Profile{ID:"db",AdapterID:dbmysql.AdapterID,Transport:dbprofile.TransportDirect,Database:"catalog",Host:"fixture",Username:"writer"}
 m:=dbadapter.Manifest{ID:dbmysql.AdapterID,Kind:dbmysql.AdapterKind,Args:[]string{"--db-adapter","mysql"},Capabilities:dbadapter.CapabilitySet{Connect:true,Execute:true,MutateRows:true}}
 if !externalWriteProfileAllowed(p,m){t.Fatal("valid fixture denied")}
 p.ReadOnly=true;if externalWriteProfileAllowed(p,m){t.Fatal("read-only write")}
 if _,e=externalMutationReceipt(req,dbadapter.MutateRowsResult{});e==nil{t.Fatal("missing row receipt")}
}
