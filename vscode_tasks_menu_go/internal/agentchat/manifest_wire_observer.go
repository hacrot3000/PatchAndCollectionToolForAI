package agentchat

import "context"

type manifestWireObserverKey struct{}

// Internal callback only. Invoked synchronously after a complete provider
// response; caller retains only verified document metadata, not wire bytes.
// Does not authorize provider retry, native dispatch or session recovery.
func WithManifestWireObserver(ctx context.Context, observe func([]byte))context.Context{
 return context.WithValue(ctx,manifestWireObserverKey{},observe)
}
func observeManifestWireResponse(ctx context.Context,payload []byte){
 if observe,ok:=ctx.Value(manifestWireObserverKey{}).(func([]byte));ok&&observe!=nil&&ctx.Err()==nil{
  observe(payload)
 }
}
