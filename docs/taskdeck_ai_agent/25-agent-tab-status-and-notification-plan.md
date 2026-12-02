# HANDOFF 25 — Agent browser tab activity and future notifications

Date: 2026-12-02. Parent: 454e036f9e4cf8b2f748c855094efc088157f9f9.

## Scope 1–2 (source implemented, CI pending)
- Extend the existing authenticated GET /api/agent/conversations with activity=1, returning only conversation ID and presentation state. No provider traffic, no history/question text, no admission or state mutation. Uses the existing owner/project-scoped session store and run records. Archived conversations excluded; merge live runs and newest relevant terminal state without counting old runs separately. Distinguish running, queued, input, attention, waiting, failed, stopped, completed (turn finished, not verified whole-task success), idle.
- Page title uses small status symbols and per-state counts before the existing configured TaskDeck title. Preserve base title and edit suffix; show input with alternating exclamation/bell only when the page is hidden and reduced motion is not requested. Steady attention icon remains if background timers are throttled.
- Independent bounded polling (12 seconds with active/waiting work, 45 idle, 30 on error); immediate refresh on visibility return/task reload. No transcript downloads or provider tokens. Status unavailable uses '?' not falsely idle. Existing backend list reads validated session journals and run records, so measure cost with many large sessions; future optimize via revision-aware cached projection or SSE if necessary. Browser timers are best effort, not realtime guarantee.
- Regression tests: state projection, old-run isolation, pending owner question/permission vs auto patch, hidden pulse and focus, title suffix preservation. Existing core CI runs tests; no manual rerun. No notification delivery code added.

## Scope 3 — proposal ONLY; owner decision required
TaskDeck already has web/featuremods/notifications.js: desktop terminal task completion via Notification, per-workspace opt-in. Reuse it rather than creating a second permission prompt.

A. Recommended first phase: browser desktop notification while TaskDeck page is open. Add independent Agent event preferences (needs input, permission/approval, stopped/failed/blocked, turn/task completion). Use state transitions and stable event identity from authoritative journal, not model claims; suppress initial historical replay; dedup across tabs with BroadcastChannel/Web Locks or equivalent bounded event ledger. Notification click focuses existing tab and opens exact conversation after authorization. No question contents or secrets in OS banner by default. Opt-in via user gesture, HTTPS/secure context; denied/unsupported fallback to title. Browser timers may delay background detection. Test Firefox Linux, Chromium, Safari/macOS; mobile may need service worker notification API.

B. Optional server SSE: authenticated workspace-owner filtered transition stream with replay cursor, bounded buffers and reconnect backoff. Reduces polling of heavy journals and improves background tab latency. SSE alone cannot deliver when page/browser is closed.

C. Optional Web Push + Service Worker: secure origin, VAPID keys, per-device subscriptions, revocation and durable dedup. Can receive when page closed (subject to browser/OS policies); infrastructure and private deployment cost higher. No unauthenticated deep link or transcript content in push payload.

D. Optional external webhook (Mattermost/Telegram) or local desktop native notifier: only opt-in, allowlisted destination, minimal metadata, bounded retry and no provider secrets. Useful for remote servers or closed browser but separate trust boundary and delivery configuration.

Acceptance: one event per actual transition; no notifications from auto-continuation gaps, no unsupported success claim, no duplicate on reload or multiple tabs, no owner leakage. Keep title indicator independent. Do not implement A–D until user chooses.
References: https://developer.mozilla.org/en-US/docs/Web/API/Notifications_API ; https://developer.mozilla.org/en-US/docs/Web/API/Page_Visibility_API ; https://developer.mozilla.org/en-US/docs/Web/API/Push_API .

## Integration follow-up
- Parent 79b22825fb24b59471cf01060d69208a34168eb3. Coalesced local busy-state changes into an immediate activity refresh hint (250 ms); the authoritative read-only poll still owns state. Added no extra provider request. Corrected the previous questionnaire egress size gate after CI 46810850328 exposed 409 tool feedback too large. Canonically validated completed ask_user results now use MaxAskUserResultBytes; all other receipts retain their existing limit. The existing full lifecycle long-answer regression exercises the correction. New CI pending.
