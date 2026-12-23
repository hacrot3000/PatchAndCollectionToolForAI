package server

import(
 "context"
 "encoding/json"
 "errors"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

// Local only; the external shared runtime gate is intentionally unchanged.
type externalNativeHistory struct{server *Server;auth agentengine.Authz}
var _ taskdeckbridge.NativeHistoryReader=(*externalNativeHistory)(nil)
func(n *externalNativeHistory)ReadNativeSettledHistory(ctx context.Context,scope agentengine.Scope,id string)(agentengine.SettledText,error){
 var zero agentengine.SettledText
 if n==nil||n.server==nil||n.auth==nil||ctx==nil||ctx.Err()!=nil||n.server.Config.SharedServerEnabled||n.server.Config.Restricted!=nil||scope.OwnerID!="local"{return zero,agentengine.ErrScope}
 if e:=n.auth.Authorize(ctx,scope,agentengine.ActionObserve,id);e!=nil{return zero,e}
 // The same workspace/global reservation excludes active Native or
 // external primary turns while reading the authoritative Native journal.
 release,e:=acquireExternalPrimary(ctx,scope.WorkspaceRoot);if e!=nil{return zero,e};defer release()
 store,e:=n.server.agentChatStore();if e!=nil{return zero,e}
 snapshot,e:=store.ReadExternalSettledText(id,scope.OwnerID)
 if errors.Is(e,agentchat.ErrNotFound){return zero,agentengine.ErrScope}
 if errors.Is(e,agentchat.ErrExternalHistoryUnsettled){return zero,agentengine.ErrConflict}
 if e!=nil{return zero,e}
 if snapshot.Owner!=scope.OwnerID||snapshot.Workspace!=scope.WorkspaceRoot||snapshot.ProjectID!=scope.NativeUUID{return zero,agentengine.ErrScope}
 rows:=make([]agentengine.SettledTextRow,0,len(snapshot.Rows))
 for _,v:=range snapshot.Rows{rows=append(rows,agentengine.SettledTextRow{Role:v.Role,Text:v.Text})}
 raw,e:=json.Marshal(rows);if e!=nil||len(raw)>agentengine.MaxSettledTextBytes{return zero,agentengine.ErrScope}
 if e=inspectExternalJSON(ctx,raw);e!=nil{return zero,agentengine.ErrScope}
 digest,e:=operation.Digest(rows);if e!=nil{return zero,e}
 history:=agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}
 if e=sharing.ValidateText(history);e!=nil{return zero,e}
 if e=n.auth.Authorize(ctx,scope,agentengine.ActionObserve,id);e!=nil{return zero,e}
 return history,nil
}
