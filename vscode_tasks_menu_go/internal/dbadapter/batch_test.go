package dbadapter

import "testing"

func TestNormalizeExecuteBatch(t *testing.T){
	p,err:=NormalizeExecuteBatchPayload(ExecuteBatchPayload{Statements:[]string{" SET @a=1 ","SELECT @a"},MaxRows:12})
	if err!=nil||p.Statements[0]!="SET @a=1"||p.MaxRows!=12{t.Fatalf("unexpected %v %v",p,err)}
	if _,err:=NormalizeExecuteBatchPayload(ExecuteBatchPayload{Statements:[]string{"SELECT 1",""}});err==nil{t.Fatal("accepted blank statement")}
}
