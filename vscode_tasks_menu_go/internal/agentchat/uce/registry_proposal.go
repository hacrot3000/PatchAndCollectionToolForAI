package uce

import (
	"encoding/json"
	"errors"
	"time"
)

func proposalDependencies(p *Proposal)[]Ref{
	seen:=map[Ref]bool{}
	var refs []Ref
	add:=func(ref Ref){if ref.ID!=""&&!seen[ref]{seen[ref]=true;refs=append(refs,ref)}}
	if p.Revision!=nil{add(*p.Revision)}
	if p.Command!=nil{for _,ref:=range p.Command.Refs{add(ref)}}
	var walk func([]Operation)
	walk=func(ops []Operation){for _,op:=range ops{
		for _,ref:=range op.Refs{add(ref)}
		if op.Target!=nil{add(op.Target.Ref)}
		if op.Source!=nil{add(op.Source.Ref)}
		walk(op.Ops)
	}}
	walk(p.Ops);return refs
}

// RegisterProposal preserves immutable package binding, including when
// another owner/session uses the same canonical proposal ID.
func(r *Registry) RegisterProposal(scope RegistryScope,stored *StoredProposal,pin bool)(Ref,error){
	if stored==nil||scope.Contract!=ContractVersion{return Ref{},errors.New("invalid UCE proposal registration")}
	ref,ok:=ParseRef(stored.ID);if !ok||ref.Kind!=RefProposal{return Ref{},errors.New("invalid stored proposal id")}
	b,err:=json.Marshal(stored);if err!=nil{return Ref{},err}
	if len(b)>maxRegistryArtifact{return Ref{},errors.New("UCE proposal artifact exceeds limit")}
	digest:=digestBytes(b)
	done,err:=r.begin();if err!=nil{return Ref{},err};defer done()
	k:=keyFor(scope,ref)
	if prior,exists:=r.refs[k];exists{
		if prior.Kind!="proposal"||prior.FullSHA256!=digest{return Ref{},errors.New("UCE proposal identity already bound to a different immutable package")}
		if _,err=r.readArtifactLocked(digest);err!=nil{return Ref{},err}
		if pin&&!prior.Pinned{prior.Pinned=true;r.refs[k]=prior;if err=r.saveLocked();err!=nil{return Ref{},err}}
		return ref,nil
	}
	now:=time.Now().UTC()
	entry:=RegisteredRef{Ref:ref,Scope:scope,Kind:"proposal",FullSHA256:digest,Bytes:len(b),Coverage:Coverage{Full:true,Digest:stored.Digest},Origin:"uce_proposal",CreatedAt:now,ExpiresAt:now.Add(r.ttl),Pinned:pin,TouchedAt:now,Dependencies:proposalDependencies(&stored.Proposal)}
	if !r.makeRoomLocked(digest,len(b),r.dependencies(entry)){return Ref{},errors.New("UCE registry capacity exhausted by pinned references")}
	if err=r.storeArtifactLocked(b,digest);err!=nil{return Ref{},err}
	r.refs[k]=entry
	if err=r.saveLocked();err!=nil{return Ref{},err};r.pruneLocked();return ref,nil
}

func(r *Registry) LoadProposal(scope RegistryScope,ref Ref)(*StoredProposal,error){
	if ref.Kind!=RefProposal||ref.ID==""{return nil,newError(CodeBadReference,0,ref.String(),"requires a P reference")}
	done,err:=r.begin();if err!=nil{return nil,err};defer done()
	entry,b,err:=r.lookupLocked(scope,ref);if err!=nil{return nil,err}
	if entry.Kind!="proposal"{return nil,newError(CodeBadReference,0,ref.String(),"proposal record unavailable")}
	var stored StoredProposal
	if json.Unmarshal(b,&stored)!=nil{return nil,newError(CodeBadReference,0,ref.String(),"proposal artifact corrupt")}
	if stored.ID!=ref.String(){return nil,newError(CodeDrift,0,ref.String(),"proposal id mismatch")}
	return &stored,nil
}
