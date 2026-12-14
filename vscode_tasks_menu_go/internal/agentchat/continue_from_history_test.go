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
		{"failed_unknown","failed","unknown","message",false},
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
