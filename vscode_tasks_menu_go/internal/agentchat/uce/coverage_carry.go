package uce

import (
	"bytes"
	"errors"
)

// Adapted conservatively from Oh My Pi crates/edit/src/store.rs
// carried_seen_lines at fbac17db52765f7e09916c08f9020000ef37a824 (MIT).
// Copyright (c) 2025 Mario Zechner; 2025–2026 Can Bölük;
// 2026 Stencil Labs, Inc. License: docs/taskdeck_ai_agent/upstream/oh-my-pi/LICENSE.
//
// Upstream carries unshifted equal diff runs. UCE's safe subset requires
// exact raw bytes, same coordinate, unique line and matching adjacent context.
// It never promotes a digest or a normalized hash to native write authority.
// Shifted candidates belong to the separate advisory recovery path.

const maxCarryLines=100000

// CandidateCarryCoverage returns a historical candidate, NEVER an authorized
// post-state F or active-context proof. Caller must independently verify a
// native receipt's exact pre/post-state, scope and previous delivered evidence
// before any promotion. Unknown/partial native mutation must not use it.
func CandidateCarryCoverage(parent,child []byte,previous Coverage)(Coverage,error){
	none:=Coverage{Digest:digestBytes(child)}
	if len(parent)>maxRegistryArtifact||len(child)>maxRegistryArtifact||
		bytes.Count(parent,[]byte{'\n'})>=maxCarryLines||bytes.Count(child,[]byte{'\n'})>=maxCarryLines||
		!utf8Valid(parent)||!utf8Valid(child){return none,errors.New("UCE carry input exceeds supported text bounds")}
	if previous.ProofVersion!=1||previous.Digest!=digestBytes(parent){return none,errors.New("UCE carry requires exact previous coverage proof")}
	oldRows,newRows:=rawLines(parent),rawLines(child)
	cov,err:=NormalizeCoverage(previous,len(oldRows));if err!=nil{return none,err}
	if bytes.Equal(parent,child){
		cov.ProofVersion=0;cov.Digest=none.Digest;return cov,nil
	}
	if bomOffset(parent)!=bomOffset(child){return none,nil}
	old:=make([]string,len(oldRows));current:=make([]string,len(newRows))
	oldCount,newCount:=map[string]int{},map[string]int{}
	for i,row:=range oldRows{old[i]=string(parent[row.start:row.end]);oldCount[old[i]]++}
	for i,row:=range newRows{current[i]=string(child[row.start:row.end]);newCount[current[i]]++}
	seen:=make([]bool,len(oldRows))
	if cov.Full{for i:=range seen{seen[i]=true}}else{
		for _,span:=range cov.Ranges{for i:=span.Start-1;i<span.End;i++{seen[i]=true}}
	}
	n:=len(old);if len(current)<n{n=len(current)}
	var carried []Span
	for i:=0;i<n;i++{
		if !seen[i]||old[i]!=current[i]||oldCount[old[i]]!=1||newCount[old[i]]!=1{continue}
		before:=i>0&&old[i-1]==current[i-1]
		after:=i+1<n&&old[i+1]==current[i+1]
		if !before&&!after{continue}
		line:=i+1
		if len(carried)>0&&carried[len(carried)-1].End==line-1{carried[len(carried)-1].End=line}else{
			carried=append(carried,Span{Start:line,End:line})
			if len(carried)>8192{return none,errors.New("UCE carry range limit exceeded")}
		}
	}
	none.Ranges=carried
	return NormalizeCoverage(none,len(newRows))
}
