//go:build linux

package opencode
import("context";"errors";"testing";"bletonfc/vscode_tasks_menu/internal/agentengine";"bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost")
type fixtureChildPolicy struct{deny bool}
func(*fixtureChildPolicy)VerifyChildren(context.Context,agentengine.Scope,runtimehost.Runtime)error{return nil}
func(p *fixtureChildPolicy)AuthorizeChildObservation(_ context.Context,_ agentengine.SessionRef,_ agentengine.ChildSession)error{if p.deny{return agentengine.ErrScope};return nil}
func TestAdapterNativeChildrenObservationNoDispatch(t *testing.T){a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)};caps,e:=a.Capabilities(ctx,scope);if e!=nil||caps.Children{t.Fatal(caps,e)};p:=&fixtureChildPolicy{};a.ChildrenPolicy=p;caps,e=a.Capabilities(ctx,scope);if e!=nil||!caps.Children{t.Fatal(caps,e)};snap,e:=a.Snapshot(ctx,ref);if e!=nil||len(snap.Children)!=1||snap.Status!=agentengine.Running||snap.Children[0].ParentID!=ref.ExternalID{t.Fatal(snap,e)};p.deny=true;if _,e=a.Snapshot(ctx,ref);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};s.mu.Lock();defer s.mu.Unlock();if s.creates!=1||len(s.prompts)!=0{t.Fatal("scheduler or synthetic prompt invoked")}}
