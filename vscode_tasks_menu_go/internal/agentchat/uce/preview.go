package uce

import (
	"fmt"
	"sort"
	"strings"
)

// CompactPreview is a bounded, model-visible operation summary. It contains
// paths, line counts and statuses only; full content stays in native evidence
// and the compiled package.
func CompactPreview(p *Proposal, res *Resolution) string {
	if p == nil {
		return ""
	}
	parts := make([]string, 0, 8)
	parts = append(parts, fmt.Sprintf("v=%s ops=%d", p.Version, len(p.Ops)))
	if p.Revision != nil {
		parts = append(parts, "rev="+p.Revision.String())
	}
	if p.Command != nil {
		parts = append(parts, "run="+p.Command.Profile)
	}
	if p.Check != nil {
		parts = append(parts, "check="+p.Check.Profile)
	}
	if len(p.Guards) > 0 {
		guards := append([]string(nil), p.Guards...)
		sort.Strings(guards)
		parts = append(parts, "guards="+strings.Join(guards, ","))
	}
	if res != nil {
		changes := make([]string, 0, len(res.Changes))
		for _, c := range res.Changes {
			changes = append(changes, c.Action+":"+c.Path)
		}
		sort.Strings(changes)
		if len(changes) > 8 {
			changes = append(changes[:8], fmt.Sprintf("+%d", len(changes)-8))
		}
		parts = append(parts, "changes="+strings.Join(changes, ","))
	}
	return strings.Join(parts, " ")
}

// UnsupportedAdvice gives the minimum next step for a typed UCE capability
// rejection without claiming a native operation succeeded.
func UnsupportedAdvice(err error) string {
	if err == nil {
		return ""
	}
	var ue *UCError
	for e := err; e != nil; {
		if typed, ok := e.(*UCError); ok {
			ue = typed
			break
		}
		unwrapper, ok := e.(interface{ Unwrap() error })
		if !ok {
			break
		}
		e = unwrapper.Unwrap()
	}
	if ue == nil {
		return ""
	}
	switch ue.Code {
	case CodeRefExpired, CodeScope, CodeBadReference:
		return "next=targeted_native_COLLECT then use a newly delivered F/H/Q/C handle"
	case CodeUnsupported, CodeCommandDenied:
		return "next=approved_native_profile; no inline shell, script or new right"
	case CodeConflict, CodeDrift:
		return "next=revise_the_exact_op_or_review_native_receipt; do not replay an ambiguous call"
	case CodeLimit:
		return "next=split_into_bounded_ops or raise native limits through owner settings"
	default:
		return ""
	}
}
