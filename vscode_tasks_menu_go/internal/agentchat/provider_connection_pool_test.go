package agentchat

import (
 "context"
 "net"
 "net/http"
 "reflect"
 "testing"
 "time"
)

func TestProviderConnectionPoolPolicyAndIsolation(t *testing.T){
 x,p:=affinityFixture(t)
 p.CacheConnectionReuse=true
 scopeKey:=ProviderAffinityKey(x,p,"model")
 endpoint,e:=p.APIURL(p.APIType);if e!=nil{t.Fatal(e)}
 scope:=providerPoolScope{scopeKey,endpoint}
 ctx:=WithProviderAffinity(context.Background(),p,scopeKey)
 client,closeClient:=providerAttemptClient(ctx,p,"key");defer closeClient()
 if _,ok:=client.Transport.(scopedProviderRoundTripper);!ok{t.Fatal("bound opt-in did not get scoped client")}
 client,closeClient=providerAttemptClient(context.Background(),p,"key");defer closeClient()
 if tr,ok:=client.Transport.(*http.Transport);!ok||!tr.DisableKeepAlives{t.Fatal("unbound request unexpectedly pooled")}
 p.CacheConnectionReuse=false
 client,closeClient=providerAttemptClient(ctx,p,"key");defer closeClient()
 if tr,ok:=client.Transport.(*http.Transport);!ok||!tr.DisableKeepAlives{t.Fatal("default request unexpectedly pooled")}
 p.CacheConnectionReuse=true
 p.CacheAffinity="off"
 ctx=WithProviderAffinity(context.Background(),p,scopeKey)
 client,closeClient=providerAttemptClient(ctx,p,"key");defer closeClient()
 if _,ok:=client.Transport.(scopedProviderRoundTripper);!ok{t.Fatal("local scope incorrectly depends on transmitted header")}
 req,e:=newProviderRequest(ctx,endpoint,"key",[]byte("{}"));if e!=nil||req.Header.Get("X-Session-Id")!=""{t.Fatal("opt-in leaked disabled affinity")}
 ips:=[]net.IPAddr{{IP:net.ParseIP("8.8.8.8")},{IP:net.ParseIP("1.1.1.1")},{IP:net.ParseIP("8.8.8.8")}}
 addresses,e:=providerPoolAddresses(ips,p);if e!=nil||!reflect.DeepEqual(addresses,[]string{"1.1.1.1","8.8.8.8"}){t.Fatal(addresses,e)}
 if _,e=providerPoolAddresses(append(ips,net.IPAddr{IP:net.ParseIP("127.0.0.1")}),p);e==nil{t.Fatal("mixed DNS accepted")}
 b:=providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses)
 if b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("other")),addresses)||b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses[:1]){t.Fatal("credential/DNS changes did not isolate")}
 p.TrustedSharedIPs=[]string{"100.64.0.9"}
 if b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses){t.Fatal("trust change did not isolate")}
 pool:=providerConnectionPool{};defer pool.clear()
 now:=time.Now()
 makeT:=func()*http.Transport{return newPinnedPoolTransport("gateway.example","443",addresses)}
 a:=pool.get(scope.key,b,now,makeT)
 if a!=pool.get(scope.key,b,now,makeT)||a.Proxy!=nil||a.DisableKeepAlives||a.TLSNextProto==nil||a.MaxIdleConnsPerHost!=1||a.IdleConnTimeout!=providerPoolIdle{t.Fatal("wrong pool transport")}
 if a==pool.get(scope.key,"changed",now,makeT){t.Fatal("changed binding reused")}
 if a==pool.get("other",b,now,makeT){t.Fatal("cross-conversation reuse")}
 old:=pool.get(scope.key,b,now,makeT)
 if old==pool.get(scope.key,b,now.Add(providerPoolIdle),makeT){t.Fatal("expired transport reused")}
 if c,e:=a.DialContext(context.Background(),"tcp","other.example:443");e==nil{c.Close();t.Fatal("cross-endpoint dial allowed")}
 for i:=0;i<providerPoolLimit+3;i++{pool.get(BodyDigest([]byte{byte(i)}),b,now,makeT)}
 if len(pool.entries)>providerPoolLimit{t.Fatal("unbounded pool")}
}
