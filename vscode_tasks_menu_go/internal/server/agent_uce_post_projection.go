package server

import (
 "encoding/json"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Rebind only an unchanged catalog from a verified local native result,
// before the compact response becomes canonical history. If bookkeeping
// fails, retain the already bound verbose representation. Never fabricate
// historical delivery or change the native outcome.
func(s *Server) agentBindCompactUCEPostState(owner,sessionID string,call agentchat.ToolCallRecord,compact string)string{
 raw:=call.Result
 if raw==compact{return raw}
 var old struct{
  Catalog string `json:"uce_catalog"`
  Status string `json:"status"`
  RunID string `json:"run_id"`
  ProjectID string `json:"uce_project_id"`
  Verified bool `json:"uce_post_state_verified"`
 }
 if json.Unmarshal([]byte(raw),&old)!=nil||old.Catalog==""{return compact}
 if !strings.HasPrefix(old.Catalog,"UCE post-state refs (historical carry only):\n")||
  old.Status!="PASS"||!old.Verified||old.RunID!=call.RunID||call.Status!="done"||call.TextFallback||!ucePostDigest(call.PackageSHA256){return raw}
 var next struct{
  Catalog string `json:"c"`
  Status string `json:"s"`
  LocalOnly bool `json:"z"`
 }
 if json.Unmarshal([]byte(compact),&next)!=nil||next.Catalog!=old.Catalog||next.Status!="PASS"||!next.LocalOnly{return raw}
 reg,scope,err:=s.agentUCERegistry(owner,sessionID)
 if err!=nil||scope.ProjectID!=old.ProjectID{return raw}
 catalogSHA:=uce.DigestString(old.Catalog)
 receipt:="post:"+call.RunID+":"+call.PackageSHA256
 n,err:=reg.RebindPostStateProjection(scope,receipt,
  uce.ObservationBinding{ObservationSHA256:uce.DigestString(raw),CatalogSHA256:catalogSHA},
  uce.ObservationBinding{ObservationSHA256:uce.DigestString(compact),CatalogSHA256:catalogSHA})
 if err!=nil||n==0{return raw}
 return compact
}
