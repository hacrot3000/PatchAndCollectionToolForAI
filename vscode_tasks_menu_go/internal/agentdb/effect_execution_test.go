package agentdb

import(
 "errors"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestDeleteEffectProofLiveScopeAndDrift(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/w","p","c"}
 target:=Target{"db","fixture","fp"}
 direct:=[]Choice{{"parent",Delete}}
 req:=PermissionRequest{ProfileID:"db",Database:"fixture",Reason:"test",ReviewDeleteEffects:"parent",Tables:[]TablePermission{{"parent",[]Operation{Delete}}}}
 e:=EffectChoice{"parent",Delete,"child",Update,"fk_child","SET NULL"}
 review:=EffectReview{strings.Repeat("a",64),[]EffectChoice{e}}
 digest:=strings.Repeat("b",64)
 p,err:=m.BeginCombinedReview(s,target,"call",digest,1,"",req,review);if err!=nil{t.Fatal(err)}
 if _,err=m.DecideCombinedReview(s,target,p.ID,p.CallID,digest,1,req,review,direct,review.Effects,func(CombinedDecision)error{return nil});err!=nil{t.Fatal(err)}
 check:=func(proof dbadapter.AgentDeleteEffectProof)error{
  if proof.GraphDigest!=review.GraphDigest||proof.Source!="parent"||len(proof.Effects)!=1||proof.Effects[0].Target!="child"{t.Fatal("wrong proof")}
  return ErrEffectGraphDrift
 }
 wrong:=s;wrong.ConversationID="other"
 if err=m.WithDeleteEffectProof(wrong,target,"parent",check);!errors.Is(err,ErrDenied){t.Fatal("cross conversation",err)}
 changed:=target;changed.Fingerprint="changed"
 if err=m.WithDeleteEffectProof(s,changed,"parent",check);!errors.Is(err,ErrDenied){t.Fatal("changed profile",err)}
 if err=m.WithDeleteEffectProof(s,target,"parent",check);!errors.Is(err,ErrEffectGraphDrift){t.Fatal(err)}
 if len(m.ListEffectGrants(s))!=0||len(m.List(s))!=1{t.Fatal("drift retirement incorrect")}
 if err=m.WithDeleteEffectProof(s,target,"parent",check);!errors.Is(err,ErrDenied){t.Fatal("old graph revived",err)}
}
