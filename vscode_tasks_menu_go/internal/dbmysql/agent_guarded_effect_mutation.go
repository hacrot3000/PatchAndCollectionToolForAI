package dbmysql

import (
 "context"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func(h *Handler)handleAgentDeleteEffectMutation(ctx context.Context,request dbadapter.Envelope)(interface{},*dbadapter.ProtocolError){
 if e:=h.requireConnected();e!=nil{return nil,e}
 if h.config.ReadOnly||h.config.CollectLegacyReadOnly{return nil,&dbadapter.ProtocolError{Code:"READ_ONLY",Message:"Effect mutation requires a writable private connection"}}
 if h.transaction!=nil{return nil,&dbadapter.ProtocolError{Code:"TRANSACTION_ACTIVE",Message:"Effect mutation requires its own transaction"}}
 p,err:=dbadapter.DecodeAgentDeleteEffectMutation(request.Payload)
 if err!=nil{return nil,mysqlProtocolError("INVALID_PAYLOAD",err)}
 return h.mutateRowsAgentGuardedWithProof(ctx,p.Mutation,&p.Proof)
}
