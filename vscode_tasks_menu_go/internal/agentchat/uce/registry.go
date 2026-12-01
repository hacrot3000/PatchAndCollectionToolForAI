package uce

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// RegistryScope isolates references by owner, conversation/run, workspace and
// provider binding. Handles are never global and never cross conversations.
type RegistryScope struct {
	Owner      string `json:"owner"`
	SessionID  string `json:"session_id"`
	Workspace  string `json:"workspace"`
	ProjectKey string `json:"project_key,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	RunID      string `json:"run_id,omitempty"`
	ProviderID string `json:"provider_id,omitempty"`
	Contract   string `json:"contract"`
}

// RegisteredRef is immutable metadata for one short handle. The source bytes
// are stored separately in a CAS artifact under the TaskDeck workspace.
type RegisteredRef struct {
	Ref           Ref               `json:"ref"`
	Scope         RegistryScope     `json:"scope"`
	Kind          string            `json:"kind"`
	Path          string            `json:"path,omitempty"`
	FullSHA256    string            `json:"full_sha256"`
	Bytes         int               `json:"bytes"`
	Coverage      Coverage          `json:"coverage"`
	Origin        string            `json:"origin"`
	Receipt       string            `json:"receipt,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	ExpiresAt     time.Time         `json:"expires_at"`
	Pinned        bool              `json:"pinned"`
	Counters      int               `json:"counters,omitempty"`
	SymbolName    string            `json:"symbol_name,omitempty"`
	Language      string            `json:"language,omitempty"`
	SearchLiteral string            `json:"search_literal,omitempty"`
	SearchPattern string            `json:"search_pattern,omitempty"`
	SearchRegex   bool              `json:"search_regex,omitempty"`
	Matches       map[string][]Span `json:"matches,omitempty"`
	SourceRefs map[string]Ref `json:"source_refs,omitempty"`
	Dependencies []Ref `json:"dependencies,omitempty"`
	DependencyVersion int `json:"dependency_version,omitempty"`
	PackageDigest string `json:"package_digest,omitempty"`
	TerminalReceipt string `json:"terminal_receipt,omitempty"`
	TerminalRunID string `json:"terminal_run_id,omitempty"`
	TerminalNativeProofSHA256 string `json:"terminal_native_proof_sha256,omitempty"`
	ObservationBindings []ObservationBinding `json:"observation_bindings,omitempty"`
	Delivery *DeliveryEvidence `json:"delivery,omitempty"`
	WireDeliveries []DeliveryEvidence `json:"wire_deliveries,omitempty"`
	ParentSHA256 string `json:"parent_sha256,omitempty"`
	TouchedAt time.Time `json:"touched_at,omitempty"`
	Complete      bool              `json:"complete,omitempty"`
	ProfileID     string            `json:"profile_id,omitempty"`
	Argv          []string          `json:"argv,omitempty"`
}

type registryFile struct {
	Version int             `json:"version"`
	Refs    []RegisteredRef `json:"refs"`
	NextID  uint64          `json:"next_id,omitempty"`
	PendingDelivery *wireDeliveryCheckpoint `json:"pending_delivery,omitempty"`
}

const maxRegistryMetadata = 32 << 20
const maxRegistryArtifact = 8 << 20
const maxRegistryBytes = 256 << 20

type registryKey struct {
	Ref Ref
	Owner, SessionID, Workspace, ProjectKey, ProjectID, Contract string
}

func keyFor(scope RegistryScope, ref Ref) registryKey {
	return registryKey{ref,scope.Owner,scope.SessionID,scope.Workspace,scope.ProjectKey,scope.ProjectID,scope.Contract}
}

type Registry struct {
	mu sync.Mutex
	root string
	ttl time.Duration
	maxRefs int
	refs map[registryKey]RegisteredRef
	nextID uint64
	pendingDelivery *wireDeliveryCheckpoint
}

// A fresh transaction reloads the last committed metadata under one shared
// process lock and (Linux/macOS) an OS lock. No stale in-memory registry can
// overwrite a sibling daemon's high-water mark.
var registryProcessLocks sync.Map

func NewRegistry(root string, ttl time.Duration, maxRefs int) (*Registry,error) {
	if root==""||ttl<=0{return nil,errors.New("invalid UCE registry configuration")}
	if maxRefs<=0||maxRefs>8192{maxRefs=1024}
	abs,err:=filepath.Abs(root);if err!=nil{return nil,err}
	root,err=filepath.EvalSymlinks(abs);if err!=nil{return nil,err}
	dir:=filepath.Join(root,"uce")
	if err=registryPrivateDir(dir);err!=nil{return nil,err}
	if err=registryPrivateDir(filepath.Join(dir,"artifacts"));err!=nil{return nil,err}
	r:=&Registry{root:root,ttl:ttl,maxRefs:maxRefs}
	done,err:=r.begin();if err!=nil{return nil,err};done()
	return r,nil
}

func registryPrivateDir(path string)error{
	if err:=os.Mkdir(path,0700);err!=nil&&!errors.Is(err,os.ErrExist){return err}
	info,err:=os.Lstat(path)
	if err!=nil{return err}
	if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return errors.New("unsafe UCE registry directory")}
	return nil
}

func(r *Registry) metadataPath() string {return filepath.Join(r.root,"uce","registry.json")}
func(r *Registry) artifactPath(digest string)string{return filepath.Join(r.root,"uce","artifacts",digest[:2],digest)}

// Begin exposes the durable registry transaction to lifecycle projection
// helpers in the server adapter. Callers must invoke the returned defer().
func(r *Registry) Begin()(func(),error){return r.begin()}

func(r *Registry) begin()(func(),error){
	r.mu.Lock()
	v,_:=registryProcessLocks.LoadOrStore(r.metadataPath(),&sync.Mutex{})
	m:=v.(*sync.Mutex);m.Lock()
	unlock,err:=lockRegistryDir(filepath.Dir(r.metadataPath()))
	if err!=nil{m.Unlock();r.mu.Unlock();return nil,err}
	done:=func(){unlock();m.Unlock();r.mu.Unlock()}
	if err=r.reloadLocked();err!=nil{done();return nil,err}
	if err=r.recoverWireDeliveryLocked();err!=nil{done();return nil,err}
	return done,nil
}

func readRegistryFile(path string, limit int64)([]byte,error){
	info,err:=os.Lstat(path);if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>limit{return nil,errors.New("unsafe or oversized UCE registry file")}
	f,err:=os.Open(path);if err!=nil{return nil,err};defer f.Close()
	opened,err:=f.Stat();if err!=nil||!os.SameFile(info,opened){return nil,errors.New("UCE registry file changed during open")}
	b,err:=io.ReadAll(io.LimitReader(f,limit+1))
	if err!=nil{return nil,err};if int64(len(b))>limit{return nil,errors.New("UCE registry file exceeds bound")}
	return b,nil
}

func(r *Registry) reloadLocked()error{
	b,err:=readRegistryFile(r.metadataPath(),maxRegistryMetadata)
	if errors.Is(err,os.ErrNotExist){r.refs=map[registryKey]RegisteredRef{};r.nextID=0;r.pendingDelivery=nil;return nil}
	if err!=nil{return err}
	var stored registryFile
	if json.Unmarshal(b,&stored)!=nil||stored.Version!=1||len(stored.Refs)>8192{return errors.New("UCE registry unreadable; refusing to reuse reference namespace")}
	refs:=make(map[registryKey]RegisteredRef,len(stored.Refs))
	for _,entry:=range stored.Refs{
		key:=keyFor(entry.Scope,entry.Ref)
		if _,exists:=refs[key];exists{return errors.New("duplicate durable UCE reference")}
		refs[key]=entry
		// Do not reuse a live allocator ID if an older metadata writer failed
		// to persist the high-water field.
		if stringsHasAllocatorPrefix(entry.Ref.ID){
			n,e:=strconv.ParseUint(entry.Ref.ID[1:],36,64);if e==nil&&n>stored.NextID{stored.NextID=n}
		}
	}
	r.refs=refs;r.nextID=stored.NextID;r.pendingDelivery=stored.PendingDelivery
	r.reconcileLegacyDependenciesLocked(stored.Refs)
	return nil
}

func stringsHasAllocatorPrefix(s string)bool{return len(s)>1&&s[0]=='n'}

func validDigest(s string)bool{_,err:=hex.DecodeString(s);return err==nil&&len(s)==64}
func utf8Valid(b []byte)bool{return utf8.Valid(b)&&!bytes.ContainsRune(b,0)}
func sameScope(a,b RegistryScope)bool{return keyFor(a,Ref{})==keyFor(b,Ref{})}
func equalSpans(a,b []Span)bool{
	if len(a)!=len(b){return false}
	for i:=range a{if a[i]!=b[i]{return false}}
	return true
}

// Normalize a union of exact ranges of the same immutable snapshot, never
// joining across a gap. A historical reference is not mutated to gain scope.
func NormalizeCoverage(c Coverage, lineCount int)(Coverage,error){
	if len(c.Ranges)>8192{return Coverage{},errors.New("UCE coverage range limit exceeded")}
	ranges:=append([]Span(nil),c.Ranges...)
	for _,span:=range ranges{
		if span.Start<1||span.End<span.Start||span.End>lineCount{return Coverage{},errors.New("invalid UCE coverage range")}
	}
	sort.Slice(ranges,func(i,j int)bool{if ranges[i].Start==ranges[j].Start{return ranges[i].End<ranges[j].End};return ranges[i].Start<ranges[j].Start})
	merged:=ranges[:0]
	for _,span:=range ranges{
		if len(merged)>0&&span.Start<=merged[len(merged)-1].End+1{
			if span.End>merged[len(merged)-1].End{merged[len(merged)-1].End=span.End}
		}else{merged=append(merged,span)}
	}
	if len(merged)==1&&merged[0].Start==1&&merged[0].End==lineCount{c.Full=true}
	c.Ranges=merged;return c,nil
}

func entryHasArtifact(e RegisteredRef)bool{return e.Kind==""||e.Kind=="snapshot"||e.Kind=="proposal"}

func(r *Registry) readArtifactLocked(digest string)([]byte,error){
	return r.readArtifactBoundedLocked(digest,maxRegistryArtifact)
}

// A caller with exact metadata must not read more than the declared bytes
// (plus the existing one-byte overflow sentinel), even for corrupt CAS.
func(r *Registry) readArtifactBoundedLocked(digest string,limit int64)([]byte,error){
	if limit<0||limit>maxRegistryArtifact{return nil,errors.New("invalid UCE artifact read bound")}
	if !validDigest(digest){return nil,errors.New("invalid UCE artifact digest")}
	dir:=filepath.Dir(r.artifactPath(digest))
	info,err:=os.Lstat(dir);if err!=nil{return nil,err}
	if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return nil,errors.New("unsafe UCE artifact directory")}
	b,err:=readRegistryFile(r.artifactPath(digest),limit)
	if err!=nil{return nil,err}
	if digestBytes(b)!=digest{return nil,errors.New("UCE artifact digest mismatch")}
	return b,nil
}

func(r *Registry) storeArtifactLocked(data []byte,digest string)error{
	if len(data)>maxRegistryArtifact||digestBytes(data)!=digest{return errors.New("invalid or oversized UCE artifact")}
	path:=r.artifactPath(digest)
	if err:=registryPrivateDir(filepath.Dir(path));err!=nil{return err}
	if _,err:=os.Lstat(path);err==nil{
		_,err=r.readArtifactLocked(digest);return err
	}else if !errors.Is(err,os.ErrNotExist){return err}
	return registryAtomicWrite(path,data)
}

func registryAtomicWrite(path string,data []byte)error{
	tmp,err:=os.CreateTemp(filepath.Dir(path),".uce-txn-*");if err!=nil{return err}
	defer os.Remove(tmp.Name())
	if _,err=tmp.Write(data);err!=nil{tmp.Close();return err}
	if err=tmp.Sync();err!=nil{tmp.Close();return err}
	if err=tmp.Close();err!=nil{return err}
	if err=os.Rename(tmp.Name(),path);err!=nil{return err}
	// Atomic replacement is already visible. Directory sync is best-effort
	// because some supported platforms do not allow syncing directories.
	if dir,e:=os.Open(filepath.Dir(path));e==nil{_ = dir.Sync();_ = dir.Close()}
	return nil
}

// Protect dependencies transitively while a proposal or another reference
// that needs them remains retained. Pin is separate from the immutable proof.
func(r *Registry) dependencies(e RegisteredRef)[]registryKey{
	// Successful published P owns its detached bytes. A successor pin
	// retains that P, not its historical source graph. Revision source
	// references are independently enumerated by proposalDependencies.
	if e.Kind=="proposal"&&validDigest(e.TerminalReceipt)&&e.TerminalRunID!=""{return nil}
	out:=make([]registryKey,0,len(e.Dependencies)+len(e.SourceRefs)+1)
	for _,ref:=range e.Dependencies{out=append(out,keyFor(e.Scope,ref))}
	for _,ref:=range e.SourceRefs{out=append(out,keyFor(e.Scope,ref))}
	if e.Ref.Kind==RefHandle{if ref,ok:=ParseRef(e.ProfileID);ok{out=append(out,keyFor(e.Scope,ref))}}
	return out
}

func(r *Registry) protectedLocked(extra []registryKey)map[registryKey]bool{
	protected:=map[registryKey]bool{}
	stack:=append([]registryKey(nil),extra...)
	now:=time.Now()
	for k,e:=range r.refs{
		if e.Pinned{stack=append(stack,k);continue}
		// A live derived catalog entry keeps its immutable backing, but
		// remains evictable itself. Terminal P registers own their bytes;
		// their original source dependencies need not stay pinned forever.
		if (e.Ref.Kind==RefHandle||e.Ref.Kind==RefSearch)&&now.Before(e.ExpiresAt){
			stack=append(stack,r.dependencies(e)...)
		}
	}
	for len(stack)>0{
		k:=stack[len(stack)-1];stack=stack[:len(stack)-1]
		if protected[k]{continue};protected[k]=true
		if e,ok:=r.refs[k];ok{stack=append(stack,r.dependencies(e)...)}
	}
	return protected
}

func(r *Registry) liveBytesLocked(addDigest string,addBytes int)int64{
	seen:=map[string]bool{}
	var total int64
	for _,e:=range r.refs{
		if entryHasArtifact(e)&&!seen[e.FullSHA256]{seen[e.FullSHA256]=true;total+=int64(e.Bytes)}
	}
	if addDigest!=""&&!seen[addDigest]{total+=int64(addBytes)}
	return total
}

func(r *Registry) evictLocked(now time.Time){
	protected:=r.protectedLocked(nil)
	for k,e:=range r.refs{if !protected[k]&&!now.Before(e.ExpiresAt){delete(r.refs,k)}}
}

func(r *Registry) makeRoomLocked(addDigest string,addBytes int,extra []registryKey)bool{
	now:=time.Now()
	for {
		// Recompute after every eviction: removing an unpinned H/Q may
		// release its parents. Do not evict a still-retained backing F
		// before the dependent catalog entry itself.
		protected:=r.protectedLocked(extra)
		for k,e:=range r.refs{if !protected[k]&&!now.Before(e.ExpiresAt){delete(r.refs,k)}}
		if len(r.refs)<r.maxRefs&&r.liveBytesLocked(addDigest,addBytes)<=maxRegistryBytes{return true}
		var oldest registryKey
		var stamp time.Time
		found:=false
		for k,e:=range r.refs{
			if protected[k]{continue}
			t:=e.TouchedAt;if t.IsZero(){t=e.CreatedAt}
			if !found||t.Before(stamp)||(t.Equal(stamp)&&registryKeyLess(k,oldest)){oldest=k;stamp=t;found=true}
		}
		if !found{return false}
		delete(r.refs,oldest)
	}
}

func registryKeyLess(a,b registryKey)bool{
	if a.Ref.String()!=b.Ref.String(){return a.Ref.String()<b.Ref.String()}
	if a.Owner!=b.Owner{return a.Owner<b.Owner}
	if a.SessionID!=b.SessionID{return a.SessionID<b.SessionID}
	if a.Workspace!=b.Workspace{return a.Workspace<b.Workspace}
	if a.ProjectKey!=b.ProjectKey{return a.ProjectKey<b.ProjectKey}
	if a.ProjectID!=b.ProjectID{return a.ProjectID<b.ProjectID}
	return a.Contract<b.Contract
}

func(r *Registry) allocateLocked(kind RefKind)string{
	if r.nextID==^uint64(0){return ""}
	r.nextID++
	return "n"+strconv.FormatUint(r.nextID,36)
}

func(r *Registry) saveLocked()error{
	keys:=make([]registryKey,0,len(r.refs));for k:=range r.refs{keys=append(keys,k)}
	sort.Slice(keys,func(i,j int)bool{return registryKeyLess(keys[i],keys[j])})
	refs:=make([]RegisteredRef,0,len(keys));for _,k:=range keys{refs=append(refs,r.refs[k])}
	b,err:=json.MarshalIndent(registryFile{Version:1,Refs:refs,NextID:r.nextID,PendingDelivery:r.pendingDelivery},"","  ")
	if err!=nil{return err}
	if len(b)>maxRegistryMetadata{return errors.New("UCE registry metadata limit exceeded")}
	if err=registryAtomicWrite(r.metadataPath(),append(b,'\n'));err!=nil{return err}
	return nil
}

// Only remove verified content-addressed objects no longer named by committed
// metadata. Never delete native History, unknown names, symlinks or other files.
func(r *Registry) pruneLocked(){
	keep:=map[string]bool{}
	for _,e:=range r.refs{if entryHasArtifact(e){keep[e.FullSHA256]=true}}
	root:=filepath.Join(r.root,"uce","artifacts")
	dirs,err:=os.ReadDir(root);if err!=nil{return}
	for _,dir:=range dirs{
		if len(dir.Name())!=2||!dir.IsDir()||dir.Type()&os.ModeSymlink!=0{continue}
		children,err:=os.ReadDir(filepath.Join(root,dir.Name()));if err!=nil{continue}
		for _,item:=range children{
			name:=item.Name()
			if !validDigest(name)||name[:2]!=dir.Name()||keep[name]||!item.Type().IsRegular(){continue}
			if _,err:=r.readArtifactLocked(name);err==nil{_ = os.Remove(r.artifactPath(name))}
		}
	}
}

func(r *Registry) Register(scope RegistryScope,kind RefKind,path string,data []byte,coverage Coverage,origin,receipt string,pin bool,parent ...string)(Ref,error){
	parentDigest:=""
	if len(parent)>1{return Ref{},errors.New("invalid UCE parent lineage")}
	if len(parent)==1{parentDigest=parent[0]}
	if origin=="native_post_state"{if !validDigest(parentDigest)||receipt==""{return Ref{},errors.New("missing UCE post-state lineage")}}else if parentDigest!=""{return Ref{},errors.New("unexpected UCE parent lineage")}
	if scope.Contract!=ContractVersion||origin==""||kind!=RefFile{return Ref{},errors.New("invalid UCE reference origin")}
	if _,err:=validateRelativePath(path,0);err!=nil{return Ref{},err}
	if !utf8Valid(data)||len(data)>maxRegistryArtifact{return Ref{},errors.New("UCE snapshot is not bounded UTF-8 text")}
	digest:=digestBytes(data)
	if coverage.Digest!=""&&coverage.Digest!=digest{return Ref{},errors.New("UCE coverage digest mismatch")}
	coverage.Digest=digest
	coverage,err:=NormalizeCoverage(coverage,len(rawLines(data)));if err!=nil{return Ref{},err}
	done,err:=r.begin();if err!=nil{return Ref{},err};defer done()
	now:=time.Now().UTC()
	protected:=r.protectedLocked(nil)
	for k,prior:=range r.refs{
		if k.Ref.Kind==kind&&sameScope(prior.Scope,scope)&&prior.Path==filepath.ToSlash(path)&&prior.FullSHA256==digest&&prior.Origin==origin&&prior.Receipt==receipt&&prior.ParentSHA256==parentDigest&&prior.Coverage.ProofVersion==coverage.ProofVersion&&prior.Coverage.Full==coverage.Full&&equalSpans(prior.Coverage.Ranges,coverage.Ranges)&&(protected[k]||now.Before(prior.ExpiresAt)){
			if _,err=r.readArtifactLocked(digest);err!=nil{return Ref{},err}
			changed:=false
			if pin&&!prior.Pinned{prior.Pinned=true;changed=true}
			if now.Sub(prior.TouchedAt)>=time.Minute{prior.TouchedAt=now;changed=true}
			if changed{r.refs[k]=prior;if err=r.saveLocked();err!=nil{return Ref{},err}}
			return prior.Ref,nil
		}
	}
	if !r.makeRoomLocked(digest,len(data),nil){return Ref{},errors.New("UCE registry capacity exhausted by pinned references")}
	id:=r.allocateLocked(kind);if id==""{return Ref{},errors.New("UCE reference namespace exhausted")}
	ref:=Ref{Kind:kind,ID:id}
	if err=r.storeArtifactLocked(data,digest);err!=nil{return Ref{},err}
	r.refs[keyFor(scope,ref)]=RegisteredRef{Ref:ref,Scope:scope,Kind:"snapshot",Path:filepath.ToSlash(path),FullSHA256:digest,Bytes:len(data),Coverage:coverage,Origin:origin,Receipt:receipt,ParentSHA256:parentDigest,CreatedAt:now,ExpiresAt:now.Add(r.ttl),Pinned:pin,TouchedAt:now}
	if err=r.saveLocked();err!=nil{return Ref{},err}
	r.pruneLocked();return ref,nil
}

// Explicit caller-chosen IDs are legacy metadata only. Never recreate an
// allocator namespace identifier after eviction through this API.
func(r *Registry) RegisterRecord(scope RegistryScope,ref Ref,entry RegisteredRef)error{
	if ref.ID==""||scope.Contract!=ContractVersion||stringsHasAllocatorPrefix(ref.ID)||ref.Kind==RefFile||ref.Kind==RefProposal{return errors.New("invalid explicit UCE record")}
	done,err:=r.begin();if err!=nil{return err};defer done()
	k:=keyFor(scope,ref)
	if _,exists:=r.refs[k];exists{return errors.New("UCE record identity already allocated")}
	entry.Ref=ref;entry.Scope=scope
	if !r.makeRoomLocked("",0,r.dependencies(entry)){return errors.New("UCE registry capacity exhausted")}
	now:=time.Now().UTC();entry.CreatedAt=now;entry.ExpiresAt=now.Add(r.ttl);entry.TouchedAt=now
	r.refs[k]=entry
	if err=r.saveLocked();err!=nil{return err};r.pruneLocked();return nil
}

func(r *Registry) AllocateRecord(scope RegistryScope,kind RefKind,entry RegisteredRef)(Ref,error){
	if scope.Contract!=ContractVersion||entry.Origin==""||entry.FullSHA256==""||kind==RefFile||kind==RefProposal{return Ref{},errors.New("invalid UCE record")}
	done,err:=r.begin();if err!=nil{return Ref{},err};defer done()
	entry.Scope=scope;entry.Ref.Kind=kind
	deps:=r.dependencies(entry)
	protected:=r.protectedLocked(nil)
	for _,k:=range deps{
		e,ok:=r.refs[k]
		if !ok||(!protected[k]&&!time.Now().Before(e.ExpiresAt)){return Ref{},newError(CodeRefExpired,0,k.Ref.String(),"backing reference expired; targeted native COLLECT required")}
	}
	if !r.makeRoomLocked("",0,deps){return Ref{},errors.New("UCE registry capacity exhausted by pinned references")}
	id:=r.allocateLocked(kind);if id==""{return Ref{},errors.New("UCE reference namespace exhausted")}
	ref:=Ref{Kind:kind,ID:id}
	now:=time.Now().UTC();entry.Ref=ref;entry.CreatedAt=now;entry.ExpiresAt=now.Add(r.ttl);entry.TouchedAt=now
	r.refs[keyFor(scope,ref)]=entry
	if err=r.saveLocked();err!=nil{return Ref{},err};r.pruneLocked();return ref,nil
}

func(r *Registry) lookupLocked(scope RegistryScope,ref Ref)(RegisteredRef,[]byte,error){
	k:=keyFor(scope,ref);entry,ok:=r.refs[k]
	if !ok{
		for other:=range r.refs{if other.Ref==ref{return RegisteredRef{},nil,newError(CodeScope,0,ref.String(),"reference belongs to another owner/session/workspace")}}
		return RegisteredRef{},nil,newError(CodeRefExpired,0,ref.String(),"unknown or expired reference; targeted native COLLECT required")
	}
	now:=time.Now()
	if !now.Before(entry.ExpiresAt)&&!r.protectedLocked(nil)[k]{return RegisteredRef{},nil,newError(CodeRefExpired,0,ref.String(),"reference expired; collect the target again")}
	if !entryHasArtifact(entry){if entry.FullSHA256==""{return RegisteredRef{},nil,newError(CodeBadReference,0,ref.String(),"record digest unavailable")};return entry,nil,nil}
	data,err:=r.readArtifactLocked(entry.FullSHA256)
	if err!=nil{return RegisteredRef{},nil,newError(CodeRefExpired,0,ref.String(),"snapshot/proposal artifact unavailable or changed; targeted native COLLECT required")}
	if len(data)!=entry.Bytes{return RegisteredRef{},nil,newError(CodeDrift,0,ref.String(),"artifact size mismatch")}
	// Bounded touch writes, independent of proof expiry.
	if now.Sub(entry.TouchedAt)>=time.Minute{
		entry.TouchedAt=now.UTC();entry.Counters++;r.refs[k]=entry
		if err=r.saveLocked();err!=nil{return RegisteredRef{},nil,err}
	}
	return entry,data,nil
}

func(r *Registry) Lookup(scope RegistryScope,ref Ref)(RegisteredRef,[]byte,error){
	done,err:=r.begin();if err!=nil{return RegisteredRef{},nil,err};defer done()
	entry,data,err:=r.lookupLocked(scope,ref)
	if entry.Kind=="proposal"{data=nil}
	return entry,data,err
}

func(r *Registry) Pin(scope RegistryScope,ref Ref,pinned bool)error{
	done,err:=r.begin();if err!=nil{return err};defer done()
	k:=keyFor(scope,ref);entry,ok:=r.refs[k]
	if !ok{return errors.New("unknown or out-of-scope UCE reference")}
	if pinned&&entry.TerminalReceipt!=""{return errors.New("cannot pin terminal UCE proposal")}
	if pinned&&!time.Now().Before(entry.ExpiresAt)&&!r.protectedLocked(nil)[k]{return newError(CodeRefExpired,0,ref.String(),"cannot pin expired reference")}
	entry.Pinned=pinned;r.refs[k]=entry
	if err=r.saveLocked();err!=nil{return err};return nil
}

func(r *Registry) Catalog(scope RegistryScope,limit int)[]RegisteredRef{
	done,err:=r.begin();if err!=nil{return nil};defer done()
	if limit<=0||limit>128{limit=128}
	protected:=r.protectedLocked(nil);now:=time.Now()
	entries:=[]RegisteredRef{}
	for k,e:=range r.refs{
		if sameScope(e.Scope,scope)&&(now.Before(e.ExpiresAt)||protected[k]){entries=append(entries,e)}
	}
	sort.Slice(entries,func(i,j int)bool{return entries[i].Ref.String()<entries[j].Ref.String()})
	if len(entries)>limit{entries=entries[:limit]}
	return entries
}

func DigestString(s string)string{sum:=sha256.Sum256([]byte(s));return hex.EncodeToString(sum[:])}
