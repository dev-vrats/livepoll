# LivePoll — 3 to 5 Minute Video Outline

Use this as a speaking checklist while recording. Fill in every `[BLANK]` with your own real experience before recording.

---

## 0:00 – 0:30 · Intro
- Introduce yourself and say what LivePoll does in one line:
  *"Create a poll, share the link or QR code, audience votes anonymously, and results update live without refreshing."*
- Briefly name the stack: React + Vite + Tailwind, Go + Gin, MongoDB, Redis, Server-Sent Events (SSE).

## 0:30 – 2:00 · Live Demo
1. **Signup / Login** → land on Dashboard (show empty or existing poll list).
2. **Create a poll** → trigger one validation error briefly (e.g., duplicate option), then fix it and create a 3-option poll.
3. **Share** → click **Copy link** and open the **QR code** modal.
4. **Vote & live update** → place two browser windows side by side (normal + incognito). Cast a vote in window 1 and point out window 2 updating live with the animated result bar and `Live` indicator.
5. **Duplicate vote & close** → try voting again from the same cookie/session to show `409 already_voted` (`"You've already voted on this poll."`), then close the poll from the Dashboard and show it turning closed in real time.

## 2:00 – 3:45 · Main Technical Challenges
Cover the three core engineering problems clearly (keep it honest — fill in what *you* actually noticed or struggled with):

1. **Realtime fan-out (`internal/services/hub.go` & `handlers/vote.go`):**
   - Explain why I used one shared Redis pub/sub subscription per active poll instead of one subscription per browser tab.
   - Mention confirming the Redis subscription before sending the initial snapshot, the 15-second heartbeat (`: ping`), `X-Accel-Buffering: no`, and shutting down the hub before `http.Server.Shutdown`.
   - My real takeaway/snag while testing: `[FILL IN: e.g., what you saw when running two curl -N streams or deploying behind Render]`

2. **Duplicate-vote prevention (`services/voter_identity.go` & `repository/vote_repo.go`):**
   - Explain the signed `HttpOnly` cookie (`SameSite=None; Secure` in prod, `Lax` locally) and `voterKey = HMAC(secret, cookieId + hashedIP)`.
   - Explain why MongoDB's unique compound index on `(pollId, voterKey)` is the real guarantee—even if third-party cookies are blocked or Redis goes down.
   - My real takeaway/snag: `[FILL IN: e.g., testing cookies across localhost vs prod, or repeat vote 409]`

3. **Redis & MongoDB consistency (`services/poll_service.go` & `services/vote_service.go`):**
   - Walk through the 3-step vote write: (1) Mongo insert, (2) Redis `HINCRBY` (or rebuild on miss behind a `SET NX` lock, keeping zero-vote options), (3) Redis `PUBLISH`.
   - Explain what happens if Redis fails *after* the Mongo insert (vote still succeeds, stale key deleted so next read rebuilds from Mongo aggregation).
   - My real takeaway/snag: `[FILL IN: any real Redis/Mongo issue you hit or verified]`

## 3:45 – 4:30 · How I Used AI Tools
- Be straightforward and specific:
  - What I asked AI to help with: `[FILL IN: e.g., scaffolding the 7 phases, reviewing edge cases, writing tests/Docker/CI]`
  - What I reviewed, changed, or verified myself: `[FILL IN: e.g., setting up MongoDB Atlas & Upstash TLS rediss:// URL, running the live server and checking /healthz, testing two browser windows]`
  - One thing I caught or decided on my own: `[FILL IN YOUR OWN REAL EXAMPLE]`

## 4:30 – 4:50 · Wrap-up
- Mention one or two things you would improve next (for example: Lua script for atomic Redis increment, Playwright E2E test, or HttpOnly cookie auth).
- Share the public GitHub repo link and live app URL.
