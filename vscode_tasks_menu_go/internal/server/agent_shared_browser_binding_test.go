package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

func TestAgentSharedBrowserBindingRejectsStaleTab(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx := context.Background()
	cookieA := sharedAPILogin(t,s,"alice")
	alice,err := s.Identity.UserByUsername(ctx,"alice")
	if err!=nil {t.Fatal(err)}
	project,err := s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID)
	if err!=nil {t.Fatal(err)}
	member,err := s.Identity.ProjectMember(ctx,project.ID,alice.ID)
	if err!=nil {t.Fatal(err)}
	now:=time.Now()
	if err=s.Identity.CreateUser(ctx,identity.User{ID:"browser-bob",Username:"bob",PasswordHash:alice.PasswordHash,Enabled:true,CreatedAt:now,UpdatedAt:now});err!=nil {t.Fatal(err)}
	member.UserID="browser-bob"
	if err=s.Identity.UpsertProjectMember(ctx,member);err!=nil {t.Fatal(err)}
	cookieB:=sharedAPILogin(t,s,"bob")
	hits:=0
	h:=s.sharedAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){hits++;w.WriteHeader(http.StatusNoContent)}))
	call:=func(cookie *http.Cookie,method,path,binding string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest(method,"https://taskdeck.test"+path,nil)
		r.AddCookie(cookie)
		r.Header.Set("Content-Type","application/json")
		if binding!="" {r.Header.Set(sharedBrowserBindingHeader,binding)}
		w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
	}
	a:=call(cookieA,http.MethodGet,"/api/auth/me","")
	b:=call(cookieB,http.MethodGet,"/api/auth/me","")
	bindingA,bindingB:=a.Header().Get(sharedBrowserBindingHeader),b.Header().Get(sharedBrowserBindingHeader)
	if a.Code!=200||b.Code!=200||len(bindingA)!=64||len(bindingB)!=64||bindingA==bindingB||bindingA==cookieA.Value {t.Fatal("invalid page binding")}
	for _,path:=range []string{"/api/agent/sessions","/api/auth/logout"}{
		w:=call(cookieB,http.MethodPost,path,bindingA)
		if w.Code!=409||w.Header().Get("X-TaskDeck-Browser-Binding-Changed")!="1" {t.Fatalf("stale request reached %s: %d",path,w.Code)}
	}
	if hits!=0 {t.Fatal("stale mutation dispatched")}
	if w:=call(cookieB,http.MethodPost,"/api/agent/sessions",bindingB);w.Code!=204||hits!=1 {t.Fatal("valid replacement session blocked")}
	cookieA2:=sharedAPILogin(t,s,"alice")
	if w:=call(cookieA2,http.MethodPost,"/api/agent/sessions",bindingA);w.Code!=409||hits!=1 {t.Fatal("same-user login rotation not fenced")}
	if w:=call(cookieA2,http.MethodGet,"/api/auth/me","");w.Code!=200||w.Header().Get(sharedBrowserBindingHeader)==bindingA {t.Fatal("new login binding missing")}
}
