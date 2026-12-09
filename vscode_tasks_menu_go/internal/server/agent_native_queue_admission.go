package server

import (
 "context"
 "errors"
 "path/filepath"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// Native Paste acquires its own shared mutation lease and audits against the
// actual captured HTTP principal. Never manufacture a principal from owner.
func(s *Server) agentNativeQueueAdmission(ctx context.Context,owner string)error{
 if err:=s.agentLivePatchAdmission(ctx,owner);err!=nil{return err}
 if !s.Config.SharedServerEnabled{return nil}
 p,ok:=PrincipalFromContext(ctx)
 b,bound:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok||!bound||p.UserID!=b.userID||p.ProjectID!=b.projectID||owner!="user:"+string(p.UserID){return errors.New("native queue requires matching authenticated principal")}
 return nil
}

// Shared native artifacts are never matched on empty/wildcard run or item
// fields. Return only metadata for the exact observed selected item.
func agentExactArtifactRefs(artifacts []session.ProtocolArtifactState,record *agentchat.ToolCallRecord)[]map[string]any{
 if record==nil||record.RunID==""||record.QueuePath==""{return nil}
 name:=filepath.Base(record.QueuePath)
 matched:=make([]session.ProtocolArtifactState,0,8)
 for _,a:=range artifacts{
  if a.RunID==record.RunID&&a.ItemName==name{matched=append(matched,a);if len(matched)==8{break}}
 }
 return agentArtifactRefs(matched,record)
}
