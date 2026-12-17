package mcpbridge

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type proofAdmission struct{ref agentengine.SessionRef;run string;revoked bool}
func(a *proofAdmission)VerifyCaller(_ context.Context,p CallerProof)error{
 if a.revoked||p.Ref!=a.ref||p.RunKey!=a.run{return agentengine.ErrScope};return nil
}
func TestCallerProofBindsBodySessionRunAndNonce(t *testing.T){
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:"ses_root",RuntimeID:"runtime",RuntimeGeneration:1,ConversationID:"ext_fixture",Scope:agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"local",WorkspaceID:"w",WorkspaceRoot:"/work",PolicyGeneration:"p1",CredentialGeneration:"c1"}}
 admission:=&proofAdmission{ref:ref,run:strings.Repeat("a",64)}
 a,e:=NewCallerProofAuth(pub,"127.0.0.1:8081","/mcp",admission);if e!=nil{t.Fatal(e)}
 now:=time.Now();a.now=func()time.Time{return now}
 body:=[]byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`);digest:=sha256.Sum256(body)
 proof:=CallerProof{Version:1,Audience:a.Audience(),Nonce:strings.Repeat("b",64),RunKey:admission.run,BodySHA256:hex.EncodeToString(digest[:]),Ref:ref,IssuedAt:now.Unix(),ExpiresAt:now.Add(time.Minute).Unix()}
 sign:=func(p CallerProof)string{raw,e:=CallerProofPayload(p);if e!=nil{t.Fatal(e)};sig:=ed25519.Sign(priv,append([]byte("taskdeck-mcp-caller-v1\x00"),raw...));return base64.RawURLEncoding.EncodeToString(raw)+"."+base64.RawURLEncoding.EncodeToString(sig)}
 called:=0
 handler:=a.Wrap(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  got,e:=a.Authenticate(r);if e!=nil||got!=ref||r.Header.Get(CallerProofHeader)!=""{t.Fatal(got,e)}
  if _,e=a.Authenticate(r);e!=nil{t.Fatal(e)}
  called++;w.WriteHeader(204)
 }))
 request:=func(p CallerProof,b []byte)int{r:=httptest.NewRequest("POST","http://127.0.0.1:8081/mcp",bytes.NewReader(b));r.Header.Set(CallerProofHeader,sign(p));w:=httptest.NewRecorder();handler.ServeHTTP(w,r);return w.Code}
 if code:=request(proof,[]byte("{}"));code!=403{t.Fatal("body substitution",code)}
 child:=proof;child.Ref.ExternalID="ses_child";if code:=request(child,body);code!=403{t.Fatal("child substitution",code)}
 wrong:=proof;wrong.RunKey=strings.Repeat("c",64);if code:=request(wrong,body);code!=403{t.Fatal("foreign run",code)}
 if code:=request(proof,body);code!=204{t.Fatal(code)}
 if code:=request(proof,body);code!=403{t.Fatal("nonce replay",code)}
 proof.Nonce=strings.Repeat("d",64);admission.revoked=true;if code:=request(proof,body);code!=403{t.Fatal("revoked",code)}
 admission.revoked=false;now=now.Add(2*time.Minute);if code:=request(proof,body);code!=403{t.Fatal("expired",code)}
 if called!=1{t.Fatal(called)}
}
