package mcpbridge

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// CallerProof is an attestation by an independently trusted native caller
// source, not a claim from OpenCode's model or shell. The signing key must
// never be available to the runtime, child sessions, plugin code or project.
// The source must identify the actual caller and active primary reservation
// before signing. This package does not implement or imply such a source
// exists in a particular OpenCode version.
type CallerProof struct{
 Version int
 Audience,Nonce,RunKey,BodySHA256 string
 Ref agentengine.SessionRef
 IssuedAt,ExpiresAt int64
}
const CallerProofHeader="X-TaskDeck-Caller-Proof"
const proofMaxLifetime=90*time.Second
const maxProofNonces=4096
type CallerAdmission interface{
 VerifyCaller(context.Context,CallerProof)error
}
type callerProofContext struct{owner *CallerProofAuth;proof CallerProof}
type callerProofKey struct{}
type CallerProofAuth struct{
 key ed25519.PublicKey
 audience,host,path string
 admission CallerAdmission
 mu sync.Mutex
 nonces map[string]int64
 now func()time.Time
}
var _ Authenticator=(*CallerProofAuth)(nil)

func randomAudience()(string,error){
 var b [32]byte;if _,e:=rand.Read(b[:]);e!=nil{return "",e};return hex.EncodeToString(b[:]),nil
}
func proofHex(s string)bool{b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&hex.EncodeToString(b)==s}
func NewCallerProofAuth(key ed25519.PublicKey,host,path string,admission CallerAdmission)(*CallerProofAuth,error){
 if len(key)!=ed25519.PublicKeySize||host==""||path!="/mcp"||admission==nil{return nil,agentengine.ErrScope}
 audience,e:=randomAudience();if e!=nil{return nil,e}
 return &CallerProofAuth{key:append(ed25519.PublicKey(nil),key...),audience:audience,host:host,path:path,admission:admission,nonces:map[string]int64{},now:time.Now},nil
}
// Audience must be provisioned to the trusted caller source only. A new
// listener instance invalidates all prior proofs, including after restart.
func(a *CallerProofAuth) Audience()string{if a==nil{return ""};return a.audience}
func(a *CallerProofAuth) validTime(p CallerProof)bool{
 now:=a.now().Unix()
 return p.IssuedAt>0&&p.IssuedAt<=now&&p.ExpiresAt>now&&p.ExpiresAt>p.IssuedAt&&p.ExpiresAt-p.IssuedAt<=int64(proofMaxLifetime/time.Second)
}
func(a *CallerProofAuth) parse(token string,body []byte)(CallerProof,error){
 var p CallerProof
 if len(token)>16384{return p,agentengine.ErrScope}
 encoded,sig,ok:=strings.Cut(token,".");if !ok||strings.Contains(sig,"."){return p,agentengine.ErrScope}
 raw,e:=base64.RawURLEncoding.Strict().DecodeString(encoded);if e!=nil||len(raw)>8192{return p,agentengine.ErrScope}
 signature,e:=base64.RawURLEncoding.Strict().DecodeString(sig)
 if e!=nil||len(signature)!=ed25519.SignatureSize||!ed25519.Verify(a.key,append([]byte("taskdeck-mcp-caller-v1\x00"),raw...),signature){return p,agentengine.ErrScope}
 if !strict(raw,&p)||p.Version!=1||p.Audience!=a.audience||!proofHex(p.Nonce)||!proofHex(p.RunKey)||!proofHex(p.BodySHA256)||!validRef(p.Ref)||p.Ref.Engine!=agentengine.OpenCodeEngine||!a.validTime(p){return CallerProof{},agentengine.ErrScope}
 digest:=sha256.Sum256(body);if p.BodySHA256!=hex.EncodeToString(digest[:]){return CallerProof{},agentengine.ErrScope}
 return p,nil
}
func(a *CallerProofAuth) reserve(p CallerProof)error{
 a.mu.Lock();defer a.mu.Unlock()
 now:=a.now().Unix()
 for id,expiry:=range a.nonces{if expiry<=now{delete(a.nonces,id)}}
 if !a.validTime(p)||a.nonces[p.Nonce]!=0||len(a.nonces)>=maxProofNonces{return agentengine.ErrScope}
 a.nonces[p.Nonce]=p.ExpiresAt;return nil
}
// Wrap verifies the full wire body once, consumes a nonce and strips the
// attestation from the downstream request. Authenticated context is private
// to this package. Bridge.Authenticate rechecks live admission every time,
// including after owner review and immediately before backend dispatch.
func(a *CallerProofAuth) Wrap(next http.Handler)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  deny:=func(){http.Error(w,"MCP denied",http.StatusForbidden)}
  if a==nil||next==nil||r.Method!=http.MethodPost||r.Host!=a.host||r.URL.Path!=a.path||r.URL.RawPath!=""||r.URL.RawQuery!=""||r.Header.Get("Origin")!=""||len(r.Header.Values(CallerProofHeader))!=1{deny();return}
  r.Body=http.MaxBytesReader(w,r.Body,maxRPCBody);raw,e:=io.ReadAll(r.Body);r.Body.Close();if e!=nil{deny();return}
  p,e:=a.parse(r.Header.Get(CallerProofHeader),raw);if e!=nil||a.admission.VerifyCaller(r.Context(),p)!=nil||a.reserve(p)!=nil{deny();return}
  r=r.Clone(context.WithValue(r.Context(),callerProofKey{},callerProofContext{a,p}))
  r.Header.Del(CallerProofHeader);r.Header.Del("Authorization")
  r.Body=io.NopCloser(bytes.NewReader(raw));r.ContentLength=int64(len(raw))
  next.ServeHTTP(w,r)
 })
}
func(a *CallerProofAuth) Authenticate(r *http.Request)(agentengine.SessionRef,error){
 if a==nil||r==nil||r.Context().Err()!=nil{return agentengine.SessionRef{},agentengine.ErrScope}
 c,ok:=r.Context().Value(callerProofKey{}).(callerProofContext)
 if !ok||c.owner!=a||!a.validTime(c.proof)||a.admission.VerifyCaller(r.Context(),c.proof)!=nil{return agentengine.SessionRef{},agentengine.ErrScope}
 return c.proof.Ref,nil
}
// Keep the canonical payload schema explicit for independently implemented
// trusted attestors. No signing helper or private key is exposed by server.
func CallerProofPayload(p CallerProof)([]byte,error){return json.Marshal(p)}

// VerifiedCallerFromContext returns only a proof installed by Wrap. The
// bool means present, NOT current authorization. Host admission must compare
// the exact reservation under its own lock and recheck expiry as needed.
// An expired proof must never fall back to a trusted internal call.
func VerifiedCallerFromContext(ctx context.Context)(CallerProof,bool){
 if ctx==nil{return CallerProof{},false}
 c,ok:=ctx.Value(callerProofKey{}).(callerProofContext)
 if !ok||c.owner==nil{return CallerProof{},false};return c.proof,true
}
