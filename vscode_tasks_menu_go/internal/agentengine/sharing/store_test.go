//go:build linux

package sharing

import(
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

type shareFixtureAuth struct{denied map[Principal]bool}
func(a *shareFixtureAuth)Authorize(ctx context.Context,p Principal,_ bool)error{return a.Member(ctx,p)}
func(a *shareFixtureAuth)Member(ctx context.Context,p Principal)error{if ctx.Err()!=nil||a.denied[p]{return agentengine.ErrScope};return nil}
func fixtureHistory(t *testing.T,text string)agentengine.SettledText{
 t.Helper();rows:=[]agentengine.SettledTextRow{{Role:"user",Text:text},{Role:"assistant",Text:"answer"}};digest,e:=operation.Digest(rows);if e!=nil{t.Fatal(e)}
 return agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:digest,Rows:rows}
}
func TestShareACLRevisionRevocationAndIsolation(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&shareFixtureAuth{denied:map[Principal]bool{}};s,e:=Open(root,auth);if e!=nil{t.Fatal(e)}
 alice:=Principal{"p","n","user:alice"};bob:=alice.member("user:bob");eve:=alice.member("user:eve");foreign:=Principal{"other","n","user:bob"}
 source:=Source{"ext_1234567890123456",agentengine.OpenCodeEngine};history:=fixtureHistory(t,"PRIVATE_SETTLED_TEXT")
 owner,e:=s.Owner(ctx,alice,source);if e!=nil||owner.Published||owner.Revision!=0{t.Fatal(owner,e)}
 if _,e=s.Publish(ctx,alice,source,0,ACL{Recipients:[]string{bob.OwnerID}},"wrong",history);e==nil{t.Fatal("unreviewed publication")}
 view,e:=s.Publish(ctx,alice,source,0,ACL{Recipients:[]string{bob.OwnerID}},history.Fingerprint,history);if e!=nil||view.Revision!=1{t.Fatal(view,e)}
 if _,e=s.Read(ctx,bob,view.ID);e!=nil{t.Fatal(e)}
 for _,p:=range []Principal{eve,foreign,{alice.ProjectID,"other",bob.OwnerID}}{if _,e=s.Read(ctx,p,view.ID);!errors.Is(e,agentengine.ErrScope){t.Fatal(p,e)}}
 if got,e:=s.List(ctx,bob);e!=nil||len(got)!=1{t.Fatal(got,e)}
 if _,e=s.Publish(ctx,alice,source,0,ACL{Public:true},history.Fingerprint,history);!errors.Is(e,agentengine.ErrConflict){t.Fatal("stale ACL",e)}
 auth.denied[bob]=true;if _,e=s.Read(ctx,bob,view.ID);e==nil{t.Fatal("revoked member")}
 delete(auth.denied,bob)
 auth.denied[alice]=true;if _,e=s.Read(ctx,bob,view.ID);e==nil{t.Fatal("revoked owner")};delete(auth.denied,alice)
 view,e=s.Publish(ctx,alice,source,1,ACL{Public:true},history.Fingerprint,history);if e!=nil{t.Fatal(e)}
 if got,e:=s.Read(ctx,eve,view.ID);e!=nil||!got.ReadOnly||got.History.Fingerprint!=history.Fingerprint{t.Fatal(got,e)}
 if _,e=s.Revoke(ctx,alice,source,1);e==nil{t.Fatal("stale revoke")}
 revoked,e:=s.Revoke(ctx,alice,source,2);if e!=nil||revoked.Published||revoked.Revision!=3{t.Fatal(revoked,e)}
 if _,e=s.Read(ctx,eve,view.ID);e==nil{t.Fatal("revoked public share")}
 raw,e:=os.ReadFile(filepath.Join(root,view.ID+".json"));if e!=nil||strings.Contains(string(raw),"PRIVATE_SETTLED_TEXT"){t.Fatal("revoked text retained",e)}
 reopened,e:=Open(root,auth);if e!=nil{t.Fatal(e)}
 if _,e=reopened.Publish(ctx,alice,source,2,ACL{Public:true},history.Fingerprint,history);!errors.Is(e,agentengine.ErrConflict){t.Fatal("stale restart publication",e)}
}

func TestShareImportFencesRevocationAndRechecksMembership(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&shareFixtureAuth{denied:map[Principal]bool{}};s,e:=Open(root,auth);if e!=nil{t.Fatal(e)}
 owner:=Principal{"p","n","user:owner"};recipient:=owner.member("user:recipient")
 source:=Source{"ext_1234567890123456",agentengine.OpenCodeEngine};history:=fixtureHistory(t,"reference")
 published,e:=s.Publish(ctx,owner,source,0,ACL{Public:true},history.Fingerprint,history);if e!=nil{t.Fatal(e)}
 calls:=0
 e=s.WithReviewedRecipient(ctx,recipient,published.ID,1,history.Fingerprint,func(v View,check func()error)error{
  calls++;if v.Owner!=owner.OwnerID||v.History.Fingerprint!=history.Fingerprint{t.Fatal(v)}
  if _,e:=s.Revoke(ctx,owner,source,1);!errors.Is(e,operation.ErrBusy){t.Fatal("revocation raced import",e)}
  auth.denied[recipient]=true;if e:=check();e==nil{t.Fatal("revoked recipient admitted")}
  return check()
 });if e==nil||calls!=1{t.Fatal(e,calls)}
 delete(auth.denied,recipient)
 if _,e=s.Revoke(ctx,owner,source,1);e!=nil{t.Fatal(e)}
 if e=s.WithReviewedRecipient(ctx,recipient,published.ID,1,history.Fingerprint,func(View,func()error)error{calls++;return nil});e==nil||calls!=1{t.Fatal(e,calls)}
}
