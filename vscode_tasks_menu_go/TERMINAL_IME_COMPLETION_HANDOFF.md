# Terminal IME / completion correctness handoff

Scope: TaskDeck web terminal, Vietnamese Telex (especially macOS), PTY latency and autocomplete. Preserve native xterm input, SSH, Broadcast, reserved agents and interactive programs. Do not guess or synthesize missing spaces.

## Checklist
- [x] A1 inspect current input/echo/suggestion flow, xterm vendor 6.0.0.
- [x] A2 invalidate stale candidates synchronously before forwarding input; gate on rendered echo; keep synthetic acceptance pending until expected echo.
- [x] B1 observe composition start/end and legacy IME key 229 without consuming IME keys.
- [x] B2 focused regression cases for stale echo and IME key ownership (source added).
- [x] A3 run focused keyboard/path regressions (including Broadcast cases) in mock JS harness; refine control/edit handling and Unicode cell offsets. Real Node/PTY/browser validation pending.
- [x] C1 native browser text entry fallback (explicit insert, no implicit execution).
- [x] D1 inspect upstream xterm IME fix and decide on reviewed vendoring/backport.
- [ ] E1 actual macOS Telex/Firefox/Chrome/Safari and local/SSH validation; no claim of platform fix before evidence.

## Checkpoint 1
Base: 9eaa95f1b8b2d16b26abb80926330a41b3ab225d
Source changes: smartterminal.js, keyboard/path UI tests.
Validation: source implementation only; tests not yet executed. Echo prediction covers end-of-line printable input and simple deletion; unknown edits await changed rendered output. Composition settling is a conservative short UI guard, not a guarantee about browser IME correctness. No vendor changes.
Next: focused executable regressions, then native input fallback and Unicode safety.

## Checkpoint 2
Base: a9800d055d0cf7d3d21145224629238d0d02e9b8
- [x] C1 Native browser IME input button/modal; insert printable single-line text through public xterm input API (normal onData path, never implicit Enter).
- [x] A3a use xterm cell coordinates rather than UTF-16 offsets; disallow alternate buffer, invalid cursor, and task sessions; cover ordinary input after partial completion and final partial acceptance.
- [x] D1 upstream review: xterm 6.0.0 is installed. Relevant open reports https://github.com/xtermjs/xterm.js/issues/6144 and https://github.com/xtermjs/xterm.js/issues/6078; no reviewed universal Telex patch established. Do not patch minified vendor speculatively. Native modal is the explicit fallback; direct terminal IME requires real browser traces/validation.
- [x] A3b execute focused tests through connector-based JS harness (see later checkpoints); container cannot resolve github.com.
- [ ] E1 macOS physical IME validation.
Next: run focused regressions, update handoff with actual outcomes. Existing IME timer is not a substitute for platform evidence. Unknown edits use changed-render recovery, not a server-side acknowledgement.

## Checkpoint 3
Base: 6321de89dbc7153ddcd5700803f5ac48e8e862fb
- [x] Previous checkpoint focused keyboard/path tests: 45/45 passed using fetched repository source in a JavaScript harness with mocked Node/DOM interfaces. This is not real Node CI or browser/macOS validation.
- [x] A3c queue a fast Tab only for the previously visible candidate, exact expected echoed line, same socket and fresh ranking; cancel on further typing, composition or tab switch. Reject ambiguous overlapping control echoes rather than speculate.
- [x] C2 add native input tests for composition, exact single send, newline rejection and stale socket.
- [x] Run checkpoint 3 focused regressions and record evidence (49/49).
- [ ] Real browser/macOS validation remains open; upstream xterm direct-input defect is not claimed fixed.

## Checkpoint 4
Base: 4f855fc22f542c04150d5ac8b66826989516475c
- [x] Checkpoint 3: focused mock keyboard/path tests 49/49 passed (connector JS harness, not Node CI).
- [x] A3d fallback Bash without OSC: restore autocomplete on a rendered empty prompt after Enter/Ctrl+C; bound deferred Tab intent to 3 seconds, while never timing out the underlying echo guard into an unsafe acceptance.
- [x] Execute updated tests, record evidence (51/51).
- [ ] E1 real macOS browser/IME and SSH integration. No speculative vendor modification.

## Validation checkpoint
Tested source commit: 924955c600541fce6fbba614b18a8e6f5d0d2d6c
- PASS 51/51 cases from test_smartterminal_keyboard.cjs and test_smartterminal_path_ui.cjs in connector JavaScript harness with mocked Node APIs/DOM/PTY; no failures.
- NOT_RUN real Node runner, full Go build/CI and real browser/PTY; git HTTPS from execution container cannot resolve github.com.
- NOT_RUN physical macOS Telex/VNI, Safari/Chrome/Firefox and SSH high-latency tests. In particular native xterm loss of spaces without composition events is not claimed fixed. The opt-in native IME input modal is implemented; upstream vendor replacement remains deferred pending reproducible traces and reviewed fix.
- Next: run `node --test test_smartterminal_keyboard.cjs test_smartterminal_path_ui.cjs test_smartterminal_broadcast.cjs test_smartterminal_reserved_prompt.cjs` from vscode_tasks_menu_go; verify direct Telex, IME modal and exact PTY input on macOS, then decide on targeted vendor backport. Keep native COLLECT/PATCH and unrelated work untouched.

## Checkpoint 5 — reviewed xterm backport
Base: c88b60ab447254fe1cbaa84158f9fb630a246d39
- [x] Confirmed upstream #6144 closed, PR #6200 merged (f211a26a1cbd34260520ee53b66eba0aee515ca5). Backport only the modifier-key gate change into pinned xterm 6.0.0; preserve exact remaining bundle bytes. Provenance and executable method-level test added.
- [x] Execute targeted vendor regression and record outcome (2/2 at checkpoint 5).
- #5887/#6045/#6078 remain distinct open issues; relaxing the general input gate alone can duplicate text. No claim that #6200 alone fixes Vietnamese Telex space loss.

## Checkpoint 6 — direct macOS 229 commits
Base: a27721b8cb9b5aba36976d9991d47340f3d366d9
- [x] Checkpoint 5 vendor method tests 2/2 PASS; full vendor JS parse PASS in connector harness.
- [x] Implement scoped local vendor repair for #5887/#6045: macOS non-composition 229 keydown leaves input gate open; accepted insertText invalidates deferred textarea diff via generation. Real composition and non-Mac behavior retain legacy paths. No inferred space or arbitrary DEL synthesis added.
- [x] Add test sequences for input-first rollover, keyup-first, timer-first, slow, keydown-first, no input event, actual composition and non-Mac.
- [x] Run focused vendor tests and compare baseline reproduction (checkpoint 7); physical Telex/VNI validation pending.

## Checkpoint 7 — ordinary Space and event diagnostics
Base: ed8bdcb3138b01b27bafe2acc7a9305ee9bf9775
- [x] Checkpoint 6: 6/6 targeted vendor method tests PASS; vendor parse PASS. Stock baseline fails modifier case and direct rollover (duplicated `git pull`), patched bundle passes. Results are synthetic, not physical IME.
- [x] Handle macOS unmodified Space keydown with input-only delivery, retaining keypress deduplication and modified-space behavior. No guessed spaces.
- [x] Add opt-in, target-scoped `ime-dom` event metadata to existing Autocomplete Trace, including event order, input length, space count, 229, composition and xterm gate flags, never literal typed data or textarea value. Existing trace may still expose its documented filename/path samples; review before sharing.
- [x] Execute targeted new regressions and record result (checkpoint 8/9).
- [ ] Real Telex/VNI macOS validation; mixed replacement/deletion or composition event shapes beyond synthetic cases remain unverified.

## Checkpoint 8 — preserve reserved directives
Base: 4b4fc9fbf8177f3fab1310cd6652082508da7550
- Expanded focused run: 76/79 PASS; the three failures were OSC-less reserved `\\do` command/history and `\\ai`. Cause: prior echo tracking marked the current character pending before the reserved directive classifier could inspect the empty prompt; prior `getInputLine` also returned null for a verified plain Bash fallback.
- [x] Classify reserved input against the pre-input state, track echo only for native-forwarded input, and read the verified fallback prompt when safe. Preserve the existing help/agent permission and target verification paths; no changes to agent command implementation.
- [x] Re-run expanded focused suite (79/79 PASS, see checkpoint 9).

## Checkpoint 9 — focused verification and remaining hardware gate
Tested code: 81c38d57800d6e3213bc6bef1b58ba8338fdf5ed
- PASS 79/79 targeted tests: xterm vendor method tests (9), keyboard/path UI (52), Broadcast (7), reserved prompt (11). Executed fetched source using connector JavaScript harness with mocked Node/DOM/PTY interfaces, not the native Node runner. All three prior reserved-directive regressions are fixed. Vendor and changed smartterminal script parse PASS; unrelated Broadcast ES module was exercised through its existing extracted-function tests, not parsed as a classic script.
- Source checkpoints: a27721b (#6200 backport), a2b8a1b (macOS 229 and diff coordination), 4b4fc9f (Space and metadata trace), 81c38d5 (reserved directive ordering).
- Physical macOS Telex/VNI not run; known tested event shapes do not cover all IMEs or mixed replacement/deletion events. Native IME input remains available. Do not claim full physical-platform resolution or TECHNICALLY_COMPLETE until validation. No full Go/CI run.
- Next task: on macOS, enable Autocomplete Trace in terminal settings if needed; Start trace for a disposable local shell, type `git pull` without Enter, then `git status`, `supc` + Tab, Vietnamese accented text. Clear the line with Ctrl+C between cases; do not type secrets. Stop, download JSON; compare `ime-dom` input length/space count, `ondata` and PTY echo. Repeat on Firefox/Chrome/Safari and SSH. If a new event ordering fails, implement a targeted regression before changing vendor logic again. Existing autocomplete trace includes filename/path samples; review before sharing.
- Run real Node only when available: `node --test test_xterm_ime_backport.cjs test_smartterminal_keyboard.cjs test_smartterminal_path_ui.cjs test_smartterminal_broadcast.cjs test_smartterminal_reserved_prompt.cjs` from vscode_tasks_menu_go. No need to repeat the mock suite without code changes.

## Checkpoint 10 — user reports Mac space still missing, Linux OK; terminal reply contamination
Base: 131e6665a4ccb86470b75507e9ea7c7c32538612
- User observed two spaces required for one and repeated `2R1R0;276;0c11;rgb:...12;2$y` at zsh prompt. These match xterm cursor/device/color/mode replies. Source confirms server sends retained backlog indistinguishably from live output and xterm onData replies were forwarded as ordinary user input, including Broadcast. Exact incident not captured; replay and cross-terminal routing are confirmed defects.
- [x] Negotiate backlog marker for web clients (both shared/single-user handlers); legacy binary clients unchanged. Suppress non-user protocol replies while historical output is being parsed, preserve live source PTY replies and user keystrokes. No string-based escape filtering. Prior-run prefix also marked historical.
- [x] Synchronous vendor origin flag; route protocol before agent/autocomplete and mark excluded from Broadcast. Add focused regression source.
- [x] Run focused replay tests (4/4 in connector harness); real reconnect/TUI startup validation pending. An initial outstanding query inside backlog cannot be distinguished from old history; if a TUI waits on such a query it may need to refresh/reissue. No live query suppression intended.
- [ ] Mac Space real-event cause not yet established; implement a more robust opt-in native inline entry path or targeted correction based on traces. Linux must remain unchanged.

- Checkpoint 10 follow-up: initial extracted UI parse caught an extra closing brace after protocol routing helper; removed before runtime validation.

## Checkpoint 11 — macOS native Space ownership
Base: a78ea23d72509a49bb841e21c7390da6db240a30
- Linux reported working; macOS still loses the first Space. The previous patch only opened the gate at Space keydown. It did not handle input-before-keydown with a stale preceding printable keydown/keypress, or stale _keyPressHandled.
- [x] Route unmodified macOS Space outside active/sending composition through actual browser insertText; ordinary Space keypress no longer sends a second copy. Bypass stale flags only for an actual committed single Space. Modified Space and non-Mac unchanged. Never synthesize a missing character. Real IME can still consume a Space as candidate confirmation without delivering an insertText event; that case requires physical event evidence.
- [x] Add input-first, stale keypress, repeated Space, and 229 sequences to existing vendor tests.
- [x] Verify targeted regression suite and current browser asset syntax. Physical Mac test pending.

- Checkpoint 11 follow-up: full bundle parse caught comma-expression/block boundary in protocol-origin instrumentation; corrected and checked before commit. Also preserve screen-reader Space path and Shift+Space input-switch chord; added focused coverage.

## Checkpoint 12 — verification after Mac feedback
Tested code: b8fb052d2c46f4fdac87bbff0535b2882180320d
- PASS 17/17 focused cases: 13 vendor IME method tests and 4 terminal protocol/replay tests. Executed fetched source with connector JS harness (mock Node/DOM/PTY), not native Node or physical browser. Full vendor bundle and embedded appJS syntax PASS (appJS parsed in async wrapper to accommodate top-level await).
- Source commits: 1ea07c6 (protocol origin + replay markers), 33983cd (embedded UI helper boundary), a08bd1c (native Mac Space), b8fb052 (vendor parse + screen-reader and modifier guards). No changes to Linux text ownership or user-input Broadcast path.
- NOT_RUN Go build/websocket integration and real macOS. User already verified Linux worked before these changes. New fixes must be verified with actual Telex/VNI and reload/reconnect after a query-producing TUI. If Space is still missing, capture one `git pull` attempt with Autocomplete Trace and no Enter: distinguish missing browser `insertText` versus dropped onData versus PTY echo. If browser never commits a Space, do not inject guessed spaces; use existing native IME input while designing a verified direct fix. Test actual input and reply sequences independently.
- For regression: `node --test test_terminal_protocol_replay.cjs test_xterm_ime_backport.cjs` in vscode_tasks_menu_go. Do not repeat prior unchanged suites unnecessarily. Current status SOURCE_FIXES_COMMITTED, HARDWARE_VALIDATION_PENDING.
