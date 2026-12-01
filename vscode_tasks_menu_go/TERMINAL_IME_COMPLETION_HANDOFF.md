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
