package agentchat

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContinueFromHistoryDropsSuffixAndOldAuthorization(t *testing.T) {
	for _,keep:=range []bool{true,false}{
		t.Run(map[bool]string{true:"assistant",false:"user"}[keep],func(t *testing.T){
			workspace:=t.TempDir()
			store,err:=NewStore(filepath.Join(t.TempDir(),"state"))
			if err!=nil{t.Fatal(err)}
			source,err:=NewSession("local",workspace,"project","provider","model",PreviousResponse)
			if err!=nil{t.Fatal(err)}
			source.Status="completed"
			source.PreviousResponseID="old-response"
			source.AutoContinueText=true
			source.AutoPatch=true
			source.CommandRequestEnabled=true
			source.History=[]HistoryItem{
				{Type:"user",Content:"correct prompt"},
				{Type:"function_call",CallID:"old-call",Name:"taskdeck_collect_workspace",Arguments:"{}"},
				{Type:"function_call_output",CallID:"old-call",Content:"old evidence"},
				{Type:"assistant",Content:"correct response"},
				{Type:"user",Content:"wrong project prompt"},
				{Type:"assistant",Content:"wrong response"},
				{Type:"user",Content:"another wrong request"},
			}
			source,err=store.Save(source,0)
			if err!=nil{t.Fatal(err)}
			index:=4;if keep{index=3}
			fork,archived,err:=store.ContinueFromHistory(source.ID,source.Owner,source.Revision,index,keep,32)
			if err!=nil{t.Fatal(err)}
			if !archived||fork.ID==source.ID||fork.Mode!=Stateless||fork.PreviousResponseID!=""||fork.ConversationID!=""||fork.AutoPatch||fork.AutoContinueText||fork.CommandRequestEnabled||len(fork.ToolCalls)!=0{t.Fatalf("invalid fork: %+v",fork)}
			var text strings.Builder
			for _,item:=range fork.History{
				if item.Type!="user"&&item.Type!="assistant"{t.Fatal("executable history copied")}
				text.WriteString(item.Content)
			}
			if strings.Contains(text.String(),"wrong")||!strings.Contains(text.String(),"correct response")||!strings.Contains(text.String(),"old evidence"){t.Fatal("incorrect prefix")}
			old,err:=store.Get(source.ID,source.Owner)
			if err!=nil||!old.Archived||len(old.History)!=len(source.History){t.Fatalf("original audit history not retained: %v",err)}
			if _,_,err=store.ContinueFromHistory(source.ID,source.Owner,source.Revision,index,keep,32);err==nil{t.Fatal("stale revision accepted")}
		})
	}
}
func TestContinueFromHistoryRejectsActiveOrForeignConversation(t *testing.T){
	store,err:=NewStore(filepath.Join(t.TempDir(),"state"));if err!=nil{t.Fatal(err)}
	source,err:=NewSession("local",t.TempDir(),"project","provider","model",Stateless);if err!=nil{t.Fatal(err)}
	source.Status="requesting_ai"
	source.History=[]HistoryItem{{Type:"user",Content:"prompt"},{Type:"assistant",Content:"answer"}}
	source,err=store.Save(source,0);if err!=nil{t.Fatal(err)}
	for _,owner:=range []string{"local","user:other"}{
		if _,_,err=store.ContinueFromHistory(source.ID,owner,source.Revision,1,true,32);err==nil{t.Fatal("unsafe continuation accepted")}
	}
}


// Stop does not promise remote cancellation. A new stateless conversation
// can safely abandon an UNKNOWN inference without changing its audit record.
func TestContinueFromHistoryCancelledProviderDelivery(t *testing.T) {
	for _,tc:=range []struct{
		name,status,phase,kind string
		want bool
	}{
		{"cancelled_unknown","cancelled","unknown","message",true},
		{"cancelled_blocked","cancelled","blocked","message",true},
		{"cancelled_rejected","cancelled","rejected","message",true},
		{"failed_unknown","failed","unknown","message",true},
		{"cancelled_database_unknown","cancelled","unknown","database_write",false},
		{"cancelled_sending","cancelled","sending","message",false},
		{"active_unknown","requesting_ai","unknown","message",false},
	}{
		t.Run(tc.name,func(t *testing.T){
			store,err:=NewStore(filepath.Join(t.TempDir(),"state"))
			if err!=nil{t.Fatal(err)}
			source,err:=NewSession("local",t.TempDir(),"project","provider","model",PreviousResponse)
			if err!=nil{t.Fatal(err)}
			source.Status=tc.status
			now:=time.Now().UTC()
			source.ProviderRun=&ProviderRun{ID:"abandoned-run",Kind:tc.kind,Phase:tc.phase,PayloadSHA256:strings.Repeat("a",64),CreatedAt:now,UpdatedAt:now}
			if tc.phase=="rejected"{source.ProviderRun.RejectionHTTPStatus=400}
			source.History=[]HistoryItem{{Type:"user",Content:"correct prompt"},{Type:"assistant",Content:"correct answer"},{Type:"user",Content:"wrong request"}}
			source,err=store.Save(source,0)
			if err!=nil{t.Fatal(err)}
			fork,archived,err:=store.ContinueFromHistory(source.ID,source.Owner,source.Revision,1,true,32)
			if !tc.want {
				if err==nil{t.Fatal("unsafe continuation accepted")}
				return
			}
			if err!=nil{t.Fatal(err)}
			if !archived||fork.ProviderRun!=nil||fork.Mode!=Stateless||fork.PreviousResponseID!=""||fork.ConversationID!=""||fork.History[len(fork.History)-1].Content!="correct answer"{t.Fatal("abandoned provider state leaked into new context")}
			old,err:=store.Get(source.ID,source.Owner)
			if err!=nil||!old.Archived||old.Status!=tc.status||old.ProviderRun==nil||old.ProviderRun.Phase!=tc.phase||old.ProviderRun.ID!="abandoned-run"{t.Fatalf("original provider evidence changed: %v",err)}
		})
	}
}


func TestContinueFromHistoryLongOrderedArchive(t *testing.T){
 store,e:=NewStore(filepath.Join(t.TempDir(),"state"));if e!=nil{t.Fatal(e)}
 source,e:=NewSession("local",t.TempDir(),"project","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 source.History=[]HistoryItem{{Type:"user",Content:"original goal"}}
 for i:=0;i<1400;i++{
  source.History=append(source.History,HistoryItem{Type:"assistant",Content:"prior evidence"})
  if len(source.History)>maxItems{
   source,e=store.Save(source,source.Revision);if e!=nil{t.Fatal(e)}
  }
 }
 // Force several normal archive batches, keeping a duplicate response
 // on each side of the chosen anchor to exercise positional mapping.
 source.History=append(source.History,HistoryItem{Type:"assistant",Content:"duplicate answer"},HistoryItem{Type:"user",Content:"discard me"},HistoryItem{Type:"assistant",Content:"duplicate answer"})
 source.Status="completed"
 source,e=store.Save(source,source.Revision);if e!=nil{t.Fatal(e)}
 anchor:=len(source.History)-3
 if source.ArchivedHistoryItems==0{t.Fatal("fixture did not archive")}
 for _,keep:=range []bool{true,false}{
  fresh,e:=store.Get(source.ID,source.Owner);if e!=nil{t.Fatal(e)}
  idx:=anchor;if !keep{idx++}
  fork,archived,e:=store.ContinueFromHistory(fresh.ID,fresh.Owner,fresh.Revision,idx,keep,32)
  if e!=nil{t.Fatal(e)}
  if !archived||fork.ArchivedHistoryItems==0||len(fork.History)>maxItems{t.Fatal("long prefix not journaled")}
  var restored Session
  var reason string
  e=store.withLock(func()error{
   restored,_,_,reason=store.restoreOrderedHistoryBoundedLocked(fork,fork,true,16384,64<<20,nil);return nil
  });if e!=nil||reason!="complete"{t.Fatalf("restore: %v %s",e,reason)}
  if len(restored.History)!=1403{t.Fatalf("lost history: %d",len(restored.History))}
  if restored.History[len(restored.History)-1].Content!="duplicate answer"{t.Fatal("wrong anchor")}
  for _,h:=range restored.History{if h.Content=="discard me"{t.Fatal("suffix leaked")}}
 }
}

func TestContinueFromHistoryUnverifiableArchiveRequiresConsent(t *testing.T){
 store,e:=NewStore(filepath.Join(t.TempDir(),"state"));if e!=nil{t.Fatal(e)}
 source,e:=NewSession("local",t.TempDir(),"project","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 source.Status="completed"
 source.History=[]HistoryItem{{Type:"user",Content:"goal"},{Type:"assistant",Content:"keep"},{Type:"user",Content:"discard"}}
 source.HistoryArchiveParts=1;source.ArchivedHistoryItems=10
 source,e=store.Save(source,0);if e!=nil{t.Fatal(e)}
 if _,_,e=store.ContinueFromHistory(source.ID,source.Owner,source.Revision,1,true,32);e==nil||!strings.Contains(e.Error(),"archive_unavailable"){t.Fatalf("expected archive refusal: %v",e)}
 fork,archived,e:=store.ContinueFromHistory(source.ID,source.Owner,source.Revision,1,true,32,true)
 if e!=nil{t.Fatal(e)}
 if !archived||len(fork.History)!=4||!strings.HasPrefix(fork.History[1].Content,"[TaskDeck archive notice]")||fork.History[3].Content!="keep"{t.Fatalf("invalid partial prefix: %+v",fork.History)}
}


func TestContinuationHistoryPreservesPresentationMetadataOnly(t *testing.T){
 source:=HistoryItem{Type:"function_call",CallID:"old-call",Name:"taskdeck_collect_workspace",Arguments:`{"c":"read path_with_underscores.py 1:2"}`,OriginRunID:"old-run",ParentTurnID:"old-turn",ProviderID:"original-provider",ModelID:"original-model",RequestAt:"2026-12-11T00:00:00Z",RequestInputTokens:123,RequestInputReported:true}
 h,e:=continuationHistoryItem(source,nil);if e!=nil{t.Fatal(e)}
 if !h.HistoricalContext||h.HistoricalToolName!=source.Name||h.Type!="assistant"||h.CallID!=""||h.Name!=""||h.Arguments!=""||h.OriginRunID!=""||h.ParentTurnID!=""||h.ProviderID!=source.ProviderID||h.ModelID!=source.ModelID||h.RequestInputTokens!=123||!h.RequestInputReported||!strings.HasSuffix(h.Content,source.Arguments){t.Fatalf("incorrect historical row: %+v",h)}
 result:=HistoryItem{Type:"function_call_output",CallID:"old-call",Content:`{"status":"PASS","text_excerpt":"a_b"}`}
 out,e:=continuationHistoryItem(result,map[string]string{"old-call":source.Name});if e!=nil{t.Fatal(e)}
 if out.HistoricalToolName!=source.Name||!strings.HasSuffix(out.Content,result.Content)||out.CallID!=""{t.Fatalf("incorrect historical output: %+v",out)}
 wire,e:=encodeHistory([]HistoryItem{h,out},2);if e!=nil{t.Fatal(e)}
 for _,row:=range wire{if row["role"]!="assistant"||row["call_id"]!=""||row["historical_tool_name"]!=""{t.Fatalf("local metadata leaked onto wire: %+v",row)}}
 user,e:=continuationHistoryItem(HistoryItem{Type:"user",Content:"hello",UserRequestID:"old-request",ModelID:"old-model"},nil);if e!=nil||user.UserRequestID!=""||user.ModelID!="old-model"{t.Fatalf("incorrect user metadata: %+v %v",user,e)}
}
