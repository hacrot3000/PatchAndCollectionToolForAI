# AI-generated Python PATCH retirement — 2026-12-07

Owner request: stop spending model output tokens on Python PATCH wrappers; use compact UCE/new data-only mechanism. Uploaded example manifest + 34,935-byte entrypoint embeds five target files as escaped byte strings; this is legacy package, not compiler-generated UCE OPS. Actual Python project source is legitimate content, not a reason to generate a Python mutation wrapper.

Findings: AI_STANDARD_PROMPTS in all three languages explicitly preferred Python and text fallback; PATCH_PACKAGE_GUIDE advertised Python as preferred. Legacy appendAgentProviderResult accepted taskdeck_submit_patch in UCE mode despite schema; appendAgentTextPatchProposal also lacked mode gate. Approval path lacked current-mode fence.

Implemented first slice: update external AI Pack authoritative prompts/docs to UCE or data-only native OPS ZIP; enforce default UCE mode at typed/text admission and old pending approval, actionable rejection, preserve already-attempted/UNKNOWN history. Existing explicitly opted-in legacy mode and manual native package compatibility retained pending separate retirement. No runtime Python removal, no automatic execution or new permissions. No conversion of supplied operational backup/restore scripts or execution of archive.

OPEN: audit all remaining AI Pack docs/copy prompts and legacy env selection, retire AI-only legacy mode without breaking existing native receipt/recovery; add external text-only data-only input path if required; verify real package and regression CI. Current external AI can already use existing OPS ZIP, not fabricated UCE refs. Tests authored; not yet run.

## External Compact OPS and CI repair
- Implement Paste text > PATCH · Compact OPS: grouped exact replacements with observed SHA256 and literal creates, data-only native ZIP, preflight and rollback, no commands, optional predecessor policy. Native OPS owns execution; no workspace source read/write at paste. Updated UI/tests and all three AI Standard Prompts. Legacy manual Python remains explicitly named.
- Corrected stale AI Pack checksums and converted CLP20 resume regression's new model call to UCE while preserving historical legacy ACK. Previous CI 47743551101 failed the old assumption; 47743551144 failed stale checksums. New tests not yet run. Next retire AI legacy mode and migrate remaining test fixtures without weakening old receipt/recovery protection.
