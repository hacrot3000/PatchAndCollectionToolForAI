# Terminal IME / completion correctness handoff

Scope: TaskDeck web terminal, Vietnamese Telex (especially macOS), PTY latency and autocomplete. Preserve native xterm input, SSH, Broadcast, reserved agents and interactive programs. Do not guess or synthesize missing spaces.

## Checklist
- [x] A1 inspect current input/echo/suggestion flow, xterm vendor 6.0.0.
- [x] A2 invalidate stale candidates synchronously before forwarding input; gate on rendered echo; keep synthetic acceptance pending until expected echo.
- [x] B1 observe composition start/end and legacy IME key 229 without consuming IME keys.
- [x] B2 focused regression cases for stale echo and IME key ownership (source added).
- [ ] A3 run existing keyboard/path/Broadcast regression suite; refine unknown control/edit handling and Unicode cell offsets.
- [ ] C1 native browser text entry fallback (explicit insert, no implicit execution).
- [ ] D1 inspect upstream xterm IME fix and decide on reviewed vendoring/backport.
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
- [ ] A3b execute focused tests; container cannot resolve github.com, connector-based source testing next.
- [ ] E1 macOS physical IME validation.
Next: run focused regressions, update handoff with actual outcomes. Existing IME timer is not a substitute for platform evidence. Unknown edits use changed-render recovery, not a server-side acknowledgement.

## Checkpoint 3
Base: 6321de89dbc7153ddcd5700803f5ac48e8e862fb
- [x] Previous checkpoint focused keyboard/path tests: 45/45 passed using fetched repository source in a JavaScript harness with mocked Node/DOM interfaces. This is not real Node CI or browser/macOS validation.
- [x] A3c queue a fast Tab only for the previously visible candidate, exact expected echoed line, same socket and fresh ranking; cancel on further typing, composition or tab switch. Reject ambiguous overlapping control echoes rather than speculate.
- [x] C2 add native input tests for composition, exact single send, newline rejection and stale socket.
- [ ] Run checkpoint 3 focused regressions and record evidence.
- [ ] Real browser/macOS validation remains open; upstream xterm direct-input defect is not claimed fixed.

## Checkpoint 4
Base: 4f855fc22f542c04150d5ac8b66826989516475c
- [x] Checkpoint 3: focused mock keyboard/path tests 49/49 passed (connector JS harness, not Node CI).
- [x] A3d fallback Bash without OSC: restore autocomplete on a rendered empty prompt after Enter/Ctrl+C; bound deferred Tab intent to 3 seconds, while never timing out the underlying echo guard into an unsafe acceptance.
- [ ] Execute updated tests, record evidence.
- [ ] E1 real macOS browser/IME and SSH integration. No speculative vendor modification.
