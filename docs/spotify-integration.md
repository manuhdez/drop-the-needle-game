# Spotify Integration Implementation Guide

This document is the working plan and implementation reference for connecting Drop the
Needle to the real Spotify Web API and Spotify Web Playback SDK. Follow the phases in order
— each phase leaves the app in a testable state.

## 1. Scope and current gaps

The current codebase is a mockable REST prototype:

- `backend/internal/game/catalog.go` contains 26 hard-coded tracks.
- `backend/internal/game/engine.go` validates playlists with a regex, mocks playlist names,
  and deals from `defaultTracks`.
- There is no Spotify package, OAuth flow, token storage, or playback integration.
- The frontend has `MysteryPlayer` visual timers only — no audio playback, no Web Playback
  SDK, and no host-only playback controls.
- Auth is `playerId` in request bodies/query strings, which is not secure enough to protect
  host-only playback data or actions.
- The README describes WebSockets, but the current app uses REST polling via
  `useRoom` + `refetchInterval`. This guide integrates Spotify into the existing REST
  architecture; a WebSocket migration is separate work.

### What the finished integration does

1. Host connects their Spotify account (Premium required) via OAuth.
2. Host pastes a public playlist URL; the app shows the real playlist name, cover, and
   playable track count (minimum 20 playable tracks).
3. Room creation snapshots those tracks server-side. The deck never leaves the server.
4. During a turn, only the host device receives the current track URI and one 10-second
   listen segment at a time. The host browser plays it using the Spotify Web Playback SDK.
5. Guests receive anonymised state only, and no tokens or unrevealed track data.
6. Listens 2 and 3 are started only by the host; each is a fresh random 10-second segment.
7. Playback stops immediately on placement, timeout, forfeit, reveal, or turn end.

## 2. Important design decisions

### 2.1 Web Playback SDK token exposure

The README currently claims tokens are never sent to any client. That is not possible with
the Spotify Web Playback SDK: `new Spotify.Player({ getOAuthToken })` requires an access
token in the host browser.

Adopt this approach:

- The backend stores the refresh token and token lifecycle permanently.
- A host-only endpoint returns a short-lived access token, consumed by the SDK **in
  memory only**. Never put it in localStorage, sessionStorage, a URL, or a room snapshot.
- Play/pause/track-selection calls to Spotify are proxied by the backend using the token
  stored on the server and the host's registered `device_id`. The client never needs the
  token for Web API calls.
- Guests never receive the playback token or any host-only playback data.
- Update `README.md` to document this unavoidable host-browser token exposure.

If a strictly zero-token-in-browser requirement becomes mandatory, the only alternative is
a server-proxied Spotify Connect flow using an existing Spotify device (with higher
latency and worse 10-second clip control). Do not switch to that without an explicit
product decision.

### 2.2 Host authentication

Host-only data (playback URI, segments, playback token, host controls) and host-only
actions (`start`, `ready` checks are gameplay, but `advance-from-reveal`, `next-turn`,
`play-again`, `back-to-lobby`, `end session`, playback endpoints) must be authorized using
an **HttpOnly server session cookie**, not a body/query `playerId`.

Guests remain anonymous and keep using `playerId` for their own gameplay actions.
At minimum, all new Spotify/playback endpoints must verify the cookie and that the
authenticated Spotify user matches the room's host.

### 2.3 REST polling

Keep the existing REST + React Query polling architecture for now:

- `useRoom` already polls faster during `listen`/`place` (500 ms).
- `nextListen` mutations return the updated snapshot immediately, so the host can react
  without waiting for the next poll.
- Host-only data belongs in a separate field in `RoomSnapshot`, populated only when the
  request is verified as the room host.

A WebSocket/SSE move can come later to reduce turn-start latency.

### 2.4 Playlist API endpoint

Spotify deprecated `GET /v1/playlists/{id}/tracks` in favor of
`GET /v1/playlists/{id}/items` (current response entries use `items[].item`). Use the new
endpoint and write fixtures/tests against its current response shape.

### 2.5 Starting cards and deck rules

`instructions.md` defines:

- Starting cards show **only a release year**, sampled from the playlist's playable track
  years (distinct years when possible).
- Starting cards are **not drawn from the deck**.
- All playable tracks are shuffled into the server-side deck.

The current engine removes tracks from the deck to create starting cards and stores
title/artist on starting cards. Fix both as part of this work.

---

## 3. Prerequisites (manual steps)

1. Create a Spotify app at <https://developer.spotify.com/dashboard>.
2. Register redirect URIs exactly:
   - Dev with the existing Vite proxy: `http://localhost:5173/api/auth/spotify/callback`
   - Production: `https://<your-domain>/api/auth/spotify/callback`
3. Request these scopes:
   - `streaming`
   - `user-read-private` (profile access; Spotify removed `product` from `/me` for Development Mode apps in February 2026)
   - `user-read-playback-state`
   - `user-modify-playback-state`
4. While the app is in Development Mode, add the host's Spotify account to the allowlist.
5. Use a Spotify **Premium** host account and a public test playlist with at least 20
   playable tracks. Prefer a playlist with real album tracks rather than compilations.
6. Host browser: latest desktop browser or Safari/Brave on iOS (Web Playback SDK). Keep the
   host tab open and audible to all players. On mobile browsers, a tap or the "Enable audio"
   button is needed to unlock autoplay via `activateElement()`; the SDK reports real
   playback errors on genuinely unsupported browsers.

Production also needs HTTPS, with `/api` and the SPA served from the same origin (reverse
proxy or static serving configured).

---

## 4. Configuration and environment variables

### Backend (`backend/.env.example`, `docker-compose.yml`, `backend/cmd/server/main.go`)

Add:

```env
SPOTIFY_CLIENT_ID=
SPOTIFY_CLIENT_SECRET=
SPOTIFY_REDIRECT_URI=http://localhost:5173/api/auth/spotify/callback
WEB_ORIGIN=http://localhost:5173
COOKIE_SECURE=false
# Optional: override for tests / fake Spotify server
SPOTIFY_ACCOUNTS_BASE_URL=https://accounts.spotify.com
SPOTIFY_API_BASE_URL=https://api.spotify.com/v1
```

Rules:

- `SPOTIFY_REDIRECT_URI` must match the Developer Dashboard character-for-character.
- In production set `COOKIE_SECURE=true` and HTTPS `SPOTIFY_REDIRECT_URI`.
- Never put `SPOTIFY_CLIENT_SECRET` or tokens in frontend `VITE_*` variables.
- Prefer serving the SPA and API from one origin (reverse proxy, or `frontend/vercel.json`
  proxying `/api` to the backend). The OAuth callback must then use the frontend origin so
  the session cookie is first-party: iOS Safari (ITP) and Brave block third-party cookies,
  which makes cross-origin login silently lose the session.
- If the frontend and API are ever different origins, configure Echo CORS with explicit
  allowed origin(s) and credentials; otherwise the Vite `/api` proxy keeps things same-origin.
- Fail clearly at startup or on status requests if required Spotify env vars are missing.
  Keep `VITE_USE_MOCK=true` as an explicitly demo-only mode with no Spotify.

### Frontend

No Spotify secrets are needed. `VITE_API_BASE_URL=/api` and the Vite proxy already forward
`/api` to the backend. Update `frontend/.env.example` only if adding a non-secret default
playlist or debug flag.

---

## 5. Architecture and data flow

```
Host browser                         Backend                          Spotify
------------                         -------                          -------
Connect button  ──GET /api/auth/spotify/login──▶ redirect 302 ──▶ accounts.spotify.com/authorize
callback  ◀─────────────────────────────────────  state check, code exchange, /v1/me
                                                   set HttpOnly session cookie
HostSetup playlist inspect ──POST /api/spotify/playlists/inspect──▶ GET /v1/playlists/{id}
                                                                     GET /v1/playlists/{id}/items (app token)
Create room ──POST /api/rooms──▶ snapshot tracks in room (server only)
Start game ──▶ turn created: listen 1 segment selected server-side
Host polls snapshot ──▶ hostPlayback (host viewer only): uri + segment
Host SDK ready: register deviceId; backend calls PUT /v1/me/player/play
Host confirms playback started ──▶ server opens placement window/timer
Players place/timeout ──▶ reveal; host pauses immediately
Host next listen ──▶ server selects random segment; only host gets it
```

Track URIs and unrevealed metadata must never appear in guest payloads. The existing
realtime/domain sketch in `README.md` is still a useful reference for the full protocol,
but implement the endpoint set below against the current REST routes.

---

## 6. Backend implementation

### 6.1 New package: `backend/internal/spotify`

Suggested files:

- `types.go` — normalized Spotify/client types.
- `oauth.go` — PKCE authorization URL, state store, code exchange, refresh, client
  credentials token.
- `client.go` — HTTP client and API methods.
- `playlists.go` — URL parsing, playlist fetch, filtering/mapping.
- `session.go` — in-memory Spotify session/token store.
- `service.go` — interfaces used by the HTTP/game layers.
- `*_test.go` — unit tests using `httptest.Server`.

#### Normalized types

```go
type Profile struct {
    ID          string
    DisplayName string
    Product     string // "premium", "free", or empty when Spotify omits it
}

type Track struct {
    ID         string
    URI        string
    Title      string
    Artists    []string
    Album      string
    AlbumType  string
    Year       int
    DurationMs int
    ArtworkURL string
}

type Playlist struct {
    ID            string
    Name          string
    Description   string
    ImageURL      string
    TotalTracks   int
    PlayableCount int
    Tracks        []Track // playable tracks only
}

type Session struct {
    ID          string // opaque session ID, also cookie value
    SpotifyUser Profile
    AccessToken string
    RefreshToken string
    ExpiresAt   time.Time
    Scopes      []string
}
```

Define small interfaces for injection and tests, for example:

```go
type PlaylistProvider interface {
    InspectPlaylist(ctx context.Context, rawURL string) (Playlist, error)
}

type AuthService interface { /* login/callback/status/disconnect/playback token */ }

type PlaybackService interface { /* Play/Pause via Web API */ }
```

#### OAuth (`oauth.go`)

- Authorization Code + PKCE (`S256`). Generate cryptographically random `state` and
  `code_verifier` with `crypto/rand`.
- Authorize URL base: `{SPOTIFY_ACCOUNTS_BASE_URL}/authorize` with:
  - `client_id`, `response_type=code`, `redirect_uri`
  - `scope` = required scopes space-separated
  - `state`, `code_challenge`, `code_challenge_method=S256`
- Store pending auth server-side keyed by `state`:
  `{ verifier, returnTo, expiresAt }`, single-use, TTL ~10 minutes. Also set a short-lived
  `HttpOnly` state cookie when starting login; compare it on callback.
- Token exchange: `POST {accountsBase}/api/token` form-encoded with code, redirect URI,
  client ID and `code_verifier` (include client secret as appropriate for a confidential
  backend client). Parse `access_token`, `refresh_token`, `expires_in`, `scope`.
- Refresh tokens proactively (e.g. 60 s before expiry) and retry once on a Spotify 401.
- Client-credentials token for public playlist reads: cached in memory, refreshed before
  expiry / on 401.
- Call `GET /v1/me` after login to obtain the Spotify user ID and display name.
- Premium detection is tri-state: Spotify's February 2026 Web API update removed the
  `product` field from the User object (Development Mode apps no longer receive it), so
  `product` is often empty. Only reject detection when `product` is present and not
  `premium`; when it is absent, report `premium: null` and let the Web Playback SDK decide
  (`account_error` vs `ready`). Map playback 403s to `spotify_not_premium`.
- Disconnect: delete the server-side session and clear the cookie. (Do not attempt to send
  tokens to clients.)

#### Playlist client (`playlists.go`)

- Parse accepted forms:
  - `https://open.spotify.com/playlist/{id}` (including locale-prefixed paths and `?si=...`)
  - `spotify:playlist:{id}`
  - optionally a raw playlist ID if product wants it; validate ID characters strictly.
- Fetch metadata with `GET /v1/playlists/{id}` using the app token (or user token if needed).
- Fetch items using `GET /v1/playlists/{id}/items?limit=100&offset=...` and follow
  pagination. Do not fetch arbitrary `next` URLs without validating host is
  `api.spotify.com` / using offset pagination. Bound pages to avoid abuse.
- Filter to playable tracks:
  - entry/item resolves to a real `track` (skip null, local files, podcast episodes)
  - `type == "track"`, URI begins with `spotify:track:`
  - non-empty title and at least one artist
  - parse album `release_date` (supports `YYYY`, `YYYY-MM`, `YYYY-MM-DD`) → year
  - `duration_ms >= 10000`
  - artwork from album/track images (prefer largest or first available)
  - compilation handling: exclude `album_type == "compilation"` by default to reduce
    reissue-year errors; document this policy and test it. (If excluding compilations
    pushes a playlist below 20 playable tracks, it is rejected — that is intentional and
    must produce a clear message.)
- Return normalized `Playlist` with `PlayableCount`.
- Error mapping:
  - malformed URL/ID → `invalid_playlist`
  - 404 → `playlist_not_found`
  - 401/403/private → `playlist_private` or `spotify_auth_required` as appropriate
  - 429 → `spotify_rate_limited` (honor `Retry-After`)
  - 5xx/network/timeout → `spotify_unavailable`
  - `< 20` playable → `playlist_too_small` (include found count in message/client code)

#### Session store (`session.go`)

- In-memory map guarded by mutex (no database in v1), keyed by opaque random session ID
  (e.g. 32 bytes base64url).
- Cookie name suggestion: `dtn_spotify_sid`. Set `HttpOnly`, `SameSite=Lax`, `Path=/`,
  `Secure` when configured. Rotate/create a new session ID after successful login.
- Refresh singleflight/locking so concurrent requests do not race token refresh.
- Clean up expired sessions/pending auth entries periodically or lazily.
- Never log tokens, authorization headers, OAuth codes, or PKCE verifiers.
- If refresh fails (revoked/expired), remove tokens and return auth-required to drive the
  frontend reconnect flow.

### 6.2 HTTP endpoints

Register in `backend/internal/http/` (new `spotify.go`; modify `server.go`):

| Method | Path | Auth | Purpose |
|---|---|---|---|
| GET | `/api/auth/spotify/login` | none | Generate state/PKCE, set state cookie, redirect to Spotify |
| GET | `/api/auth/spotify/callback` | state cookie | Validate state, exchange code, check Premium, create session cookie, redirect to `WEB_ORIGIN + returnTo?spotify=connected` (or `?spotifyError=<code>`) |
| GET | `/api/auth/spotify/status` | cookie optional | `{ connected, displayName, product, premium, scopesOk }`; `premium` is `null` when Spotify omits `product`; 200 with `connected:false` if absent |
| POST | `/api/auth/spotify/disconnect` | cookie | Delete session, clear cookie |
| GET | `/api/auth/spotify/playback-token` | host cookie | Return short-lived `{ accessToken, expiresAt }` for SDK init only |
| POST | `/api/spotify/playlists/inspect` | none/app token | Body `{ url }`; return `{ id, name, description, imageUrl, totalTracks, playableCount }` or error |
| POST | `/api/rooms` | host cookie (+ Premium when known) | Runs real playlist validation/snapshot; sets host Spotify user binding |

Security details:

- Redirect only to whitelisted relative `returnTo` paths (default `/host`).
- Never put tokens in redirect URLs, query strings, JSON room payloads, or logs.
- Include error codes in redirect query only (e.g. `spotifyError=not_premium`,
  `spotifyError=state_mismatch`, `spotifyError=access_denied`).
- Host cookie must be checked for all host-only mutagenic actions and playback endpoints.
  Keep guest actions based on `playerId` as before, but do not let `viewerId` query
  impersonate the host for host-only data.

#### Error/status mapping

Extend `writeGameError` (or equivalent) in `backend/internal/http/server.go`:

- `spotify_auth_required` → 401
- `spotify_not_premium` → 403
- `host_only` / `not_host` → 403
- `playlist_not_found` → 404
- `invalid_playlist`, `playlist_too_small` → 400
- `spotify_rate_limited` → 429
- `spotify_unavailable` → 502
- `playback_failed` → 502/409 as appropriate

Update `newTestServer` and existing tests: `NewServer` / engine should accept an injected
fake Spotify service so tests do not call the real API. Replace assertions tied to the old
26-track `defaultTracks` catalog and mocked playlist name (`Original`) with fake-playlist
fixtures.

### 6.3 Domain / game engine changes

Files: `backend/internal/game/types.go`, `engine.go`, `playlists.go`, `catalog.go`.

#### Track and snapshot types

Extend `game.Track`:

```go
type Track struct {
    ID         string `json:"id"`
    URI        string `json:"-"` // server only; never serialized in RoomSnapshot/reveal
    Title      string `json:"title"`
    Artist     string `json:"artist"` // join multiple artists with ", "
    Album      string `json:"album"`
    Year       int    `json:"year"`
    DurationMs int    `json:"durationMs"`
    ArtworkURL string `json:"artworkUrl"`
}
```

Keep compatibility in mind when updating `frontend/src/types/game.ts` and
`mockData.ts` (`durationSec` → `durationMs`, or keep both temporarily). The URI must be
tagged `json:"-"` so `RevealView.Track` cannot leak it. Only `HostPlaybackView.TrackURI`
carries it, and only to the verified host.

Room additions (server-only unless noted):

- `HostPlayerID` (already `HostID`), `HostSpotifyUserID string` — binding for host auth.
- `Tracks []game.Track` — playlist snapshot used when dealing/restarting.
- `HostDeviceID string` — optional registered playback device.
- Turn additions:
  ```go
  type TurnSegment struct {
      StartMs    int // position in the track
      DurationMs int // <= 10000
  }

  type turn struct {
      ID            string
      Track         Track
      ListenIndex   int
      ListenStatus  string // "pending" | "playing" | "ended"
      CurrentSegment TurnSegment
      Segments      []TurnSegment // all segments used so far
      ListenStartedAt int64
      ListenEndsAt  int64
      TimerDeadline *int64
      Placement     *placement
  }
  ```

Snapshot/API view additions:

```go
type HostPlaybackView struct {
    TurnID      string `json:"turnId"`
    ListenIndex int    `json:"listenIndex"`
    TrackURI    string `json:"trackUri"`
    PositionMs  int    `json:"positionMs"`
    DurationMs  int    `json:"durationMs"`
    ListenStatus string `json:"listenStatus"`
}

type TurnView struct {
    // existing fields...
    ListenStatus string            `json:"listenStatus,omitempty"`
    HostPlayback *HostPlaybackView `json:"hostPlayback,omitempty"`
}
```

- `HostPlayback` is populated **only** when the request is verified as the host for that
  room. Guests always get `nil`/omitted.
- Add `playlistImageUrl` to `GameConfig` if the UI should show cover art in the lobby.
- `RevealView.Track` automatically gets `album` and `artworkUrl`; `URI` stays hidden via
  `json:"-"`.

#### Snapshot/redaction changes

- Change snapshot construction to take viewer context, e.g.
  `snapshot(viewerID *string, includeHostPlayback bool)` or a
  `SnapshotOptions{ViewerID, HostVerified}` struct.
- HTTP handlers compute `HostVerified` by reading the Spotify session cookie and comparing
  its Spotify user ID with `room.HostSpotifyUserID`.
- Every caller that returns a `RoomSnapshot` must pass the right options. Host mutations
  (start, next turn, advance from reveal, etc.) should verify the host cookie too.
- Never put deck tracks, current turn track metadata, track URIs, or segment positions in
  guest snapshots. `TurnView` must not contain track metadata beyond the host-only
  `HostPlayback` block.

#### Room creation from playlist

Modify `CreateRoom`:

1. Require verified host Spotify session + Premium.
2. Parse/validate `input.Config.PlaylistURL` and fetch the playlist server-side via
   `PlaylistProvider` (do not trust client-provided names/counts).
3. Reject `< 20` playable tracks with `playlist_too_small`.
4. Snapshot the normalized playlist into the room (`Tracks`), and set:
   - `Config.PlaylistName` from API
   - `Config.PlaylistURL` canonicalized
   - `Config.DeckSize` = playable count
   - optional `Config.PlaylistImageURL`
   - `HostSpotifyUserID` from the session / `HostID` from created host player.
5. Store nothing in the client. Do not fall back to `defaultTracks` on Spotify failure;
   return `spotify_unavailable` / playlist error instead.
6. `defaultTracks` stays only as a test/mock fixture (`catalog.go`), not a production
   fallback.

#### Dealing, deck, and play again

In `dealStartingCards`:

- Build the deck from the room's `Tracks` snapshot, shuffled.
- For each competing player, choose a starting card year sampled from the playlist's
  playable track years. Prefer distinct years whenever enough distinct years exist;
  otherwise allow repeats as documented.
- Starting card contains only the year (`TimelineCard{ID, Year, IsStarting:true}` with
  empty title/artist). Update `StartingPage`/`Timeline` rendering to not render title or
  artist for starting cards.
- Do not remove starting-card tracks from the deck (starting cards are not drawn from the
  deck per `instructions.md`).
- `PlayAgain` reshuffles the same room snapshot; do not call Spotify again unless product
  later decides playlists should refresh. Optionally provide an explicit manual refresh.

Keep `SkipSong` and `BuyCard` working against the real deck. They remain feature-flagged in
the frontend as today.

### 6.4 Playback protocol and listen segments

Add server-side playback state and endpoints. All playback endpoints require verified host
cookie and room host match.

Suggested routes:

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/rooms/:code/playback/device` | Register/clear host SDK `deviceId` when SDK is `ready`/`not_ready` |
| POST | `/api/rooms/:code/playback/play` | Host triggers playback of the server-selected current segment |
| POST | `/api/rooms/:code/playback-started` | Host confirms audio is actually playing; server opens timer + listen window |
| POST | `/api/rooms/:code/playback-failed` | Host reports playback failure; server voids turn |
| POST | `/api/rooms/:code/next-listen` | Host starts listen 2/3 (server picks random segment) |
| POST | `/api/rooms/:code/forfeit-turn` | Optional/recommended: host forfeits stalled untimed turn |

Request examples:

```json
// playback/device
{ "playerId": "p_...", "deviceId": "spotify-device-id" }

// playback/play
{ "playerId": "p_...", "turnId": "turn_...", "listenIndex": 1, "deviceId": "spotify-device-id" }

// playback-started / playback-failed
{ "playerId": "p_...", "turnId": "turn_...", "listenIndex": 1 }

// next-listen
{ "playerId": "p_..." }
```

Playback flow:

1. `startTurn()` selects the next deck track, Listen 1 segment `{StartMs:0, DurationMs:
   min(10000, track.DurationMs)}`, sets `ListenIndex=1`, `ListenStatus="pending"`,
   `ListenEndsAt=0`, `TimerDeadline=nil`, and leaves room phase `listen`.
   Do **not** start the placement timer yet.
2. Host snapshot poll sees a `hostPlayback` for a new `turnId`/`listenIndex`. Host frontend
   calls `POST .../playback/play`.
3. Backend validates host cookie, turn ID, listen index, and registered device; calls
   Spotify Web API:
   ```http
   PUT https://api.spotify.com/v1/me/player/play?device_id={deviceId}
   Authorization: Bearer {server-side-access-token}
   Content-Type: application/json

   { "uris": ["spotify:track:..."], "position_ms": 0 }
   ```
   The client does not choose URI or position; the server uses its current segment.
   Return a clear `playback_failed` error if Spotify rejects the call.
4. When the SDK reports actual playback (e.g. `player_state_changed` shows playing, or
   after confirmed start), frontend calls `playback-started` with `turnId`/`listenIndex`.
   Server:
   - verifies status `pending`
   - sets `ListenStatus="playing"`
   - `ListenStartedAt = now`, `ListenEndsAt = now + segment.DurationMs`
   - if listen 1 and timed mode: `TimerDeadline = now + placementTimerSec*1000`
5. `tick()` marks `ListenStatus="ended"` when `now >= ListenEndsAt` (if playing). The
   existing timeout logic finalizes reveal when `TimerDeadline` passes.
6. Host next listen (`next-listen`, host only) allowed when:
   - turn exists and `ListenIndex < maxListens (3)`
   - current listen has ended (server status ended; reject while playing)
   - timed mode: `TimerDeadline != nil && (*TimerDeadline - now) >= 10000`
   Server selects a random segment (below), increments `ListenIndex`, appends to
   `Segments`, sets status `pending`, clears `ListenEndsAt`, and returns updated snapshot
   with new `hostPlayback`.
   - Allowed only for host; guests never have a listen route/button.
7. `playback-failed` voids the turn: discard track unseen with no penalty, don't reveal,
   clear round, and start next turn with next track (keep same active player or advance
   per product decision; document and test the chosen behavior). If deck is empty, end by
   deck rules.
8. `SubmitPlacement`, timeout (`tick`), forfeit, and reveal:
   - finalize as today
   - immediately stop host audio on client (pause before placement submission; pause on
     phase leaving `listen`/`place`; pause on timeout/reveal).
   - Best-effort server-side pause via Spotify Web API using stored token/device:
     `PUT /v1/me/player/pause?device_id={deviceId}`. Do not block reveal finalization on
     this network call; log failures safely.
   - Clear/supersede `hostPlayback` on reveal/ended states.

#### Random segment selection

Implement a small helper in `internal/game` (crypto/rand, consistent with project code):

- Input: track `DurationMs` (guaranteed >= 10s), used segments, clip length 10s.
- Listen 1 is always position 0.
- For listens 2/3:
  - `clip = min(10000, track.DurationMs)` (all playable tracks >= 10s so effectively 10s).
  - valid start positions: `0 .. DurationMs - clip`.
  - Prefer a start that makes the new interval non-overlapping with all used segments.
  - If no non-overlapping start exists (short track), choose a start distinct from
    previously used starts (and not identical segment if possible).
  - Retry/fallback deterministically if random attempts are exhausted; never return an
    existing segment start.
  - Record each chosen segment in `turn.Segments`.
- Unit tests must cover: 10s cap, no overlap where possible, distinct starts for short
  tracks, never repeats, deterministic bounds.

---

## 7. Frontend implementation

### 7.1 Types, API client, and queries

Files: `frontend/src/types/game.ts`, `src/lib/api.ts`, `src/lib/queries.ts`,
`src/lib/session.ts` (unless adding new Spotify session status helpers).

Update types:

- `Track`: add `album`, `artworkUrl`; use `durationMs` consistently (or keep
  `durationSec` temporarily; do not expose `uri`).
- `GameConfig`: optional `playlistImageUrl`.
- `TurnView`: add `listenStatus?: 'pending' | 'playing' | 'ended'` and
  `hostPlayback?: HostPlaybackView | null`.
- Add:
  ```ts
  interface HostPlaybackView {
    turnId: string;
    listenIndex: number;
    trackUri: string;
    positionMs: number;
    durationMs: number;
    listenStatus: 'pending' | 'playing' | 'ended';
  }
  interface SpotifyStatus {
    connected: boolean;
    displayName?: string;
    product?: string;
    premium?: boolean;
    scopesOk?: boolean;
  }
  interface PlaylistInspection {
    id: string;
    name: string;
    description?: string;
    imageUrl?: string;
    totalTracks: number;
    playableCount: number;
  }
  ```
- Update `api.ts` with methods:
  - `getSpotifyStatus()`
  - `getSpotifyLoginUrl(returnTo?)` (or navigate to backend login directly)
  - `disconnectSpotify()`
  - `getSpotifyPlaybackToken()` (host only)
  - `inspectPlaylist(url)`
  - `playbackDevice(input)`, `playbackPlay(input)`, `playbackStarted(input)`,
    `playbackFailed(input)`, `nextListen(input)`
- All requests need `credentials: 'include'` so the HttpOnly session cookie is sent
  (modify `request()` in `api.ts`). Mock API methods should either no-op or throw for
  Spotify-only actions; demo mock mode does not support Spotify.
- Add React Query hooks in `queries.ts` (`useSpotifyStatus`, `useInspectPlaylist` as a
  query/mutation, `useNextListen`, `usePlaybackStarted`, etc.), invalidating/updating
  `roomKey(code)` on mutations. Avoid duplicate writes when a mutation returns a snapshot.
- `session.ts`: keep storing only `{ code, playerId }` in sessionStorage and nickname in
  localStorage. Never store Spotify tokens there.

### 7.2 Host setup UI (`frontend/src/pages/HostSetupPage.tsx`)

- Replace the fake `premiumReady` tag with a real Spotify connection section:
  - Not connected: **Connect Spotify** button → navigate full page to
    `/api/auth/spotify/login?returnTo=/host` (or popup if chosen; full redirect simpler).
    Before redirect, save form draft (nickname/playlist/config) in sessionStorage so it is
    restored after callback.
  - Connected: show display name, Premium badge (`status.premium`, with a neutral
    "Checking Premium…" state when it is `null`), Disconnect button, and error state if
    the SDK reports `account_error`.
  - Parse callback query params `spotify=connected` / `spotifyError=<code>` on mount, show
    localized errors, clean the query string from the URL.
- Playlist input:
  - Debounced call to `inspectPlaylist(playlistUrl)` once valid-looking URL is entered.
  - Show loading indicator, then real playlist name, cover image, playable count.
  - Show clear errors for invalid URL, not found, private, `< 20` playable tracks, rate
    limit/offline.
  - Disable Create Room unless: nickname valid, Spotify connected with required scopes and
    not known to be non-Premium (`status.premium !== false` and no SDK
    `account_error`), and playlist inspection succeeded with `playableCount >= 20`.
- Playback readiness:
  - Show Web Playback SDK device status (“Connect Spotify to check device” / “Device
    ready” / error message).
  - The SDK status comes from the shared Spotify player provider (section 7.3), which may
    initialize on this page once connected.
- Keep existing config controls (target cards, timer, play mode, game mode) and pass the
  playlist URL; backend re-validates on room creation.

### 7.3 Web Playback SDK provider and playback engine

Add script to `frontend/index.html`:

```html
<script src="https://sdk.scdn.co/spotify-player.js"></script>
```

Add minimal typings or a declaration for `window.Spotify` / player state (e.g.
`frontend/src/types/spotify-sdk.d.ts`) covering `Spotify.Player`, `connect`, `disconnect`,
`pause`, `resume`, `activateElement`, `addListener`, events and `player_state_changed`.

Create `frontend/src/lib/spotifyPlayer.ts` and/or
`frontend/src/spotify/SpotifyPlayerProvider.tsx`:

- Mount provider at the root (e.g. wrap `<App />` in `main.tsx`) so route/page changes and
  host player/DJ layout changes never recreate the SDK player or interrupt audio.
- Only initialize for a connected host account (not explicitly non-Premium); treat the
  SDK `account_error` event as `spotify_not_premium` when `status.premium` is unknown:
  - Wait for `window.onSpotifyWebPlaybackSDKReady` / `window.Spotify`.
  - Do not pre-block on Widevine/DRM detection: iOS Safari/Brave work with the SDK without
    Widevine. Attempt the player and surface errors from the SDK's events instead.
  - Fetch playback token from `/api/auth/spotify/playback-token` in `getOAuthToken`
    callback. Keep token only in memory/closure; refresh via the endpoint when token
    expires (SDK calls `getOAuthToken` again on connect/expiry).
  - Create `new Spotify.Player({ name: 'Drop the Needle', getOAuthToken, volume: 1 })`.
  - Listen for:
    - `ready` → capture `deviceId`, register via `/api/rooms/:code/playback/device` when
      in a room (or hold until room exists), mark device ready.
    - `not_ready` / `initialization_error` / `authentication_error` / `account_error` /
      `playback_error` → expose actionable error state; notify backend failure when a turn
      is playing.
    - `player_state_changed` → track playing/paused, current track, position; detect
      actual playback start after play request and errors.
  - Call `player.activateElement()` from user gestures (Connect, Start Game, Next Listen,
    or an “Enable audio” button) and on taps/keypresses once the player is ready. Browser
    autoplay will otherwise block playback, especially on mobile Safari/iOS.
  - Disconnect on disconnect/end session/unmount where appropriate.
- Playback state machine:
  - Watch `snapshot.turn?.hostPlayback` for the host. Key reactions by
    `turnId + listenIndex` so repeated polling/renders never restart the same segment.
  - On a new segment for the host:
    1. Call backend `POST /api/rooms/:code/playback/play` with playerId, turnId,
       listenIndex, deviceId.
    2. When Spotify confirms playback is actually playing (SDK state or short confirmation
       of position near `positionMs`), call `POST .../playback-started` with playerId,
       turnId, listenIndex.
    3. Set a local stop timeout for `playback.durationMs` (or use server
       `listenEndsAt` once started) that calls `player.pause()` immediately at segment
       end. Clamp if track/segment shorter.
    4. On play API/SDK error, call `POST .../playback-failed` with playerId, turnId,
       listenIndex.
  - Stop rules (do all that apply):
    - On placement click: call `player.pause()` immediately **before** submitting the
      placement request; also stop on `moveToPlace` click if audio still playing.
    - Whenever phase leaves `listen`/`place` (reveal, ended, standings), when turn clears,
      or when reveal appears: `player.pause()` immediately.
    - On timeout/forfeit: client timer and snapshot phase change both pause.
    - On unmount/logout: pause/disconnect.
    - Backend also best-effort pauses at reveal/timeout.
  - Listen 1 plays automatically when the host sees the new turn's `hostPlayback` with
    `listenIndex === 1`. Listens 2/3 only happen after the host clicks **Play next
    listen** (which calls `nextListen` and returns a fresh snapshot/hostPlayback).
  - Handle host refresh: re-init SDK, reacquire token, re-register device, then inspect
    current snapshot. If a segment is mid-listen, either resume/replay the current segment
    only if it is still valid and the 10-second window allows, or report
    `playback-failed` so the server voids the turn safely. Do not silently continue stale
    timers.
  - Sync timers using `snapshot.serverNow` vs local `Date.now()` offset rather than
    assuming clocks match; existing `MysteryPlayer`/`useNow` uses client timestamps.

### 7.4 Host controls and game pages

- Add a host-only control strip component (e.g. `src/components/HostControls.tsx`)
  rendered on host views, including:
  - **Play next listen**:
    - Only for verified host (viewer is host in snapshot plus server auth).
    - Enabled when: turn exists, `listenIndex < maxListens`, current listen status is
      `ended` (or `listenEndsAt <= now`), and in timed mode at least 10s remain before
      `timerDeadline`.
    - Calls `useNextListen`; updated snapshot carries next `hostPlayback`.
  - Optional: **Forfeit turn** in untimed mode.
  - Optional: **Enable audio** button when browser autoplay blocked.
- `RoomPage.tsx`:
  - Guests do not see host controls and never initialize the SDK.
  - Host remains on whatever view the current implementation uses; add host controls to
    `TurnListenPage`, `WaitingPage`, `PlaceCardPage`, `StandingsPage`/`RevealPage` as
    needed so the host can start listens 2/3 from anywhere appropriate.
  - Consider a dedicated host DJ console view later (per `instructions.md`); not required
    for the first working integration as long as host-only controls exist and audio is
    controlled by the root provider.
- `MysteryPlayer.tsx`:
  - Continue displaying anonymised state only.
  - For host, reflect actual playback state/progress (provider state + server
    `listenStatus`/`listenEndsAt`); for guests keep timer-based stage/progress.
  - Add “starting playback…” state while `listenStatus === 'pending'` so the UI does not
    show a running 10-second clip before audio begins.
- `TurnListenPage.tsx` / `PlaceCardPage.tsx`:
  - Stop audio immediately on place navigation/selection and before `submitPlacement`.
- `RevealPage.tsx`:
  - Display `reveal.track.artworkUrl` (with graceful fallback when missing), album/title
    and artist; current reveal has no artwork.
- `StartingPage.tsx` and `Timeline.tsx`:
  - Starting cards show only the year. Do not render title/artist for `isStarting`
    cards (they should be empty from backend).
- `LobbyPage.tsx`:
  - Show real playlist name/count from `config`; show optional cover if added; surface
    Spotify session expiry/reconnect hint for host.

### 7.5 i18n

Update both `en` and `es` locales:

- `errors.json`: new codes (`invalid_playlist`, `playlist_not_found`, `playlist_private`,
  `playlist_too_small`, `spotify_auth_required`, `spotify_not_premium`,
  `spotify_rate_limited`, `spotify_unavailable`, `playback_failed`, `host_only`, etc.).
- `host.json`: Spotify connect/disconnect/status, Premium requirement, playlist preview,
  playable count, device status, errors.
- `game.json`: listen pending/playing/ended, next listen, audio enable, playback failure,
  reveal artwork/labels if needed.
- `lobby.json`: playlist cover/deck info if new labels added.
- `common.json`: shared status labels if needed.

Ensure `errorMessage()` in `api.ts` resolves all new error codes via `errors:<code>`.

---

## 8. Security and error-handling checklist

- [ ] OAuth `state` is random, single-use, TTL-bound, and bound to an `HttpOnly` cookie.
- [ ] PKCE verifier stays server-side; never logged or returned.
- [ ] Session cookie is opaque, `HttpOnly`, `SameSite=Lax`, `Secure` in production;
      rotate after login.
- [ ] Tokens/authorization headers/OAuth codes never logged or put in responses/URLs.
- [ ] Host-only endpoints verify session cookie + room host binding; `viewerId`/`playerId`
      spoofing cannot obtain `hostPlayback`, tokens, or execute host actions.
- [ ] Guests receive no track URI, segment, unrevealed metadata, or tokens.
- [ ] Playlist URL/ID input validated; pagination URL hosts validated/offset-based;
      pagination bounded; request timeouts enforced; 429/5xx handled gracefully.
- [ ] Token refresh singleflight, retry-once on 401; revoked/expired session prompts
      reconnect.
- [ ] Rate limit auth, playlist inspection, and room creation per IP/room (per README
      requirements).
- [ ] Playback failures map to `playback-failed` and void the turn safely; audio is
      paused on every turn-ending path.
- [ ] `VITE_USE_MOCK=true` clearly unsupported for Spotify flows; mock data compiles with
      extended types.
- [ ] Update `README.md` for token-exposure caveat, new endpoints, setup, env vars, and
      deployment/redirect URI requirements.

---

## 9. Test plan

### Backend unit/integration tests

Use `httptest.Server` faking Spotify endpoints (`SPOTIFY_ACCOUNTS_BASE_URL` /
`SPOTIFY_API_BASE_URL`) and fake `PlaylistProvider` injection for HTTP/game tests.

- OAuth:
  - PKCE challenge/verifier correctness.
  - State/cookie validation: mismatch, missing, expired, replay rejected.
  - Code exchange success/failure; token refresh; 401 retry; refresh failure.
  - Premium vs non-premium `/v1/me` handling, including `/me` responses without `product`
    (premium reported as `null` and room creation allowed).
  - Status endpoint shape never includes tokens.
- Playlist:
  - URL parser: web URL with `si`, locale prefix, URI, raw invalid input.
  - `/items` pagination and `items[].item` mapping.
  - Playable filtering: local, episode, missing year/artist/URI, duration < 10s,
    compilation handling.
  - `< 20` playable → `playlist_too_small`; private/404/429/5xx mapping.
- Room/game:
  - `CreateRoom` requires host auth + Premium and snapshots playlist tracks; no
    `defaultTracks` fallback.
  - Deck/config size equals playable count; playlist name/cover from API.
  - Starting card only year, distinct years when possible, not drawn from deck; deck
    contains all playable tracks.
  - `RoomSnapshot`: verified host gets `hostPlayback`; guest never does; `viewerId=hostId`
    without cookie does not unlock it; `RevealView` exposes artwork/album but no URI.
  - Listen rules: listen 1 pending until `playback-started`; timer opens only after
    confirmation; `nextListen` host-only, max 3, blocked while playing, blocked when <10s
    remain in timed mode; random segment non-overlap/distinct/10s cap.
  - `playback-failed` voids turn unseen/no penalty, moves to next track safely; deck
    exhaustion works.
  - Timeout/placement/forfeit stop playback state and reveal correctly.
- Update existing tests in `internal/http/server_test.go` (`deckSize == 26`, mocked
  playlist name, fake playlist URL expectations) to use injected fake playlist data.

### Frontend checks

- `npm run typecheck` and `npm run build` in `frontend/`.
- Manual E2E with a real Premium host account in desktop Chrome and on iOS Safari/Brave:
  1. Connect Spotify → callback returns, status shows display name + Premium; test
     disconnect/reconnect.
  2. Playlist inspect shows real name/cover/playable count; verify `< 20` and invalid/
     private playlist errors.
  3. Create room; guest joins on another browser/device without Spotify account.
  4. Start game: device ready; listen 1 plays automatically on host only; guest sees
     mystery stage and no metadata/URI; host DOM/network does not leak to guest UI.
  5. Host starts listen 2 and 3 only after previous listen ends; each ≤10s and a
     different portion; max 3 enforced.
  6. Placement stops audio immediately; timeout stops audio; reveal shows artwork; no
     audio continues into reveal/next turn.
  7. Untimed mode forfeit/next-turn behavior if implemented.
  8. Playback failure (turn off device/network/revoke token) voids turn and recovers.
  9. Host refresh mid-turn: SDK reconnects, token reacquired, audio unlock prompt appears
     if needed; no stale playback.
  10. Verify token endpoint/cookies: guest requests to host endpoints fail; no tokens in
      localStorage/sessionStorage/URLs.

### Acceptance — definition of done

- Host connects Spotify Premium via OAuth; status is accurate.
- Playlist inspect and room creation use real Spotify data; `< 20` playable rejected with
  clear message.
- Room deck comes from snapshotted playlist tracks; starting cards show only year from
  distinct years when possible.
- Only the host browser can play audio; guests have no tokens, URIs, segments, or
  unrevealed track metadata.
- Server selects listen segments; listens 1–3 follow the 10-second rules and host-only
  control.
- Audio stops immediately on placement, timeout, forfeit, reveal, or turn end.
- Playback failures void the turn safely.
- Tests, typecheck/build, and docs/env/deployment configuration are updated.

---

## 10. Suggested implementation order (checklist)

1. [ ] Add backend env/config plumbing and `backend/.env.example`; update
       `docker-compose.yml`.
2. [ ] Implement `backend/internal/spotify` (types, OAuth/PKCE/tokens, playlist
       client/filtering, session store) with fake-HTTP unit tests.
3. [ ] Add auth/status/disconnect/playback-token endpoints + HttpOnly session cookie;
       inject Spotify service into server/engine.
4. [ ] Add playlist inspect endpoint and host setup preview UI + i18n errors.
5. [ ] Integrate playlist snapshot into room creation and game dealing/deck; fix starting
       cards (year-only, distinct years, not from deck); update tests.
6. [ ] Extend Track/Snapshot types, host auth binding, host-only `hostPlayback`, guest
       redaction, reveal artwork/album; update frontend types/mock data.
7. [ ] Implement server playback protocol: turn IDs, listen status, segment selection,
       device registration, play/pause proxy, `playback-started`/`playback-failed`,
       `next-listen`, timer start after confirmation, pause on reveal.
8. [ ] Add Web Playback SDK provider/playback engine at frontend root, token/session
       handling, device status/autoplay unlock, segment playback/stop logic.
9. [ ] Add host-only controls (`Play next listen`, optional forfeit/audio enable) to host
       game views; wire `nextListen`; connect MysteryPlayer state; update reveal/starting/
       lobby pages.
10. [ ] Harden security/error flows, update existing/new backend tests, run frontend
        typecheck/build, execute manual E2E checklist.
11. [ ] Update `README.md` (architecture, env/setup, endpoints, token caveat, deployment).

---

## 11. File change map

| Area | Files |
|---|---|
| Backend Spotify package | `backend/internal/spotify/{types,oauth,client,playlists,session,service}.go`, tests |
| Backend config/wiring | `backend/cmd/server/main.go`, `backend/.env.example`, `docker-compose.yml` |
| Backend HTTP | `backend/internal/http/server.go` (routes/error mapping/auth helpers), new `spotify.go`, tests |
| Backend game | `backend/internal/game/{types,engine,catalog,playlists}.go`, tests |
| Frontend API/types | `frontend/src/types/game.ts`, `frontend/src/lib/api.ts`, `queries.ts`, `session.ts` |
| Frontend Spotify player | `frontend/index.html` (SDK script), `frontend/src/lib/spotifyPlayer.ts`, `frontend/src/spotify/SpotifyPlayerProvider.tsx`, SDK typings |
| Frontend UI/pages | `HostSetupPage.tsx`, `LobbyPage.tsx`, `RoomPage.tsx`, `TurnListenPage.tsx`, `PlaceCardPage.tsx`, `WaitingPage.tsx`, `RevealPage.tsx`, `StartingPage.tsx`, `MysteryPlayer.tsx`, `Timeline.tsx`, new `HostControls.tsx` |
| i18n | `frontend/src/i18n/locales/{en,es}/{errors,host,game,lobby,common}.json` |
| Docs | `README.md`, this guide (`docs/spotify-integration.md`) |

## 12. Explicitly out of scope for this integration

- Private playlists, liked songs, user-library OAuth.
- Full WebSocket/SSE migration from REST polling.
- Per-player audio or guest Spotify accounts.
- Full DJ console redesign beyond needed host-only controls.
- Native apps, other music providers, accounts/history, preview_url fallback.
- Hitster tokens/modes not already present.
