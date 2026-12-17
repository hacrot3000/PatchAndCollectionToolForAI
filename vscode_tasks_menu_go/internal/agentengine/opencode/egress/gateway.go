// Package egress forwards an authorized OpenCode native provider request. It
// is not an agent loop: it never constructs context, calls tools, retries a
// provider call or chooses a model. Production requires a verified network
// boundary that prevents bypass and an actual TaskDeck policy/credential port.
package egress

import (
 "bytes"
 "context"
 "crypto/tls"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strconv"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

const maxRequest=16<<20
const maxJSONResponse=32<<20
const maxStreamResponse=128<<20
var ErrDenied=errors.New("external provider egress denied")

// Grant is created by trusted host authentication, never JSON supplied by an
// agent. The upstream URL and pinned IP are authorized together. Private IPs
// require a separate, explicit host decision; redirects are never followed.
type Grant struct {
 Scope agentengine.Scope
 RuntimeID, ProviderID, Route, Upstream string
 RuntimeGeneration uint64
 PinnedIP netip.Addr
 AllowPrivate bool
}
type Authenticator interface { Authenticate(*http.Request)(Grant,error) }
type Policy interface {
 // Inspect checks the exact native request, including text, tool outputs and
 // attachments, under current TaskDeck redaction/egress policy. Reject if the
 // native payload cannot be safely inspected; do not silently turn policy off.
 Inspect(context.Context,Grant,[]byte)error
 CheckLive(context.Context,Grant)error
}
// RequestAdmission pins an exact host run for the lifetime of one provider
// request. The context carries only trusted admission metadata. Release
// runs after transport and response streaming have stopped.
type RequestAdmission interface {
 BeginRequest(context.Context,Grant)(context.Context,func(),error)
}
// AttemptJournal durably records the exact request digest before upstream I/O.
type AttemptOutcome struct { HTTPStatus int; Complete bool }
type AttemptJournal interface {
 BeginAttempt(context.Context,Grant,string)(func(AttemptOutcome)error,error)
}
type CredentialBroker interface { Bearer(context.Context,Grant)(string,error) }
type Gateway struct {
 Auth Authenticator
 Policy Policy
 Credentials CredentialBroker
 // test-only injection; production always uses the pinned TLS transport.
 transport func(Grant)(http.RoundTripper,error)
}
func New(auth Authenticator,policy Policy,credentials CredentialBroker)*Gateway{return &Gateway{Auth:auth,Policy:policy,Credentials:credentials,transport:pinnedTransport}}
func target(g Grant)(*url.URL,string,error){
 if g.Scope.Validate()!=nil||g.RuntimeID==""||g.RuntimeGeneration==0||g.ProviderID==""||g.Route==""||!strings.HasPrefix(g.Route,"/")||!g.PinnedIP.IsValid()||g.PinnedIP.Zone()!=""{return nil,"",ErrDenied}
 ip:=g.PinnedIP.Unmap();if !ip.IsGlobalUnicast()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||(!g.AllowPrivate&&ip.IsPrivate())||specialIP(ip){return nil,"",ErrDenied}
 u,e:=url.Parse(g.Upstream);if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Opaque!=""||u.Path==""||strings.ContainsAny(u.Host,"\r\n"){return nil,"",ErrDenied};port:=u.Port();if port==""{port="443"};n,e:=strconv.Atoi(port);if e!=nil||n<1||n>65535{return nil,"",ErrDenied};if literal,e:=netip.ParseAddr(u.Hostname());e==nil&&literal.Unmap()!=ip{return nil,"",ErrDenied};return u,port,nil
}
// Even explicitly pinned private endpoints cannot select non-routable or
// special-purpose addresses. Private RFC1918/ULA alone need explicit approval.
var specialRanges=[]netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"),netip.MustParsePrefix("100.64.0.0/10"),netip.MustParsePrefix("192.0.0.0/24"),netip.MustParsePrefix("192.0.2.0/24"),netip.MustParsePrefix("198.18.0.0/15"),netip.MustParsePrefix("198.51.100.0/24"),netip.MustParsePrefix("203.0.113.0/24"),netip.MustParsePrefix("240.0.0.0/4"),netip.MustParsePrefix("2001:db8::/32"),netip.MustParsePrefix("64:ff9b::/96"),netip.MustParsePrefix("100::/64")}
func specialIP(ip netip.Addr)bool{for _,p:=range specialRanges{if p.Contains(ip){return true}};return false}
func pinnedTransport(g Grant)(http.RoundTripper,error){
 u,port,e:=target(g);if e!=nil{return nil,e};host:=net.JoinHostPort(u.Hostname(),port);pinned:=net.JoinHostPort(g.PinnedIP.Unmap().String(),port)
 tr:=&http.Transport{Proxy:nil,DisableCompression:true,DisableKeepAlives:true,ResponseHeaderTimeout:60*time.Second,MaxResponseHeaderBytes:64<<10,TLSHandshakeTimeout:10*time.Second,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12,ServerName:u.Hostname()},DialContext:func(ctx context.Context,network,address string)(net.Conn,error){if network!="tcp"||!strings.EqualFold(address,host){return nil,ErrDenied};return (&net.Dialer{Timeout:10*time.Second}).DialContext(ctx,"tcp",pinned)}};return tr,nil
}
func failure(w http.ResponseWriter,status int){w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");w.WriteHeader(status);_,_=io.WriteString(w,`{"error":{"message":"external provider request unavailable","type":"gateway_error"}}`)}
// safeJSON walks every token and rejects duplicate object keys. This avoids
// policy/upstream parser disagreement and detects escaped credential strings.
func safeJSON(data []byte,key string)bool{
 if key!=""&&bytes.Contains(data,[]byte(key)){return false}
 d:=json.NewDecoder(bytes.NewReader(data));d.UseNumber()
 var walk func(int)bool
 walk=func(depth int)bool{if depth>128{return false};token,e:=d.Token();if e!=nil{return false};switch v:=token.(type){case string:return key==""||!strings.Contains(v,key);case json.Delim:
  switch v{case '{':seen:=map[string]bool{};for d.More(){k,e:=d.Token();name,ok:=k.(string);if e!=nil||!ok||seen[name]||(key!=""&&strings.Contains(name,key)){return false};seen[name]=true;if !walk(depth+1){return false}};end,e:=d.Token();return e==nil&&end==json.Delim('}')
  case '[':for d.More(){if !walk(depth+1){return false}};end,e:=d.Token();return e==nil&&end==json.Delim(']');default:return false}
 };return true}
 if !walk(0){return false};_,e:=d.Token();return e==io.EOF
}
func containsCredential(data []byte,key string)bool{return key==""||!safeJSON(data,key)}
func(g *Gateway) ServeHTTP(w http.ResponseWriter,r *http.Request){
 if g==nil||g.Auth==nil||g.Policy==nil||g.Credentials==nil||g.transport==nil{failure(w,503);return};if r.Method!=http.MethodPost||r.URL.RawQuery!=""||r.URL.ForceQuery||r.URL.RawPath!=""||r.Header.Get("Content-Encoding")!=""{failure(w,400);return}
 grant,e:=g.Auth.Authenticate(r);if e!=nil||grant.Route!=r.URL.Path{failure(w,403);return};u,_,e:=target(grant);if e!=nil{failure(w,403);return}
 ct,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if e!=nil||ct!="application/json"{failure(w,415);return};r.Body=http.MaxBytesReader(w,r.Body,maxRequest);body,e:=io.ReadAll(r.Body);if e!=nil||!safeJSON(body,"")||!bytes.HasPrefix(bytes.TrimSpace(body),[]byte("{")){failure(w,400);return}
 ctx,cancel:=context.WithTimeout(r.Context(),30*time.Minute);defer cancel()
 if admission,ok:=g.Policy.(RequestAdmission);ok{
  pinned,release,err:=admission.BeginRequest(ctx,grant);if err!=nil||pinned==nil||release==nil{failure(w,403);return};defer release();ctx=pinned
 }
 if e=g.Policy.CheckLive(ctx,grant);e!=nil{failure(w,403);return};if e=g.Policy.Inspect(ctx,grant,append([]byte(nil),body...));e!=nil{failure(w,403);return}
 key,e:=g.Credentials.Bearer(ctx,grant);if e!=nil||key==""||len(key)>8192||strings.ContainsAny(key,"\r\n\x00")||containsCredential(body,key){failure(w,403);return};tr,e:=g.transport(grant);if e!=nil{failure(w,503);return};if closer,ok:=tr.(interface{CloseIdleConnections()});ok{defer closer.CloseIdleConnections()}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,u.String(),bytes.NewReader(body));if e!=nil{failure(w,400);return};req.GetBody=nil;req.Header.Set("Content-Type","application/json");req.Header.Set("Accept","application/json, text/event-stream");req.Header.Set("Authorization","Bearer "+key)
 if e=g.Policy.CheckLive(ctx,grant);e!=nil{failure(w,403);return};done:=make(chan struct{});defer close(done);go func(){tick:=time.NewTicker(500*time.Millisecond);defer tick.Stop();for{select{case <-done:return;case <-ctx.Done():return;case <-tick.C:check,stop:=context.WithTimeout(ctx,500*time.Millisecond);e:=g.Policy.CheckLive(check,grant);stop();if e!=nil{cancel();return}}}}()
 // RoundTrip rather than Client.Do: no redirects or automatic retries. No
 // caller cookies, API keys, custom routing headers or raw provider errors.
 finish:=func(AttemptOutcome)error{return nil}
 if journal,ok:=g.Policy.(AttemptJournal);ok{
  digest:=sha256.Sum256(body);finish,e=journal.BeginAttempt(ctx,grant,hex.EncodeToString(digest[:]));if e!=nil||finish==nil{failure(w,503);return}
 }
 resp,e:=tr.RoundTrip(req);if e!=nil||resp==nil{failure(w,502);return};defer resp.Body.Close();if resp.StatusCode<200||resp.StatusCode>=300{status:=resp.StatusCode;if e=finish(AttemptOutcome{HTTPStatus:status});e!=nil{failure(w,503);return};if status<400||status>599{status=502};failure(w,status);return};if resp.Header.Get("Content-Encoding")!=""{failure(w,502);return};kind,_,e:=mime.ParseMediaType(resp.Header.Get("Content-Type"));if e!=nil{failure(w,502);return}
 if kind=="application/json"{data,e:=io.ReadAll(io.LimitReader(resp.Body,maxJSONResponse+1));if e!=nil||len(data)>maxJSONResponse||!json.Valid(data)||containsCredential(data,key)||ctx.Err()!=nil{failure(w,502);return};if e=finish(AttemptOutcome{HTTPStatus:resp.StatusCode,Complete:true});e!=nil{failure(w,503);return};w.Header().Set("Content-Type","application/json");w.Header().Set("Cache-Control","no-store");w.WriteHeader(resp.StatusCode);_,_=w.Write(data);return}
 if kind!="text/event-stream"{failure(w,502);return};w.Header().Set("Content-Type","text/event-stream");w.Header().Set("Cache-Control","no-store");w.WriteHeader(resp.StatusCode)
 // Preserve native SSE bytes, including usage and tool-call deltas. Inspect
 // complete wire frames before forwarding; abort on credential match,
 // malformed or oversized frame. Do not fabricate a final event.
 if e=copyStream(ctx,w,resp.Body,key,true);e!=nil{panic(http.ErrAbortHandler)};if e=finish(AttemptOutcome{HTTPStatus:resp.StatusCode,Complete:true});e!=nil{panic(http.ErrAbortHandler)}
}
