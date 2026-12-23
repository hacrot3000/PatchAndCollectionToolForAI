//go:build linux

package mcpbridge

import (
 "context"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

func durableFixture(t *testing.T)(*Bridge,*executorFixture,agentengine.SessionRef,string,string,string){
 t.Helper();b,x,_:=fixture(t);r:=httptest.NewRequest("POST","/mcp",nil);r.Header.Set("Authorization","Bearer fixture")
 ref,e:=b.Auth.Authenticate(r);if e!=nil{t.Fatal(e)}
 backend,e:=backendID(ref,"one");if e!=nil{t.Fatal(e)}
 res,e:=resource(ref);if e!=nil{t.Fatal(e)}
 digest,e:=operation.Digest(agentengine.MCPRequest{OperationID:backend,Tool:"project_info",Arguments:[]byte("{}")});if e!=nil{t.Fatal(e)}
 return b,x,ref,res,backend,digest
}
func TestRecoverDurableEffectFromExactJournalAndResult(t *testing.T){
 for _,mode:=range []string{"accepted","result_before_journal","rejected","unknown","corrupt"}{
  t.Run(mode,func(t *testing.T){
   ctx:=context.Background();b,x,ref,res,backend,digest:=durableFixture(t)
   _,e:=b.Journal.Do(ctx,ref.Scope,res,"one","mcp:project_info",digest,func()(agentengine.SubmitReceipt,error){
    if mode=="rejected"{return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil}
    if mode=="unknown"{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},operation.ErrUnknown}
    hash,e:=b.Receipts.Put(ref,"one","project_info",[]byte(`{"project":"fixture"}`));if e!=nil{t.Fatal(e)}
    if mode=="result_before_journal"{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},operation.ErrUnknown}
    return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:hash,Correlation:backend},nil
   })
   if mode=="result_before_journal"||mode=="unknown"{if !errors.Is(e,operation.ErrUnknown){t.Fatal(e)}}else if e!=nil{t.Fatal(e)}
   if mode=="corrupt"{path,e:=b.Receipts.path(ref,"one");if e!=nil{t.Fatal(e)};if e=os.WriteFile(path,[]byte("{}"),0600);e!=nil{t.Fatal(e)}}
   if _,e:=b.RecoverDurableEffect(ctx,ref,"tdmcp_"+strings.Repeat("a",64),"project_info",digest);!errors.Is(e,agentengine.ErrConflict){t.Fatal("wrong backend",e)}
   if _,e:=b.RecoverDurableEffect(ctx,ref,backend,"project_info",strings.Repeat("b",64));!errors.Is(e,operation.ErrUnknown){t.Fatal("wrong digest",e)}
   foreign:=ref;foreign.Scope.OwnerID="other";if _,e:=b.RecoverDurableEffect(ctx,foreign,backend,"project_info",digest);e==nil{t.Fatal("foreign scope matched")}
   got,e:=b.RecoverDurableEffect(ctx,ref,backend,"project_info",digest)
   switch mode{
   case "unknown":if !errors.Is(e,operation.ErrUnknown)||got.Certainty!=agentengine.Unknown{t.Fatal(got,e)}
   case "corrupt":if !errors.Is(e,operation.ErrStorage)||got.Certainty!=agentengine.Unknown{t.Fatal(got,e)}
   case "rejected":if e!=nil||got.Certainty!=agentengine.NotAccepted{t.Fatal(got,e)}
   default:
    if e!=nil||got.Certainty!=agentengine.Accepted||got.Correlation!=backend{t.Fatal(got,e)}
    rec,e:=b.Journal.Lookup(ref.Scope,res,"one");if e!=nil||rec.Receipt!=got{t.Fatal(rec,e)}
    again,e:=b.RecoverDurableEffect(ctx,ref,backend,"project_info",digest);if e!=nil||again!=got{t.Fatal(again,e)}
   }
   if x.calls!=0{t.Fatal("backend replayed",x.calls)}
  })
 }
}
func TestRecoverDurableEffectRejectsAmbiguousDigest(t *testing.T){
 ctx:=context.Background();b,_,ref,res,backend,digest:=durableFixture(t)
 for _,id:=range []string{"one","two"}{if _,e:=b.Journal.Do(ctx,ref.Scope,res,id,"mcp:project_info",digest,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil});e!=nil{t.Fatal(e)}}
 if _,e:=b.RecoverDurableEffect(ctx,ref,backend,"project_info",digest);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
}
