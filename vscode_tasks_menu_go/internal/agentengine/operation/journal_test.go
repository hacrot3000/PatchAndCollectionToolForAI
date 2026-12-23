//go:build linux

package operation
import("context";"errors";"os";"strings";"testing";"bletonfc/vscode_tasks_menu/internal/agentengine")
func fixture(t *testing.T)(*Journal,agentengine.Scope){t.Helper();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};j,e:=Open(root);if e!=nil{t.Fatal(e)};return j,agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"o",WorkspaceID:"w",WorkspaceRoot:"/work",PolicyGeneration:"1",CredentialGeneration:"1"}}
func TestJournalDurableDuplicateAndScope(t *testing.T){j,s:=fixture(t);ctx:=context.Background();d,_:=Digest("do work");n:=0;call:=func()(agentengine.SubmitReceipt,error){n++;return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"msg_1"},nil};r,e:=j.Do(ctx,s,"conv","1","submit",d,call);if e!=nil||r.Certainty!=agentengine.Accepted{t.Fatal(r,e)};j,e=Open(j.root);if e!=nil{t.Fatal(e)};again,e:=j.Do(ctx,s,"conv","1","submit",d,call);if e!=nil||again!=r||n!=1{t.Fatal(again,e,n)};if _,e=j.Do(ctx,s,"conv","1","submit",strings.Repeat("a",64),call);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)};s.CredentialGeneration="2";if _,e=j.Do(ctx,s,"conv","1","submit",d,call);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};if n!=1{t.Fatal(n)}}
func TestJournalUnknownSurvivesRestartAndBlocksNext(t *testing.T){j,s:=fixture(t);ctx:=context.Background();d,_:=Digest("mutation");n:=0;call:=func()(agentengine.SubmitReceipt,error){n++;return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},errors.New("lost response")};if _,e:=j.Do(ctx,s,"conv","1","submit",d,call);!errors.Is(e,ErrUnknown){t.Fatal(e)};j,e:=Open(j.root);if e!=nil{t.Fatal(e)};for _,id:=range []string{"1","2"}{if _,e=j.Do(ctx,s,"conv",id,"submit",d,call);!errors.Is(e,ErrUnknown){t.Fatal(e)}};if n!=1{t.Fatal(n)}}
func TestJournalConcurrentDistinctOperationAndProvenRejection(t *testing.T){j,s:=fixture(t);other,e:=Open(j.root);if e!=nil{t.Fatal(e)};ctx:=context.Background();d,_:=Digest("mutation");entered:=make(chan struct{});release:=make(chan struct{});done:=make(chan error,1);go func(){_,e:=j.Do(ctx,s,"conv","1","submit",d,func()(agentengine.SubmitReceipt,error){close(entered);<-release;return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil});done<-e}();<-entered;call:=func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Accepted},nil};if _,e=other.Do(ctx,s,"conv","2","submit",d,call);!errors.Is(e,ErrBusy){t.Fatal(e)};close(release);if e=<-done;e!=nil{t.Fatal(e)};if r,e:=other.Do(ctx,s,"conv","2","submit",d,call);e!=nil||r.Certainty!=agentengine.Accepted{t.Fatal(r,e)}}

func TestJournalPositiveReconciliationOnly(t *testing.T){j,s:=fixture(t);ctx:=context.Background();d,_:=Digest("edit");_,e:=j.Do(ctx,s,"conv","id","submit",d,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},nil});if !errors.Is(e,ErrUnknown){t.Fatal(e)};if p,ok,e:=j.Pending(s,"conv");e!=nil||!ok||p.ID!="id"{t.Fatal(p,ok,e)};if _,e=j.ReconcileAccepted(ctx,s,"conv","id","submit",func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil});!errors.Is(e,ErrUnknown){t.Fatal(e)};receipt:=agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"msg_a"};r,e:=j.ReconcileAccepted(ctx,s,"conv","id","submit",func()(agentengine.SubmitReceipt,error){return receipt,nil});if e!=nil||r!=receipt{t.Fatal(r,e)};j,e=Open(j.root);if e!=nil{t.Fatal(e)};if _,ok,e:=j.Pending(s,"conv");e!=nil||ok{t.Fatal(ok,e)};if r,e=j.Do(ctx,s,"conv","id","submit",d,func()(agentengine.SubmitReceipt,error){t.Fatal("replayed");return receipt,nil});e!=nil||r!=receipt{t.Fatal(r,e)}}

func TestJournalRetiredControlNeverReplayedAndAllowsFreshTurn(t *testing.T){
 j,s:=fixture(t);ctx:=context.Background();d,_:=Digest("fixture")
 accepted:=agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"msg_a"}
 if _,e:=j.Do(ctx,s,"conv","message:one","session.submit",d,func()(agentengine.SubmitReceipt,error){return accepted,nil});e!=nil{t.Fatal(e)}
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
 if _,e:=j.Do(ctx,s,"conv","permission:p","session.permission",d,func()(agentengine.SubmitReceipt,error){return unknown,ErrUnknown});!errors.Is(e,ErrUnknown){t.Fatal(e)}
 record,pending,e:=j.Pending(s,"conv");if e!=nil||!pending{t.Fatal(record,pending,e)}
 proof:="native-terminal:"+strings.Repeat("a",64)
 if e=j.RetireTerminalInteraction(ctx,s,"conv","message:wrong",record,proof);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 if e=j.RetireTerminalInteraction(ctx,s,"conv","message:one",record,"idle");!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 if e=j.RetireTerminalInteraction(ctx,s,"conv","message:one",record,proof);e!=nil{t.Fatal(e)}
 j,e=Open(j.root);if e!=nil{t.Fatal(e)}
 record,pending,e=j.Pending(s,"conv");if e!=nil||pending||record.Receipt.Certainty!=agentengine.Unknown||record.RetiredTerminal!=proof{t.Fatal(record,pending,e)}
 if _,e=j.Do(ctx,s,"conv","permission:p","session.permission",d,func()(agentengine.SubmitReceipt,error){t.Fatal("replayed retired control");return accepted,nil});!errors.Is(e,ErrUnknown){t.Fatal(e)}
 if _,e=j.ReconcileAccepted(ctx,s,"conv","permission:p","session.permission",func()(agentengine.SubmitReceipt,error){t.Fatal("reclassified retired result");return accepted,nil});!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 if _,e=j.Do(ctx,s,"conv","message:two","session.submit",d,func()(agentengine.SubmitReceipt,error){return accepted,nil});e!=nil{t.Fatal(e)}
 if rec,e:=j.Lookup(s,"conv","permission:p");e!=nil||rec.RetiredTerminal!=proof||rec.Receipt.Certainty!=agentengine.Unknown{t.Fatal(rec,e)}
}
func TestJournalCannotRetireUnknownPromptOrMCP(t *testing.T){
 for _,kind:=range []string{"session.submit","session.selection","session.create","mcp:run_task"}{t.Run(kind,func(t *testing.T){
  j,s:=fixture(t);ctx:=context.Background();d,_:=Digest("fixture");if _,e:=j.Do(ctx,s,"conv","message:one","session.submit",d,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Accepted},nil});e!=nil{t.Fatal(e)}
  if _,e:=j.Do(ctx,s,"conv","pending",kind,d,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},ErrUnknown});!errors.Is(e,ErrUnknown){t.Fatal(e)}
  rec,pending,e:=j.Pending(s,"conv");if e!=nil||!pending{t.Fatal(e)}
  if e=j.RetireTerminalInteraction(ctx,s,"conv","message:one",rec,"native-terminal:"+strings.Repeat("a",64));!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
  if _,pending,e=j.Pending(s,"conv");e!=nil||!pending{t.Fatal(e)}
 })}
}
