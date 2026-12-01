package uce

// The metadata format remains v1. This additive marker describes only the
// retention index, not coverage, approval, or any native evidence.
const proposalDependencyVersion = 1

// Reconcile older P dependency indexes in memory, while the registry
// transaction is held. The next ordinary metadata commit persists the
// result. Do not rewrite artifacts, renew TTLs, restore evicted entries,
// or convert a retention edge into delivered source evidence.
func (r *Registry) reconcileLegacyDependenciesLocked(entries []RegisteredRef) {
	var remaining int64 = maxRegistryBytes
	for _, entry := range entries {
		if entry.Kind != "proposal" || entry.DependencyVersion != 0 ||
			(validDigest(entry.TerminalReceipt) && entry.TerminalRunID != "") {
			continue
		}
		// Bound the total legacy artifact reads even on malformed metadata.
		// Current records do not take this path.
		if entry.Bytes <= 0 || entry.Bytes > maxRegistryArtifact || int64(entry.Bytes) > remaining {
			continue
		}
		remaining -= int64(entry.Bytes)
		stored, err := r.verifiedPackageProposalLocked(entry)
		if err != nil {
			// Unverifiable legacy entries retain their existing edges.
			// Never guess an association or upgrade a damaged P.
			continue
		}
		canonical, err := Serialize(&stored.Proposal)
		if err != nil || canonical != stored.Canonical {
			continue
		}
		digest, err := Digest(&stored.Proposal)
		if err != nil || digest != stored.Digest {
			continue
		}
		// Keep previous explicit retention edges; a newer index can add
		// exact IR-owned edges but must not discard older dependencies.
		seen := make(map[Ref]bool, len(entry.Dependencies))
		for _, ref := range entry.Dependencies {
			seen[ref] = true
		}
		for _, ref := range proposalDependencies(&stored.Proposal) {
			if !seen[ref] {
				entry.Dependencies = append(entry.Dependencies, ref)
				seen[ref] = true
			}
		}
		entry.DependencyVersion = proposalDependencyVersion
		r.refs[keyFor(entry.Scope, entry.Ref)] = entry
	}
}
