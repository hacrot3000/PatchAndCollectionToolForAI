//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "math"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// localExternalChildren observes native lineage under the same curated OS
// and credential boundary. Actual launch budget/child permission policy
// must be enforced by the pinned native configuration and attested on host.
// This observer detects inconsistent lineage or budget, never spawns,
// schedules, grants permissions to, or retries a native child.
type localExternalChildren struct{
 authority *LocalExternalAuthority
 dialect *pinnedExternalDialect
 limit int
}
var _ opencode.ChildPolicy=(*localExternalChildren)(nil)
var _ opencode.ChildTreePolicy=(*localExternalChildren)(nil)
func newLocalExternalChildren(a *LocalExternalAuthority,d *pinnedExternalDialect)(*localExternalChildren,error){
 if a==nil||d==nil{return nil,agentengine.ErrDisabled}
 limit:=a.profile.ChildActiveLimit
 if limit==0{return nil,nil}
 if limit<1||limit>16||d.profile.ChildActiveLimit!=limit{return nil,agentengine.ErrScope}
 if e:=d.controlEvidence("children");e!=nil{return nil,e}
 return &localExternalChildren{a,d,limit},nil
}
func(p *localExternalChildren) live(ctx context.Context,s agentengine.Scope)error{
 if p==nil||p.authority==nil||p.dialect==nil||p.limit<1||p.limit>16{return agentengine.ErrDisabled}
 current,_,_,e:=p.authority.current(ctx)
 if e!=nil||s!=current.scope(p.authority.digest)||current.ChildActiveLimit!=p.limit{return agentengine.ErrScope}
 return p.dialect.controlEvidence("children")
}
func(p *localExternalChildren) VerifyChildren(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)error{
 if e:=p.live(ctx,s);e!=nil{return e}
 _,_,e:=p.dialect.Verify(ctx,s,r);return e
}
func localChildID(id string)bool{
 if !strings.HasPrefix(id,"ses")||len(id)<4||len(id)>128{return false}
 for _,c:=range id{if !(c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||c=='_'||c=='-'){return false}}
 return true
}
func(p *localExternalChildren) authorizeRef(ctx context.Context,ref agentengine.SessionRef)error{
 if p==nil||p.authority==nil||ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||
  ref.RuntimeID!=p.authority.profile.RuntimeID||ref.RuntimeGeneration!=p.authority.profile.RuntimeGeneration||
  ref.ConversationID==""||!localChildID(ref.ExternalID){return agentengine.ErrScope}
 if e:=p.authority.Authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return e}
 return p.live(ctx,ref.Scope)
}
func validLocalChild(ref agentengine.SessionRef,child agentengine.ChildSession)bool{
 return localChildID(child.ID)&&localChildID(child.ParentID)&&child.ID!=ref.ExternalID&&child.ID!=child.ParentID&&
  (child.Status==agentengine.Idle||child.Status==agentengine.Running)
}
func(p *localExternalChildren) AuthorizeChildObservation(ctx context.Context,ref agentengine.SessionRef,child agentengine.ChildSession)error{
 if e:=p.authorizeRef(ctx,ref);e!=nil{return e}
 if !validLocalChild(ref,child){return agentengine.ErrScope};return nil
}
func validateLocalChildTree(ref agentengine.SessionRef,tree []agentengine.ChildSession,limit int)error{
 if !localChildID(ref.ExternalID)||limit<1||limit>16||len(tree)>256{return agentengine.ErrScope}
 parents:=map[string]string{};active:=0
 for _,c:=range tree{
  if !validLocalChild(ref,c)||parents[c.ID]!=""{return agentengine.ErrScope}
  parents[c.ID]=c.ParentID
  if c.Status==agentengine.Running{active++;if active>limit{return operation.ErrUnknown}}
 }
 for id:=range parents{
  for depth:=0;id!=ref.ExternalID;depth++{
   if depth>=16||parents[id]==""{return agentengine.ErrScope}
   id=parents[id]
  }
 }
 return nil
}
func(p *localExternalChildren) AuthorizeChildTree(ctx context.Context,ref agentengine.SessionRef,tree []agentengine.ChildSession)error{
 if e:=p.authorizeRef(ctx,ref);e!=nil{return e}
 return validateLocalChildTree(ref,tree,p.limit)
}
// The adapter has already verified each terminal history against its native
// session and checked pending interactions. Match the complete observed
// tree again; a missing/active/duplicate witness cannot release the lease.
func validateLocalChildWitnesses(ref agentengine.SessionRef,w []v2.TerminalWitness,tree []agentengine.ChildSession)error{
 if len(w)!=len(tree)+1||len(w)==0||w[0].SessionID!=ref.ExternalID{return operation.ErrUnknown}
 pending:=map[string]bool{}
 for _,c:=range tree{if c.Status!=agentengine.Idle||pending[c.ID]{return operation.ErrUnknown};pending[c.ID]=true}
 for _,v:=range w[1:]{
  if !pending[v.SessionID]||v.UserMessageID==""||v.IdleMessageID==""||v.UserMessageID==v.IdleMessageID||
   v.Created<=0||math.IsNaN(v.Created)||math.IsInf(v.Created,0){return operation.ErrUnknown}
  switch v.Outcome{case "succeeded","failed","interrupted":default:return operation.ErrUnknown}
  delete(pending,v.SessionID)
 }
 if len(pending)!=0{return operation.ErrUnknown};return nil
}
