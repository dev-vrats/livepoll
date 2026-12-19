# LivePoll

LivePoll is a real-time polling app I built for the HCL GUVI internship-hiring assignment. The flow is intentionally simple: create a poll, share the link (or QR code), let anyone vote without logging in, and watch the results update live without refreshing the page.

- **Live App URL:** https://livepoll-topaz.vercel.app
- **Live API URL:** https://livepoll-api-2w9m.onrender.com

---

## Architecture

```mermaid
flowchart LR
    U[Voter / Creator Browser] -->|HTTPS REST| F[React + Vite Frontend]
    F -->|Authorization: Bearer JWT| API[Go + Gin API]
    F -->|EventSource SSE| API
    API -->|Users, Polls, Votes + Unique Index| M[(MongoDB)]
    API -->|Counts Hash, Rebuild Lock, Rate Limit| R[(Redis)]
    API -->|PUBLISH poll:id:updates| R
    R -->|One shared SUBSCRIBE per poll| H[In-process SSE Hub]
    H -->|Fan-out updates| U
```

## Tech Stack

- **Frontend:** React 19, Vite, Tailwind CSS v4, React Router, `qrcode.react`, self-hosted fonts (`@fontsource/instrument-sans` and `@fontsource/newsreader`), Vitest + Testing Library
- **Backend:** Go (`1.26`), Gin, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, `go.mongodb.org/mongo-driver` v1, `github.com/redis/go-redis/v9`, `github.com/joho/godotenv`, structured logging via `log/slog`
- **Data & Realtime:** MongoDB (durable source of truth), Redis (live vote counts, rebuild lock, fixed-window rate limits, pub/sub)
- **Transport:** Server-Sent Events (SSE) with a shared per-poll Redis subscription hub
- **CI / Containers:** Multi-stage Dockerfiles, `docker-compose.yml`, GitHub Actions (`go vet`, `go test`, `npm ci`, `npm run lint`, `npm test`, `npm run build`)

---

## Local Setup

### Option 1: Without Docker (recommended if you use Atlas + Upstash)

**Prerequisites:** Go `1.26+`, Node `20+`, and a running MongoDB + Redis (local or free cloud Atlas/Upstash).

1. **Start the backend:**
   ```bash
   cd backend
   cp .env.example .env
   # Fill in MONGO_URI, REDIS_URL (use rediss:// for TLS), JWT_SECRET, and VOTER_SECRET.
   # Generate secrets with: openssl rand -hex 32
   go mod tidy
   go run ./cmd/server
   ```
   Verify: `curl http://localhost:8080/healthz`

2. **Start the frontend (new terminal):**
   ```bash
   cd frontend
   cp .env.example .env
   npm install
   npm run dev
   ```
   Open `http://localhost:5173`.

### Option 2: With Docker Compose

Starts MongoDB, Redis, the Go backend, and the Nginx-served React frontend with one command:

```bash
docker compose up --build
```

- Frontend: `http://localhost:5173`
- Backend: `http://localhost:8080`
- Health check: `http://localhost:8080/healthz`

Stop with `docker compose down` (add `-v` to wipe the Mongo and Redis volumes).

---

## Environment Variables

### Backend (`backend/.env.example`)

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `APP_ENV` | No | `development` | `production` enables Gin release mode and `SameSite=None; Secure` cookies. |
| `PORT` | No | `8080` | Port the HTTP server listens on. |
| `MONGO_URI` | Yes | — | MongoDB connection string (local URI or Atlas `mongodb+srv://...`). |
| `MONGO_DB` | No | `livepoll` | Database name for `users`, `polls`, and `votes`. |
| `REDIS_URL` | Yes | — | Redis connection string (`redis://...` locally, `rediss://...` TLS in prod). |
| `FRONTEND_ORIGIN` | No | `http://localhost:5173` | Exact allowed CORS origin (no trailing slash). |
| `TRUSTED_PROXIES` | No | empty | Comma-separated proxy IPs/CIDRs so `c.ClientIP()` reads the real client IP behind Render/Railway/Fly. |
| `JWT_SECRET` | Yes | — | Secret for signing 24h HS256 JWTs (minimum 16 chars; use 32+ random bytes). |
| `VOTER_SECRET` | Yes | — | Separate secret for signing voter cookies and computing HMAC `voterKey`. |

### Frontend (`frontend/.env.example`)

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `VITE_API_URL` | No | `http://localhost:8080` | Base URL of the Go API (baked into the Vite build). |

---

## API Reference

All errors follow one shape:

```json
{
  "error": {
    "code": "validation_error",
    "message": "Please fix the validation errors.",
    "fields": { "fieldName": "reason" }
  }
}
```

| Method | Path | Auth | Notes |
| --- | --- | --- | --- |
| `POST` | `/api/auth/signup` | No | Creates user, hashes password with bcrypt, returns 24h JWT. Rate-limited (30/min/IP). |
| `POST` | `/api/auth/login` | No | Verifies bcrypt password, returns 24h JWT. Rate-limited (30/min/IP). |
| `GET` | `/api/me` | Bearer JWT | Returns current authenticated user. |
| `POST` | `/api/polls` | Bearer JWT | Validates title, 2–10 unique options, optional future `closesAt`. |
| `GET` | `/api/polls/mine` | Bearer JWT | Lists polls owned by the signed-in user with live counts from Redis. |
| `GET` | `/api/polls/:id` | No | Returns poll + live Redis counts and sets signed `HttpOnly` voter cookie on first visit. |
| `POST` | `/api/polls/:id/vote` | No | Records anonymous vote, returns `409 already_voted` or `409 poll_closed`. Rate-limited (30/min/IP). |
| `POST` | `/api/polls/:id/close` | Bearer JWT (owner) | Marks poll closed and publishes update to SSE listeners. |
| `DELETE` | `/api/polls/:id` | Bearer JWT (owner) | Deletes poll, its votes in MongoDB, and its Redis keys. |
| `GET` | `/api/polls/:id/stream` | No (SSE) | Sends initial results, pushes Redis pub/sub updates, sends `: ping` every 15s. |
| `GET` | `/healthz` | No | Pings MongoDB and Redis; returns `200` or `503`. |

---

## Vote Flow, Redis Counts & SSE Hub

I split storage responsibilities deliberately:

- **MongoDB** is the durable record. It holds `users` (unique `email`), `polls` (index on `ownerId, createdAt`), and `votes` (unique compound index on `pollId, voterKey`). Even if Redis restarts or gets evicted, a vote is never lost and double voting is still impossible.
- **Redis** drives live reads, rate limiting, and pub/sub fan-out. Live counts sit in the hash `poll:{id}:counts` where every option (including zero-vote options) is stored as a field.

**What happens on every vote:**
1. Validate ObjectID, option membership, and that the poll is still open (`409 poll_closed` if closed).
2. Insert the vote document in MongoDB. The unique `(pollId, voterKey)` index rejects duplicates with `409 already_voted`.
3. If `poll:{id}:counts` exists in Redis, run `HINCRBY poll:{id}:counts <optionId> 1`. If the hash is missing (restart/eviction), rebuild it from a MongoDB aggregation pipeline guarded by a 5-second `SET NX` lock (`poll:{id}:counts:lock`) so concurrent requests do not trigger a rebuild stampede. If Redis fails *after* the Mongo insert, the stale key is deleted so the next read rebuilds cleanly and the response falls back to MongoDB aggregation rather than falsely failing a recorded vote.
4. `PUBLISH` the updated poll JSON to `poll:{id}:updates`.

**Why a shared in-process SSE hub?**
Opening a dedicated Redis `SUBSCRIBE` per browser tab wastes connections on free-tier Redis. Instead, `internal/services/hub.go` opens **one Redis subscription per active poll**, fans payloads out to buffered client channels, confirms the subscription with `ReceiveTimeout` before sending the initial snapshot (avoiding missed updates during connect), closes the Redis subscription as soon as the last listener leaves, and cancels all open streams on shutdown *before* `http.Server.Shutdown` so graceful shutdown is never blocked.

---

## Security Notes

- **Backend validation first:** Title length (3–200), 2–10 options, option length (1–120), case-insensitive duplicate options, optional future RFC3339 `closesAt`, 24-hex ObjectIDs, strict email format, and password strength (8+ chars, ≤72 bytes for bcrypt, letter + number) are checked before hitting the database.
- **Passwords & JWT:** Passwords are stored as bcrypt hashes (`json:"-"`). JWTs expire after 24h and the parser explicitly enforces HMAC signing methods to prevent algorithm-confusion attacks.
- **Rate limiting:** Fixed-window Redis counter (`INCR` + `EXPIRE`) limits signup, login, and vote endpoints to 30 requests/minute per IP (`429 rate_limited`). If Redis is briefly unavailable, the limiter logs the error and fails open so real users are not locked out.
- **Anonymous voter identity & third-party cookie caveat:** On first visit, the API sets a signed `HttpOnly` cookie (`lp_voter`) with `SameSite=None; Secure` in production and `Lax` locally, then computes `voterKey = HMAC(secret, cookieId + hashedIP)`. Because the frontend and API sit on different origins in production, browsers or privacy extensions that block third-party cookies may cause a fresh cookie ID to be issued on repeat requests—weakening cookie-based duplicate detection. The **unique compound index on `(pollId, voterKey)` in MongoDB is the real durability guarantee** against duplicate votes when the same identity hits the API (including concurrent double-clicks).
- **Proxy IP handling:** `TRUSTED_PROXIES` lets Gin read the real client IP behind your host's reverse proxy instead of trusting spoofed `X-Forwarded-For` headers.
- **CORS:** Restricted to the single exact `FRONTEND_ORIGIN` with credentials enabled (no wildcard `*`).

---

## Production Deployment

1. **MongoDB Atlas (Free M0):** Create a cluster, add a database user, allow network access (`0.0.0.0/0` for Render or specific egress IPs if available), and copy the `mongodb+srv://...` URI.
2. **Upstash Redis (Free) or Redis Cloud:** Create a database in the same region as MongoDB/Render and copy the TLS URL starting with `rediss://`.
3. **Backend on Render (`render.yaml`):**
   - Connect this GitHub repo as a Blueprint (or create a Docker web service rooted at `backend/`).
   - Set `MONGO_URI`, `REDIS_URL`, `FRONTEND_ORIGIN` (your Vercel URL, no trailing slash), and `TRUSTED_PROXIES`. `JWT_SECRET` and `VOTER_SECRET` are auto-generated by `render.yaml`.
   - Health check path is `/healthz`.
4. **Frontend on Vercel (`frontend/vercel.json`):**
   - Import the repo with Root Directory set to `frontend`.
   - Set environment variable `VITE_API_URL` to your Render API URL (no trailing slash).
   - `vercel.json` adds the SPA rewrite so direct visits to `/polls/:id` or `/dashboard` serve `index.html`.
5. **Update CORS:** Make sure Render's `FRONTEND_ORIGIN` matches the exact deployed Vercel URL and redeploy if changed.

### Free-tier Cold Starts & SSE Behind a Proxy

- **Cold starts:** Render's free tier spins down idle services after inactivity. The first request after sleep can take 30–60 seconds, so hit `/healthz` before starting a live demo.
- **Buffering:** Reverse proxies (like Nginx or Render's edge) can buffer streaming responses and break realtime updates. The SSE handler sets `X-Accel-Buffering: no`, `Cache-Control: no-cache`, and calls `Flush()` after every write.
- **Idle timeouts & 15s heartbeat:** Hosting proxies drop HTTP connections that stay silent for 30–60+ seconds. Sending `: ping\n\n` every 15 seconds keeps the connection alive and lets the browser's `EventSource` stay in the `Live` state (or auto-reconnect and switch to `Reconnecting` if the proxy cycles the connection).

### Live Smoke-Test Checklist

- [ ] `GET <API_URL>/healthz` returns `200` with `mongo: "ok"` and `redis: "ok"`.
- [ ] Signup, log out, log back in, and refresh `/dashboard` (session persists via `/api/me`).
- [ ] Create a poll with 3 options and open `/polls/:id` directly in a new tab (verifies Vercel SPA fallback).
- [ ] Open the same poll link in **two different browsers** (or one normal + one incognito window) and confirm both show `Live`.
- [ ] Vote in Browser A → Browser B updates immediately with no refresh, percentage and total votes animate smoothly.
- [ ] Try voting again in Browser A (or reload and submit) → UI shows `"You've already voted on this poll."` (`409 already_voted`).
- [ ] Open the QR code modal and copy-link button on mobile width (~360px).
- [ ] Close the poll from Dashboard → both open poll pages switch to `Closed` live.
- [ ] Delete the test poll and confirm revisiting its URL shows `"Poll unavailable"`.

---

## Tradeoffs & What I Would Improve Next

- **Tradeoffs I made:**
  - I stored JWTs in `localStorage` to keep cross-origin auth simple between Vercel and Render while reserving `HttpOnly` cookies for anonymous voter identity. Moving creator auth to `HttpOnly` cookies with CSRF protection would harden XSS resistance.
  - The rate limiter fails open when Redis errors briefly, preferring availability for voters over strict blocking during a short outage.
  - `GET /api/polls/mine` fetches counts per poll; for creators with hundreds of polls I would batch counts with a Redis pipeline.
- **With more time I would add:**
  - Redis Lua script for atomic check-exists + `HINCRBY` on the hot vote path to eliminate any tiny window between checking existence and incrementing.
  - Multi-instance horizontal scaling note/load test (Redis pub/sub already lets multiple Go instances stay in sync out of the box).
  - End-to-end Playwright test covering create → two tabs vote → live update → close → delete.
  - Poll edit/reopen flow and CSV export of final results.
