# Oh My Pi development reference

Canonical upstream: https://github.com/can1357/oh-my-pi.git (main).
Research pin: fbac17db52765f7e09916c08f9020000ef37a824 (workspace 19.3.0, not a release tag).
GitHub ref and pin were read on 2026-11-30; upstream main equaled the pin. This is remote metadata, not a local Git fetch.

## Usage
From repository root, run scripts/upstream/omp-fetch.sh to create a detached checkout of the research pin in the external cache and fetch origin/main. Run omp-status.sh, omp-diff.sh and omp-report.sh for read-only inspection. All accept --cache PATH and --offline. The cache defaults to `$XDG_CACHE_HOME/taskdeck/upstream/oh-my-pi` or `$HOME/.cache/taskdeck/upstream/oh-my-pi`; alternatively set TASKDECK_OMP_CACHE. Cache must be outside TaskDeck. A dirty or differently pinned checkout is never reset by the tooling. No runtime installer, Go package or native PATCH changes.

The tracked lock is a reviewed record, not an automatically rewritten fetch receipt. Null fetch/review/integration values mean no corresponding operation has been evidenced. See PORT_MAP.md, COMPATIBILITY.md and CHANGELOG.md. An upstream report is advisory only; never run upstream install/build scripts from fetch or report.

## Licensing
Root MIT text is preserved verbatim in LICENSE (upstream blob 09a0c6c926a81c9d56dc3326cff1e5358c63c6d6). Retain notices in copied or substantially adapted source and fixtures; identify source pin, blob, path, symbol and local commit in PORT_MAP. Before distributing any port, inspect file-level notices, dependency crate/grammar licenses and Cargo.lock at the actual pin; record SPDX identifiers, version, license text and obligations. MIT root does not establish third-party dependency licensing. No dependency code is redistributed by this batch. Unknown or incompatible licensing blocks distribution of the affected port, not reference research.

## Frontiers
Research pin is immutable for reproducibility. Fetch receipts identify observed origin/main; review frontier requires explicit triage of relevant changes; integration frontier requires verified dispositions and retained deferred items. Per-module pins remain authoritative. Never advance reviewed or integrated SHA merely because fetch succeeded. Non-ancestor candidates require explicit review, not automatic rebase. Normal TaskDeck usage requires neither upstream checkout nor Rust.

For the update lifecycle and decision schema, see [MAINTENANCE.md](MAINTENANCE.md). The triage command emits a proposal only; it does not rewrite the lock or execute upstream code.
