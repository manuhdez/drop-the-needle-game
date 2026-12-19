# Drop the Needle — Technical Documentation

Drop the Needle is a real-time multiplayer music timeline game inspired by Hitster. Players
take turns listening to short 10-second snippets of Spotify tracks and placing each song into
their own timeline in release-year order; the first player to reach the target card count
wins.

This file covers the technical architecture, Spotify integration, API, setup, deployment,
and constraints. Game mechanics, rules, screens, and progression live in
[instructions.md](./instructions.md). The detailed Spotify integration design and security
checklist live in [docs/spotify-integration.md](./docs/spotify-integration.md).

> Status: implemented. The backend serves the game over REST polling and integrates the
> Spotify Web API for OAuth, playlist inspection, and playback. The frontend uses the Spotify
> Web Playback SDK on the host device. `VITE_USE_MOCK=true` remains available as an
> explicitly demo-only in-browser mode without Spotify.

## Contents

- [Architecture](#architecture)
- [Repository layout](#repository-layout)
- [Spotify setup (manual prerequisites)](#spotify-setup-manual-prerequisites)
- [Configuration and environment variables](#configuration-and-environment-variables)
- [Running locally](#running-locally)
- [API endpoints](#api-endpoints)
- [Playback protocol and listen segments](#playback-protocol-and-listen-segments)
- [Domain model](#domain-model)
- [Security and error handling](#security-and-error-handling)
- [Deployment](#deployment)
- [Testing](#testing)
- [Requirements](#requirements)
- [Constraints & known limitations](#constraints--known-limitations)
- [Out of scope for v1](#out-of-scope-for-v1)

## Architecture

```
Host browser (React + Vite + TS) ── REST /api (polling) ──▶ backend (Go + Echo)
        │                                                     ├── game engine (in-memory rooms)
        ├── Spotify Web Playback SDK (host only)              ├── Spotify service (OAuth/PKCE,
        │       ▲ short-lived host playback token             │   token store, Web API proxy)
        │       │                                             └── Spotify Web API client
        └── host-only play/pause proxied via backend ─────────▶ api.spotify.com / accounts.spotify.com
Guest browsers (no Spotify account) ── REST /api (polling) ──▶ backend
```

- **Server-authoritative game state**: rooms live in memory behind a mutex. The deck of
  playable tracks never leaves the server, and unrevealed track metadata is never sent to
  guests. Turn timers, listen windows, segment selection, and placement validation all run
  server-side.
- **REST polling**: the existing React Query architecture is preserved. `useRoom` polls
  faster during `listen`/`place` (500 ms) and more slowly in lobby/reveal (1–1.5 s).
  Mutations return the updated `RoomSnapshot` so the UI reacts immediately.
- **Host authentication**: hosts connect through Spotify Authorization Code + PKCE. The
  backend stores access/refresh tokens and sets an opaque `HttpOnly` session cookie
  (`dtn_spotify_sid`). Host-only actions and playback endpoints verify that cookie and that
  the Spotify user matches the room's host binding.
- **Guest identity**: guests remain anonymous. They join with a room code and nickname and
  keep using `playerId` for their own gameplay actions; host-only data and actions cannot be
  unlocked by `viewerId`/`playerId` spoofing.
- **Host-only playback data**: `RoomSnapshot.turn.hostPlayback` is populated only for a
  verified host. It carries the current track URI, selected segment position/duration, and
  listen timestamps. Guests never receive URIs, segments, or unrevealed metadata.
- **Host-only audio**: only the host browser initializes the Spotify Web Playback SDK.
  `SpotifyPlayerProvider` is mounted at the app root so route changes and layout switches do
  not interrupt audio. `HostPlaybackBridge` drives playback and stops audio on placement,
  timeout, forfeit, reveal, phase change, or unmount.
- **Mock/demo mode**: `VITE_USE_MOCK=true` runs an in-browser mock server with fixture
  tracks (26 tracks with `durationMs`). It has no Spotify OAuth, playlist inspection, or
  audio playback; the UI surfaces that clearly.

### Track and starting-card rules

- Playlists are fetched with `GET /v1/playlists/{id}` and
  `GET /v1/playlists/{id}/items` (current `items[].item` response shape), paginated with a
  bounded number of offset pages.
- Playable tracks require: a real track (not local/podcast), `spotify:track:` URI, title,
  at least one artist, a parseable album `release_date`, duration ≥ 10 s, and a
  non-compilation album (`album_type != "compilation"`). Compilations are excluded by
  default to reduce reissue-year errors; if this drops a playlist below 20 playable tracks
  the playlist is rejected with `playlist_too_small`.
- Room creation snapshots the normalized playlist server-side (name, canonical URL, cover
  image, playable count, full track list). There is no hard-coded track fallback; Spotify
  or playlist failures return the mapped error instead.
- Starting cards contain **only a release year** sampled from the snapshot's playable
  years, preferring distinct years when available. Starting cards are not drawn from the
  deck: all playable tracks are shuffled into the server-side deck.
- `PlayAgain` reshuffles the same room snapshot without re-fetching Spotify.

## Repository layout

```
backend/
  cmd/server/main.go          entrypoint, env wiring, request logging, graceful shutdown
  internal/game/              game state machine, listen segments, placement, deck, timers
    engine.go                 rooms, turns, playback state, stop hooks
    playlists.go              playlist URL validation + runtime default playlist copy
    types.go                  Track/Turn/Snapshot/host playback types
  internal/http/              Echo routes, host-cookie checks, error mapping, rate limiting
    server.go                 REST handlers and snapshot redaction wiring
    ratelimit.go              per-IP fixed-window rate limits
  internal/spotify/           OAuth/PKCE, token store, playlist client/filtering, playback API
  .env.example                backend configuration template
frontend/
  src/pages/                  HostSetupPage, LobbyPage, RoomPage and game phase pages
  src/components/             HostPlaybackBridge, HostControls, MysteryPlayer, Timeline, UI
  src/spotify/                SpotifyPlayerProvider (Web Playback SDK lifecycle)
  src/lib/                    api.ts, queries.ts (React Query), session.ts, mockServer.ts, mockData.ts
  src/types/                  game types and Spotify SDK typings
  src/i18n/locales/{en,es}/   English and Spanish strings
docs/spotify-integration.md   Spotify implementation guide, checklist, and test plan
instructions.md               game rules and screens
```

## Spotify setup (manual prerequisites)

1. Create a Spotify app at <https://developer.spotify.com/dashboard>.
2. Register these redirect URIs **character-for-character** in the Developer Dashboard:
   - Local dev with the Vite proxy:
     `http://localhost:5173/api/auth/spotify/callback`
   - Production: `https://<your-domain>/api/auth/spotify/callback`
3. Request these scopes:
   - `streaming`
   - `user-read-private` (profile access; Spotify omits `product` from `/me` for Development Mode apps since February 2026)
   - `user-read-playback-state`
   - `user-modify-playback-state`
4. While the app is in Spotify Development Mode, add the host's Spotify account to the
   allowlist.
5. Use a **Spotify Premium** host account and a public test playlist with at least 20
   playable tracks. Prefer regular album tracks rather than compilations.
6. Use a host browser that runs the Spotify Web Playback SDK (latest desktop Chrome, Edge,
   or Safari, or Safari/Brave on iOS). Keep the host tab open and audible to all players.
   On mobile browsers, tap the page or the "Enable audio" button once so autoplay is
   unlocked (`activateElement()`); if a browser truly cannot play, the SDK error is shown.

## Configuration and environment variables

### Backend

Copy `backend/.env.example` to `backend/.env` and fill in the values. On startup the
backend automatically loads `.env` from the current working directory (so `backend/.env`
when run from `backend/`) or `backend/.env` when launched from the repository root.
Existing non-empty process environment variables take precedence over the file.

```env
PORT=8080
SPOTIFY_CLIENT_ID=
SPOTIFY_CLIENT_SECRET=
SPOTIFY_REDIRECT_URI=http://localhost:5173/api/auth/spotify/callback
WEB_ORIGIN=http://localhost:5173
COOKIE_SECURE=false
# Optional override; defaults to the configured house playlist
DEFAULT_PLAYLIST_URL=https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=32c6d160e7274043
# Optional: override for tests / fake Spotify servers
SPOTIFY_ACCOUNTS_BASE_URL=https://accounts.spotify.com
SPOTIFY_API_BASE_URL=https://api.spotify.com/v1
```

Rules:

- `SPOTIFY_REDIRECT_URI` must match the Developer Dashboard exactly.
- In production set `COOKIE_SECURE=true` and use HTTPS for both `SPOTIFY_REDIRECT_URI`
  and `WEB_ORIGIN`. With `COOKIE_SECURE=true`, cookies are issued with `SameSite=None;
  Secure` so a frontend hosted on a different origin can send them; local HTTP
  development keeps `SameSite=Lax`.
- Never put `SPOTIFY_CLIENT_SECRET` or tokens in frontend `VITE_*` variables.
- For split deployments (for example Vercel frontend + Render backend), prefer proxying
  `/api` on the frontend origin (see Deployment) and setting `VITE_API_BASE_URL=/api`, so
  the session cookie is first-party. Avoiding the proxy and pointing
  `VITE_API_BASE_URL` at the absolute backend URL only works where third-party cookies
  are allowed; iOS Safari (ITP) and Brave block them, making login appear to do nothing.
  When calling the backend directly, also set `WEB_ORIGIN` to the exact frontend origin
  (no trailing slash); the backend enables credentialed CORS and an `Origin` check on
  mutating requests for that origin only.
- If the frontend and API share an origin (Vite `/api` proxy or reverse proxy), no CORS
  setup is needed beyond keeping `WEB_ORIGIN` correct.
- The server logs a clear warning at startup when `SPOTIFY_CLIENT_ID` or
  `SPOTIFY_CLIENT_SECRET` is missing; OAuth login, playlist inspection, and room creation
  then return `spotify_unavailable`.

### Frontend

Copy `frontend/.env.example` to `.env` / `.env.local` as needed. No Spotify secrets are
needed in the frontend.

```env
VITE_API_BASE_URL=/api
VITE_BASE_PATH=/
VITE_DEFAULT_LANGUAGE=es
VITE_CHALLENGE_MODE_ENABLED=false
VITE_TOKEN_SHOP_ENABLED=false
VITE_USE_MOCK=false
VITE_DEFAULT_PLAYLIST_URL=https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=32c6d160e7274043
DEV_PROXY_TARGET=http://localhost:8080
DEV_SERVER_PORT=5173
```

`VITE_DEFAULT_PLAYLIST_URL` pre-fills the host setup screen; the backend independently
validates whatever playlist URL the host submits and can expose a default through
`DEFAULT_PLAYLIST_URL`.

## Running locally

Backend:

```bash
cd backend
export SPOTIFY_CLIENT_ID=...
export SPOTIFY_CLIENT_SECRET=...
go run ./cmd/server
```

Frontend:

```bash
cd frontend
npm install
npm run dev
```

Open the Vite origin (default `http://localhost:5173`), host a room, connect Spotify via
OAuth, inspect a public playlist, and create the room. Guests can join from other browsers
without Spotify accounts.

Docker Compose:

```bash
docker compose up --build -d
```

`docker-compose.yml` passes through the Spotify env vars, `DEFAULT_PLAYLIST_URL`, and
`COOKIE_SECURE`; set secrets in your shell or an ignored `.env` file at the repository root.

## API endpoints

All API routes are under `/api`. Host-only routes require the `dtn_spotify_sid` HttpOnly
cookie and verify that the authenticated Spotify user matches the room host.

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| GET | `/health` | none | Health check |
| GET | `/playlists/defaults` | none | Default playlist metadata from `DEFAULT_PLAYLIST_URL` |
| GET | `/auth/spotify/login?returnTo=/host` | none | Generate state/PKCE, set state cookie, redirect to Spotify |
| GET | `/auth/spotify/callback` | state cookie | Validate state, exchange code, read `/v1/me`, set session cookie, redirect to `WEB_ORIGIN + returnTo?spotify=connected` or `?spotifyError=<code>` |
| GET | `/auth/spotify/status` | cookie optional | `{ connected, displayName, product, premium, scopesOk }`; `premium` is `null` when Spotify omits `product`; 200 with `connected:false` if absent |
| POST | `/auth/spotify/disconnect` | cookie | Delete server session and clear cookie |
| GET | `/auth/spotify/playback-token` | host cookie (rejected only if explicitly non-Premium) | Short-lived `{ accessToken, expiresAt }` used only by the host SDK in memory |
| POST | `/spotify/playlists/inspect` | none | Body `{ url }`; returns playlist metadata/count (no track URIs) |
| POST | `/rooms` | host cookie (rejected only if explicitly non-Premium) | Validate playlist, snapshot tracks server-side, create room |
| POST | `/rooms/:code/join` | none | Join room with `{ nickname }` |
| GET | `/rooms/:code?viewerId=...` | optional | Full sanitized room snapshot; `hostPlayback` only for verified host |
| POST | `/rooms/:code/start` | host cookie | Start game and deal starting cards |
| POST | `/rooms/:code/ready` | player | Ready/lobby transition |
| POST | `/rooms/:code/move-to-place` | active player | Leave listen and enter placement |
| POST | `/rooms/:code/placement` | active player | Submit gap placement; finalizes reveal |
| POST | `/rooms/:code/advance-from-reveal` | host cookie | Skip/auto-advance reveal |
| POST | `/rooms/:code/next-turn` | host cookie | Advance to next turn |
| POST | `/rooms/:code/skip` | player | Token shop/skip feature flag action |
| POST | `/rooms/:code/buy` | player | Token shop/buy action |
| POST | `/rooms/:code/play-again` | host cookie | Reshuffle same playlist snapshot and restart |
| POST | `/rooms/:code/back-to-lobby` | host cookie | Reset to lobby |
| POST | `/rooms/:code/leave` | player | Leave room |
| POST | `/rooms/:code/playback/device` | host cookie | Register/clear host SDK `deviceId` |
| POST | `/rooms/:code/playback/play` | host cookie | Proxy `PUT /v1/me/player/play` for the server-selected segment |
| POST | `/rooms/:code/playback/pause` | host cookie | Proxy `PUT /v1/me/player/pause` for the registered device |
| POST | `/rooms/:code/playback-started` | host cookie | Confirm audio started; opens listen window and placement timer |
| POST | `/rooms/:code/playback-failed` | host cookie | Void the current turn unseen and start the next one |
| POST | `/rooms/:code/next-listen` | host cookie | Start listen 2 or 3 with a fresh random 10-second segment |

Rate limits (per IP, fixed window, `429` with `Retry-After` and `rate_limited`):
OAuth login/callback, playlist inspection, and room creation.

Error status mapping: `spotify_auth_required` → 401, `spotify_not_premium` /
`host_only` / `playlist_private` → 403, `playlist_not_found` / room/player not found → 404,
`invalid_playlist` / `playlist_too_small` / invalid state → 400, `rate_limited` /
`spotify_rate_limited` → 429 (honoring `Retry-After`), `spotify_unavailable` /
`playback_failed` → 502.

## Playback protocol and listen segments

1. `startTurn` selects the next deck track and Listen 1 segment
   `{ StartMs: 0, DurationMs: min(10000, track.DurationMs) }`, sets `ListenStatus="pending"`,
   `ListenEndsAt=0`, `TimerDeadline=nil`, and leaves phase `listen`. The placement timer does
   not start yet.
2. A verified host snapshot includes `turn.hostPlayback` with `turnId`, `listenIndex`,
   `trackUri`, `positionMs`, `durationMs`, `listenStatus`, `listenEndsAt`, and snapshot
   `serverNow`. Guests never receive it.
3. The host frontend (`HostPlaybackBridge`) reacts once per `turnId:listenIndex`, registers
   the SDK device, and calls `POST /playback/play`.
4. The backend verifies the host cookie, room host binding, turn/listen identity, and
   registered device, then calls Spotify's play endpoint with the server-selected URI and
   position. The client cannot choose the URI or seek position.
5. The host confirms `POST /playback-started`; the server marks `playing`, sets
   `ListenStartedAt` / `ListenEndsAt = now + segment.DurationMs`, and on listen 1 in timed
   mode opens `TimerDeadline = now + placementTimerSec*1000`.
6. `tick` marks the listen `ended` when `ListenEndsAt` passes. The host can request listens
   2 and 3 via `POST /next-listen` only when the current listen has ended, fewer than 3
   listens have been used, and (in timed mode) at least 10 seconds remain on the placement
   timer. The server picks each random segment (non-overlapping when possible, distinct
   starts otherwise, never repeating a previous segment) and returns a fresh
   `hostPlayback`.
7. A playback failure calls `POST /playback-failed`: the turn is voided unseen with no
   penalty, the active player is preserved, and the next deck track starts a new turn; deck
   exhaustion ends the game normally.
8. Placement, timeout, forfeit, reveal, phase exit, and unmount all pause audio
   immediately on the client. The engine also best-effort pauses the host device
   server-side using the stored token and registered device (without blocking reveal
   finalization).

## Domain model

- `Room`: code, host player ID, `HostSpotifyUserID`, host device ID, phase
  (`lobby|starting|listen|place|challenge|reveal|standings|ended`), config, playlist
  snapshot (`Tracks`), shuffled deck, players, active player, current turn, reveal state,
  winners, end reason.
- `Player`: id, nickname, isHost, competing (false for a DJ-only host), seat, timeline,
  tokens, ready state.
- `Track` (server-side snapshot; `URI` tagged `json:"-"`): id, uri, title, artist, album,
  year, `durationMs`, `artworkUrl`.
- `TimelineCard`: year-only starting cards have `isStarting: true` with empty title/artist;
  placed cards include title/artist and are ordered by year.
- `Turn`: id, number, active player ID, track, `listenIndex`, `listenStatus`
  (`pending|playing|ended`), `listenStartedAt`, `listenEndsAt`, `timerDeadline`, segments
  used so far, placement/result.
- `HostPlaybackView` (host-only): `turnId`, `listenIndex`, `trackUri`, `positionMs`,
  `durationMs`, `listenStatus`, `listenEndsAt`.
- `RevealView`: outcome, gap/correct gap, track title/artist/album/year/artwork, counts,
  standings (never the track URI).

## Security and error handling

- OAuth `state` is cryptographically random, single-use, TTL-bound (10 minutes), stored
  server-side, and bound to an `HttpOnly` state cookie; mismatches, expired entries, and
  replays are rejected.
- PKCE uses `S256`; verifiers stay server-side and are never logged or returned.
- The session cookie is opaque, `HttpOnly`, `SameSite=Lax`, `Secure` when configured, and
  rotated on login.
- Access/refresh tokens stay server-side. Authorization headers, OAuth codes, and PKCE
  verifiers are never logged; request logging includes only method, path, status, and
  latency (no query strings).
- Host-only endpoints verify the session cookie and room host binding; viewer/player ID
  spoofing cannot obtain `hostPlayback`, playback tokens, or execute host actions.
- Guests receive no track URI, listen segment, unrevealed metadata, or tokens.
- Playlist URLs/IDs are validated; pagination uses bounded offset requests (no arbitrary
  `next` URLs); requests have timeouts; 429 and 5xx responses map to clear errors.
- Token refresh is serialized (singleflight) and retried once on Spotify 401; a failed
  refresh deletes the session and returns `spotify_auth_required` to prompt reconnect.
- Playback device identity is validated against the host's registered device on play and
  pause; playback failures void the turn safely and audio stops on every turn-ending path.
- `VITE_USE_MOCK=true` does not attempt Spotify OAuth or playback and labels itself as a
  demo mode.

### Token exposure caveat

The Spotify Web Playback SDK requires an OAuth access token in the host browser
(`getOAuthToken`). To satisfy that requirement:

- The backend keeps the refresh token and token lifecycle permanently on the server.
- `GET /api/auth/spotify/playback-token` returns a short-lived access token only to the
  authenticated host. The SDK provider uses it in memory; it is never written to
  `localStorage`, `sessionStorage`, cookies, URLs, or room snapshots.
- All Web API play/pause calls are proxied by the backend using the server-held token and
  the host's registered device ID; the client never needs the token for those calls.
- Guests never receive the playback token or any host-only playback data.

If a strictly zero-token-in-browser requirement becomes mandatory, the alternative is a
server-proxied Spotify Connect flow against an existing Spotify device, with higher latency
and weaker 10-second clip control.

## Deployment

- Serve the SPA and API from the same origin over HTTPS (reverse proxy or static serving),
  or deploy them separately.
- Vercel frontend + Render backend (current setup): `frontend/vercel.json` proxies
  `/api/:path*` to `https://drop-the-needle-game.onrender.com/api/:path*` and rewrites
  everything else to `/index.html` for client-side routing. Set the frontend
  `VITE_API_BASE_URL=/api` at build time and redeploy after changing it.
- With the proxy, the OAuth callback is served on the frontend origin so the session
  cookie is first-party (required on iOS Safari and Brave, which block third-party
  cookies). Set `SPOTIFY_REDIRECT_URI=https://<frontend-domain>/api/auth/spotify/callback`
  and register that exact URI in the Spotify Developer Dashboard, alongside the local
  `http://localhost:5173/api/auth/spotify/callback`. Keep `WEB_ORIGIN=https://<frontend-domain>`
  and `COOKIE_SECURE=true` on the backend.
- If you skip the proxy and point `VITE_API_BASE_URL` directly at the backend
  (`https://<backend-domain>/api`), login works only in browsers that allow third-party
  cookies; the backend's credentialed CORS and origin guard cover that mode.
- Set `SPOTIFY_CLIENT_ID` and `SPOTIFY_CLIENT_SECRET` on the backend only.
- Spotify Development Mode limits authorized users (hosts only are affected) to 25;
  production requires an extended quota review.
- All rooms, sessions, and tokens are in memory. A process restart drops active rooms and
  host Spotify sessions; hosts reconnect and recreate rooms. Plan single-instance or sticky
  routing for v1.
- The Web Playback SDK handles DRM/playback support itself; the app does not gate on
  Widevine and surfaces real SDK errors instead. iOS Safari and Brave work with the SDK,
  but mobile autoplay rules require a user gesture (`activateElement()`, wired to taps and
  the "Enable audio" button). The host tab must stay open and audible.

## Testing

```bash
# Backend
cd backend
go test ./...
go vet ./...

# Frontend
cd frontend
npm run typecheck
npm run build
```

Backend tests use `httptest.Server` fakes for Spotify accounts/API endpoints and injected
playlist providers, covering OAuth/PKCE/state/replay, session/refresh/cleanup, playlist
filtering/pagination/error mapping, room creation/dealing rules, host-only redaction,
listen-segment selection/timing, playback failure, device validation, rate limits, and
stop-on-reveal/timeout.

Manual end-to-end checklist for a real Premium host is in
[docs/spotify-integration.md](./docs/spotify-integration.md) (section 9).

## Requirements

Game rules and edge cases are defined in [instructions.md](./instructions.md). System-level
requirements:

1. Host signs in with Spotify via Authorization Code + PKCE; tokens stay server-side except
   the short-lived SDK playback token described above. Setup shows Premium and device
   status.
2. Host creates a room from a public playlist URL/URI/ID. Playlists with fewer than 20
   playable tracks are rejected with a clear message.
3. Game config: target cards (default 10), placement timer off or 15–90 s (default 45 s),
   and play mode (host plays, default; or DJ only), locked once the game starts.
4. The lobby updates in real time via polling: players join with a room code and unique
   nickname and see seats, config, playlist info, and deck size.
5. On start the server snapshots the playlist, filters playable tracks, and shuffles them
   into a server-only deck.
6. Each competing player receives a public starting card with only a release year sampled
   from the playlist's playable tracks, preferring distinct years. DJ-only hosts receive no
   starting card. Starting cards are not drawn from the deck.
7. Turn order starts with the oldest starting year (ties: earliest joined), among competing
   players only.
8. Listen 1 plays the first 10 seconds from position 0; confirming playback opens the
   placement window and timer.
9. Listens 2 and 3 are host-triggered only (no player listen button), one at a time after
   the previous listen ends, each a fresh non-repeating random 10-second segment.
10. Every listen is capped at 10 seconds; playback stops at segment end, placement, timeout,
    forfeit, or reveal. In timed mode the host can start a next listen only while at least
    10 seconds remain.
11. Placement is validated against adjacent card years (inclusive) and is final; every
    placement ends in a reveal with artwork, result, chosen gap, and correct gap.
12. Reaching the target ends the game after reveal; an empty deck at turn start ends the
    game with the most cards winning (ties shared).
13. Playback failure voids the turn unseen and starts a new turn with the next track.
14. Host controls include play next listen, skip/next reveal, end/leave actions, and
    forfeit in untimed mode; the host screen switches automatically between player and DJ
    contexts without owning audio per-layout.
15. Guests need no account and no Spotify login.

## Constraints & known limitations

1. **Audio is host-only.** Spotify's Web Playback SDK plays on the host's signed-in device.
   Guests cannot stream audio to their own devices, so this is a same-room/party game in v1.
2. **Spotify Premium is required for the host**, with the `streaming`,
   `user-read-private`, `user-read-playback-state`, and `user-modify-playback-state` scopes.
   Non-Premium accounts can connect so setup can explain the requirement, but cannot create
   rooms or play audio. Because Spotify's February 2026 Web API update removed the
   `product` field from `/me` for Development Mode apps, the backend reports `premium:
   null` when the tier is unknown, and the Web Playback SDK's `account_error` event is used
   as the authoritative non-Premium signal.
3. **The host device can see the current track.** The host SDK needs the track URI and the
   playing track may appear in Spotify/OS media controls. The UI stays anonymised; DJ-only
   mode is available for groups wanting a neutral DJ.
4. **The host tab must stay open.** Closing the tab or losing network stops playback;
   failure is surfaced and the turn is voided safely. Refreshing mid-listen reconnects the
   SDK and resumes only the remaining valid server window.
5. **Public playlists only.** Playlist reads use an app (client-credentials) token; private
   playlists and liked songs need per-user authorization and are v2.
6. **Release-year accuracy.** Years come from album release dates. Excluding compilation
   albums reduces reissue-year errors; remasters and deluxe editions may still report later
   years.
7. **Short 10-second bursts need tight playback control.** Pausing at segment end and
   seeking have some device latency; reveals never wait on audio, and playback pauses
   immediately on placement/timeout paths.
8. **REST polling latency.** Turn-start and listen events are observed on the next poll
   (500 ms during active play). A WebSocket/SSE migration is separate future work.
9. **In-memory state.** Restarts drop rooms and Spotify sessions; no database in v1.
10. **Development Mode quota.** Authorized users are capped while the Spotify app is in
    Development Mode.
11. **Untimed mode can stall** on an idle player; the host can forfeit a stalled turn.
12. **No preview-clip fallback.** `preview_url` is missing for many tracks and is not used.

## Out of scope for v1

Hitster tokens beyond the existing feature-flagged shop, Cooperative mode, Pro/Expert modes,
per-player audio or guest Spotify accounts, private playlists and liked songs, full-song
playback, more than 3 listens, accounts and match history, chat/emotes, public matchmaking,
tournaments, other music providers, native apps, and full internationalization beyond the
existing English/Spanish UI.
