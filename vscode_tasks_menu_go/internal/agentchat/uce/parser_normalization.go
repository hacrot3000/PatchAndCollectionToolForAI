package uce

import "strings"

// FramingWarnings derives bounded metadata from the original immutable wire
// program; no persisted IR schema or historical proposal digest changes.
// CRLF is already accepted by uce-1. A single initial UTF-8 BOM is the only
// newly accepted framing. Never trim, repair or infer authored source rows.
func (p *Proposal) FramingWarnings() []string {
 if p==nil{return nil}
 var out []string
 if strings.HasPrefix(p.Original,"\ufeff"){out=append(out,"UCE_FRAME_BOM")}
 if strings.Contains(p.Original,"\r\n"){out=append(out,"UCE_FRAME_CRLF")}
 return out
}

// RawProgramDigest hashes the exact decoded e string, independently of
// the outer JSON arguments digest and the canonical persisted proposal.
func (p *Proposal) RawProgramDigest() string {
 if p==nil{return ""}
 return DigestString(p.Original)
}
