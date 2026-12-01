package uce

import (
	"encoding/json"
	"errors"
	"time"
)

// ProposalRefs returns the explicit UCE IR references shared by the resolver
// and durable registry. Guard handles are handled by the native UCP guard
// resolver, not loaded as ordinary edit targets.
func ProposalRefs(p *Proposal) []Ref {
	seen := map[Ref]bool{}
	var refs []Ref
	add := func(ref Ref) {
		if ref.ID != "" && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	if p.Revision != nil {
		add(*p.Revision)
	}
	for _,command:=range []*Operation{p.Command,p.Check}{
		if command==nil{continue}
		for _,ref:=range command.Refs{add(ref)}
		if ref,ok:=ParseRef(command.Profile);ok{add(ref)}
	}
	var walk func([]Operation)
	walk = func(ops []Operation) {
		for _, op := range ops {
			for _, ref := range op.Refs {
				add(ref)
			}
			if op.Target != nil {
				add(op.Target.Ref)
			}
			if op.Source != nil {
				add(op.Source.Ref)
			}
			walk(op.Ops)
		}
	}
	walk(p.Ops)
	return refs
}

// Registry-only dependency closure includes the UCE-owned guard handles.
// C guards are owned by UCM; do not invent a second pin or registry for them.
func proposalDependencies(p *Proposal)[]Ref{
 refs:=ProposalRefs(p)
 seen:=map[Ref]bool{}
 for _,ref:=range refs{seen[ref]=true}
 for _,guard:=range p.Guards{
  if ref,ok:=ParseRef(guard);ok&&(ref.Kind==RefFile||ref.Kind==RefHandle||ref.Kind==RefSearch)&&!seen[ref]{
   refs=append(refs,ref);seen[ref]=true
  }
 }
 return refs
}

// RegisterProposal preserves immutable package binding, including when
// another owner/session uses the same canonical proposal ID.
func (r *Registry) RegisterProposal(scope RegistryScope, stored *StoredProposal, pin bool) (Ref, error) {
	if stored == nil || scope.Contract != ContractVersion {
		return Ref{}, errors.New("invalid UCE proposal registration")
	}
	if !validateSavedRegisters(stored.Registers){return Ref{},errors.New("invalid staged UCE registers")}
	if err := stored.ValidateIdentity(); err != nil {
		return Ref{}, err
	}
	ref, ok := ParseRef(stored.ID)
	if !ok || ref.Kind != RefProposal {
		return Ref{}, errors.New("invalid stored proposal id")
	}
	b, err := json.Marshal(stored)
	if err != nil {
		return Ref{}, err
	}
	if len(b) > maxRegistryArtifact {
		return Ref{}, errors.New("UCE proposal artifact exceeds limit")
	}
	digest := digestBytes(b)
	done, err := r.begin()
	if err != nil {
		return Ref{}, err
	}
	defer done()
	k := keyFor(scope, ref)
	if prior, exists := r.refs[k]; exists {
		if prior.Kind != "proposal" || prior.FullSHA256 != digest {
			return Ref{}, errors.New("UCE proposal identity already bound to a different immutable package")
		}
		if _, err = r.readArtifactLocked(digest); err != nil {
			return Ref{}, err
		}
		if prior.TerminalReceipt != "" {
			return Ref{}, errors.New("UCE proposal already terminal")
		}
		if pin && !prior.Pinned {
			if !time.Now().Before(prior.ExpiresAt)&&!r.protectedLocked(nil)[k]{return Ref{},newError(CodeRefExpired,0,ref.String(),"proposal expired")}
			if err=r.validateSavedRegisterUsesLocked(scope,stored);err!=nil{return Ref{},err}
			prior.Pinned = true
			r.refs[k] = prior
			if err = r.saveLocked(); err != nil {
				return Ref{}, err
			}
		}
		return ref, nil
	}
	if err=r.validateRegisterStageLocked(scope,stored);err!=nil{return Ref{},err}
	if err=r.validateSavedRegisterUsesLocked(scope,stored);err!=nil{return Ref{},err}
	now := time.Now().UTC()
	entry := RegisteredRef{Ref: ref, Scope: scope, Kind: "proposal", FullSHA256: digest, Bytes: len(b), Coverage: Coverage{Full: true, Digest: stored.Digest}, Origin: "uce_proposal", CreatedAt: now, ExpiresAt: now.Add(r.ttl), Pinned: pin, TouchedAt: now, Dependencies: proposalDependencies(&stored.Proposal), DependencyVersion: proposalDependencyVersion, PackageDigest: stored.PackageDigest}
	if !r.makeRoomLocked(digest, len(b), r.dependencies(entry)) {
		return Ref{}, errors.New("UCE registry capacity exhausted by pinned references")
	}
	if err = r.storeArtifactLocked(b, digest); err != nil {
		return Ref{}, err
	}
	r.refs[k] = entry
	if err = r.saveLocked(); err != nil {
		return Ref{}, err
	}
	r.pruneLocked()
	return ref, nil
}

// ReplaceProposalLocked replaces lifecycle metadata under the caller's active
// registry transaction. Immutable proposal identity and package binding are
// checked against the currently committed artifact before replacement.
func (r *Registry) ReplaceProposalLocked(scope RegistryScope, ref Ref, previous, updated *StoredProposal) error {
	if previous == nil || updated == nil || previous.ID != ref.String() || updated.ID != ref.String() ||
		previous.Digest != updated.Digest || previous.Canonical != updated.Canonical ||
		previous.PackageDigest != updated.PackageDigest || previous.InvocationID != updated.InvocationID ||
		previous.ArgumentsSHA256 != updated.ArgumentsSHA256 || previous.NormalizedArgumentsSHA!=updated.NormalizedArgumentsSHA || digestMustJSON(previous.Proposal)!=digestMustJSON(updated.Proposal) || digestMustJSON(previous.Registers)!=digestMustJSON(updated.Registers) {
		return errors.New("UCE proposal identity changed during lifecycle update")
	}
	k := keyFor(scope, ref)
	entry, ok := r.refs[k]
	if !ok || entry.Kind != "proposal" || entry.FullSHA256 != digestMustJSON(previous) {
		return errors.New("UCE committed proposal changed during lifecycle update")
	}
	// A published receipt is immutable success evidence, not an editable
	// lifecycle projection. Do not let a later failed/unknown observation
	// contradict it or silently move the proposal to another native run.
	if entry.TerminalReceipt!="" {
		if !updated.Terminal||!updated.EvidenceVerified||updated.Status!="PASS"||updated.NativeRunID!=entry.TerminalRunID{
			return errors.New("UCE published proposal lifecycle conflict")
		}
		if previous.Terminal&&(previous.Status!=updated.Status||previous.NativeRunID!=updated.NativeRunID||previous.MutationState!=updated.MutationState){
			return errors.New("UCE published proposal outcome is immutable")
		}
	}
	b, err := json.Marshal(updated)
	if err != nil {
		return err
	}
	digest := digestBytes(b)
	if len(b)>maxRegistryArtifact{return errors.New("UCE proposal lifecycle artifact exceeds limit")}
	// A replacement is not a new reference, but can grow CAS storage.
	// Count the net digest set under the same transaction, keeping this
	// P and its dependency closure safe. Roll back in-memory metadata
	// on any pre-commit failure.
	priorRefs:=make(map[registryKey]RegisteredRef,len(r.refs))
	for key,value:=range r.refs{priorRefs[key]=value}
	delete(r.refs,k)
	if !r.makeRoomLocked(digest,len(b),r.dependencies(entry)){
		r.refs=priorRefs
		return errors.New("UCE registry capacity exhausted by pinned references")
	}
	if err = r.storeArtifactLocked(b, digest); err != nil {
		r.refs=priorRefs
		return err
	}
	entry.FullSHA256 = digest
	entry.Bytes = len(b)
	r.refs[k] = entry
	if err=r.saveLocked();err!=nil{r.refs=priorRefs;return err}
	r.pruneLocked()
	return nil
}

func digestMustJSON(v any) string { b, _ := json.Marshal(v); return digestBytes(b) }

func (r *Registry) LoadProposal(scope RegistryScope, ref Ref) (*StoredProposal, error) {
	if ref.Kind != RefProposal || ref.ID == "" {
		return nil, newError(CodeBadReference, 0, ref.String(), "requires a P reference")
	}
	done, err := r.begin()
	if err != nil {
		return nil, err
	}
	defer done()
	entry, b, err := r.lookupLocked(scope, ref)
	if err != nil {
		return nil, err
	}
	if entry.Kind != "proposal" {
		return nil, newError(CodeBadReference, 0, ref.String(), "proposal record unavailable")
	}
	var stored StoredProposal
	if json.Unmarshal(b, &stored) != nil {
		return nil, newError(CodeBadReference, 0, ref.String(), "proposal artifact corrupt")
	}
	if stored.ID != ref.String() {
		return nil, newError(CodeDrift, 0, ref.String(), "proposal id mismatch")
	}
	return &stored, nil
}

// ReleaseSuccessfulProposal records a terminal outcome separately from the
// immutable P artifact. Only a server caller that has committed the exact
// native success and provider acknowledgement may invoke it. No native
// mutation, retry or provider acknowledgement is performed here.
type ProposalInvocationBinding struct{ InvocationID, ArgumentsSHA256, NativeProofSHA256 string }

func (r *Registry) ReleaseSuccessfulProposal(scope RegistryScope, packageDigest, runID, receiptDigest string, binding ...ProposalInvocationBinding) error {
	if len(binding)>1 || !validDigest(packageDigest) || !validDigest(receiptDigest) || runID == "" || len(runID) > 128 {
		return errors.New("invalid UCE terminal receipt binding")
	}
	done, err := r.begin()
	if err != nil {
		return err
	}
	defer done()
	var key registryKey
	found := false
	now := time.Now()
	protected := r.protectedLocked(nil)
	for k, e := range r.refs {
		if e.Kind != "proposal" || !sameScope(e.Scope, scope) {
			continue
		}
		if (!now.Before(e.ExpiresAt) && !protected[k]) || (e.PackageDigest != "" && e.PackageDigest != packageDigest) {
			continue
		}
		// Use the same exact CAS/identity/size gate as ProposalForPackage.
		// A corrupt candidate, especially an unindexed legacy P, cannot be
		// excluded from the candidate set by guessing its package ownership.
		stored, err := r.verifiedPackageProposalLocked(e)
		if err != nil {
			return err
		}
		if stored.PackageDigest != packageDigest {
			continue
		}
		if len(stored.Registers)>0&&(len(binding)!=1||!validDigest(binding[0].NativeProofSHA256)){return errors.New("saved register publication requires exact invocation and native proof binding")}
		if stored.Terminal&&(stored.Status!="PASS"||stored.NativeRunID!=runID){return errors.New("UCE terminal lifecycle conflicts with successful publication")}
		if e.TerminalReceipt==""{
			if err=r.validateRegisterStageLocked(scope,stored);err!=nil{return err}
		}
		if len(binding)==1&&(stored.InvocationID!=binding[0].InvocationID||!validDigest(binding[0].ArgumentsSHA256)||(stored.ArgumentsSHA256!=binding[0].ArgumentsSHA256&&stored.NormalizedArgumentsSHA!=binding[0].ArgumentsSHA256)){return errors.New("UCE terminal invocation/argument mismatch")}
		if stored.ValidateIdentity()!=nil||!validateSavedRegisters(stored.Registers){return errors.New("invalid UCE terminal proposal artifact")}
		if found {
			return errors.New("ambiguous UCE terminal package binding")
		}
		key = k
		found = true
	}
	if !found {
		return nil
	}
	e := r.refs[key]
	if e.TerminalReceipt != "" {
		if e.TerminalReceipt == receiptDigest && e.TerminalRunID == runID {
			if e.TerminalNativeProofSHA256!=""&&(len(binding)!=1||binding[0].NativeProofSHA256!=e.TerminalNativeProofSHA256){return errors.New("conflicting UCE native proof")}
			return nil
		}
		return errors.New("conflicting UCE terminal receipt")
	}
	e.PackageDigest = packageDigest
	e.TerminalReceipt = receiptDigest
	e.TerminalRunID = runID
	if len(binding)==1{e.TerminalNativeProofSHA256=binding[0].NativeProofSHA256}
	e.Pinned = false
	// Dependencies are protected by the closure of any other still-pinned P.
	// Do not clear independent explicit pins left by previous versions.
	e.TouchedAt = time.Now().UTC()
	e.ExpiresAt = e.TouchedAt.Add(r.ttl)
	r.refs[key] = e
	return r.saveLocked()
}


// verifiedPackageProposalLocked reads a bound P artifact without creating or
// upgrading authority. Older v1 metadata may omit the package index; only the
// exact content-addressed artifact can supply it. A contradictory index must
// never be silently repaired from another record.
func (r *Registry) verifiedPackageProposalLocked(entry RegisteredRef) (*StoredProposal, error) {
	if entry.Kind != "proposal" || entry.Ref.Kind != RefProposal || entry.Bytes <= 0 || entry.Bytes > maxRegistryArtifact {
		return nil, errors.New("invalid UCE package record")
	}
	raw, err := r.readArtifactBoundedLocked(entry.FullSHA256,int64(entry.Bytes))
	if err != nil {
		return nil, err
	}
	var stored StoredProposal
	if len(raw) != entry.Bytes || json.Unmarshal(raw, &stored) != nil ||
		stored.ID != entry.Ref.String() || stored.ValidateIdentity() != nil ||
		!validDigest(stored.PackageDigest) ||
		(entry.PackageDigest != "" && entry.PackageDigest != stored.PackageDigest) {
		return nil, errors.New("invalid UCE package ownership")
	}
	return &stored, nil
}

// PendingProposalPackages is a bounded exact package index for best-effort
// receipt recovery. Legacy entries without an index are verified from CAS.
// No proposal is created or released by enumerating this list.
func (r *Registry) PendingProposalPackages(scope RegistryScope) (map[string]bool, error) {
	done, err := r.begin()
	if err != nil {
		return nil, err
	}
	defer done()
	out := map[string]bool{}
	for _, entry := range r.refs {
		if entry.Kind != "proposal" || !sameScope(scope, entry.Scope) || !entry.Pinned || entry.TerminalReceipt != "" {
			continue
		}
		// Keep indexed enumeration cheap; the exact native receipt gate
		// independently verifies ownership before release.
		digest := entry.PackageDigest
		if digest == "" {
			stored, err := r.verifiedPackageProposalLocked(entry)
			if err != nil {
				continue
			}
			digest = stored.PackageDigest
		}
		if validDigest(digest) {
			out[digest] = true
		}
	}
	return out, nil
}


// LoadPublishedRegisters accepts only the exact receipt-gated private P
// metadata. A pending, rejected, partial or merely terminal projection has
// no authority. Register bytes expire with the bounded P artifact, and are
// retained transitively by any new pending proposal that references this P.
func(r *Registry) LoadPublishedRegisters(scope RegistryScope,ref Ref)(map[string]SavedRegister,error){
 if ref.Kind!=RefProposal{return nil,newError(CodeBadReference,0,ref.String(),"saved register requires P reference")}
 done,err:=r.begin();if err!=nil{return nil,err};defer done()
 entry,raw,err:=r.lookupLocked(scope,ref);if err!=nil{return nil,err}
 return publishedRegisters(entry,raw)
}

func publishedRegisters(entry RegisteredRef,raw []byte)(map[string]SavedRegister,error){
 ref:=entry.Ref
 if entry.Kind!="proposal"||!validDigest(entry.TerminalReceipt)||entry.TerminalRunID==""{return nil,newError(CodeScope,0,ref.String(),"saved registers not confirmed by native success and acknowledgement")}
 if entry.TerminalNativeProofSHA256!=""&&!validDigest(entry.TerminalNativeProofSHA256){return nil,newError(CodeDrift,0,ref.String(),"invalid native publication proof")}
 var stored StoredProposal
 if json.Unmarshal(raw,&stored)!=nil||stored.ID!=ref.String()||stored.ValidateIdentity()!=nil||stored.PackageDigest!=entry.PackageDigest||!validateSavedRegisters(stored.Registers){return nil,newError(CodeDrift,0,ref.String(),"saved register artifact invalid")}
 if len(stored.Registers)>0&&!validDigest(entry.TerminalNativeProofSHA256){return nil,newError(CodeScope,0,ref.String(),"saved register publication lacks exact native proof; targeted COLLECT required")}
 if stored.Terminal&&(stored.Status!="PASS"||stored.NativeRunID!=entry.TerminalRunID){return nil,newError(CodeScope,0,ref.String(),"saved register lifecycle conflicts with native success")}
 return stored.Registers,nil
}


// ProposalForPackage is an exact local lookup, not the bounded model
// catalog. It fails closed on duplicate or corrupt package ownership.
// Missing legacy indexes are read-only fallbacks; no TTL, pin, receipt,
// scope or stored proposal is changed by lookup.
func (r *Registry) ProposalForPackage(scope RegistryScope, packageDigest string) (Ref, error) {
	if !validDigest(packageDigest) {
		return Ref{}, errors.New("invalid UCE package digest")
	}
	done, err := r.begin()
	if err != nil {
		return Ref{}, err
	}
	defer done()
	var found Ref
	now := time.Now()
	protected := r.protectedLocked(nil)
	for k, entry := range r.refs {
		if entry.Kind != "proposal" || !sameScope(scope, entry.Scope) ||
			(entry.PackageDigest != "" && entry.PackageDigest != packageDigest) ||
			(!now.Before(entry.ExpiresAt) && !protected[k]) {
			continue
		}
		stored, err := r.verifiedPackageProposalLocked(entry)
		if err != nil {
			// An unreadable unindexed P cannot be excluded from the
			// candidate set. Do not guess or return a possibly ambiguous P.
			return Ref{}, err
		}
		if stored.PackageDigest != packageDigest {
			continue
		}
		if found.ID != "" {
			return Ref{}, errors.New("ambiguous UCE package ownership")
		}
		found = entry.Ref
	}
	if found.ID == "" {
		return Ref{}, errors.New("UCE package proposal unavailable")
	}
	return found, nil
}
