# Drop the Needle — Technical Documentation

Drop the Needle is a real-time multiplayer music timeline game inspired by Hitster. Players
take turns listening to short snippets of a Spotify track and placing it into their own
timeline in release-year order; the first player to build a timeline of 10 cards wins.

This file covers the technical aspects: architecture, realtime protocol, requirements, and
constraints. The game mechanics, rules, screens, and the original Hitster reference live in
[instructions.md](./instructions.md).

> Status: design draft. No implementation yet.

## Contents

- [Architecture (proposal)](#architecture-proposal)
- [Realtime events](#realtime-events)
- [Domain model (sketch)](#domain-model-sketch)
- [Requirements](#requirements)
- [Constraints & risks](#constraints--risks)
- [Out of scope for v1](#out-of-scope-for-v1)

## Architecture (proposal)

```
frontend (React + Vite + TS) ── HTTPS/WS ──▶ backend (Go + Echo)
        │                                      ├── REST: auth, session bootstrap
        │                                      ├── WS hub: rooms, game engine
        └── Spotify Web Playback SDK           └── Spotify Web API client
```

### Repository layout

```
backend/
  cmd/server/main.go        entrypoint, config, static serving of the built frontend
  internal/http/            Echo routes, Spotify auth handlers, WS upgrade
  internal/hub/             connections, rooms, broadcast, presence
  internal/game/            turn state machine, listen segments, placement validation, deck, timers
  internal/spotify/         OAuth client, Web API client, token store
frontend/
  src/pages/                Landing, HostSetup, Lobby, Game, Results
  src/components/           HostScreen, DjConsole, MysteryPlayer, Timeline, GapPicker, NextListenButton, Reveal, Podium
  src/lib/                  WS client (typed, reconnect), REST client, Spotify player (playback engine)
  src/types/                event and domain types mirrored from the backend
```

### Key design decisions

- **Server-authoritative**: all state lives in `map[code]*Session` behind a mutex; the
  session owns the turn timers; clients are views that send intents. The deck never leaves
  the server, and unrevealed track metadata is never sent to any client.
- **Spotify split**: the host authenticates with OAuth (Authorization Code + PKCE) for
  playback (`streaming`, `user-read-playback-state`, `user-modify-playback-state`);
  public playlist metadata is read with an app (client-credentials) token. Tokens live on
  the server and are never sent to any client.
- **Playback engine**: a single module mounted at the app root on the host client. It owns
  the Web Playback SDK player, listens for `turn.playSegment` instructions, seeks to the
  segment start, plays, and pauses at the segment end (at most 10 seconds).
- **Host-only playback data and listen control**: only the host connection receives the
  current track URI and each listen segment (`positionMs`, `durationMs`), one segment at a
  time. Listen 1 is triggered by the server at turn start; listens 2 and 3 are started by
  the host via `host.nextListen`, which is accepted only from the host connection. Player
  clients have no listen command.
- **Listen segments**: picked in `internal/game` with a cryptographic RNG when the host
  starts the next listen. Listen 1 is always position 0; listens 2 and 3 are random starts
  that never repeat an earlier portion (non-overlapping where the song is long enough,
  distinct start positions otherwise).
- **Host display modes**: derived, not stored. `config.mode == dj_only` → always the DJ
  console; otherwise `activePlayerId == host.id` → Player mode, else the DJ console. The
  layouts only render the playback engine's state and never own audio, so switching
  layouts cannot interrupt, restart, or re-seek a listen.
- **Realtime protocol**: JSON envelopes `{ type, payload }` over WebSocket with `requestId`
  acknowledgements. REST is used only for OAuth and room creation.
- **Static serving**: Echo serves the built SPA in production; Vite proxies `/api` and
  `/ws` in development.
- **No database in v1**: sessions, tokens, decks, and timelines are in memory.

## Realtime events

| Direction | Event                 | Payload                                                        |
| --------- | --------------------- | -------------------------------------------------------------- |
| C → S     | `session.join`        | `code`, `nickname`                                             |
| C → S     | `turn.place`          | `turnId`, `gapIndex`                                           |
| C → S     | `host.nextListen`     | `turnId` (host only; starts listen 2 or 3 after the previous listen ends) |
| C → S     | `host.playbackStarted`| `turnId`, `listenIndex` (opens the placement window on listen 1) |
| C → S     | `host.playbackFailed` | `turnId`, `listenIndex` (voids the turn)                       |
| C → S     | `host.next`           | — (skip reveal wait)                                           |
| C → S     | `host.forfeitTurn`    | `turnId` (untimed mode only)                                   |
| C → S     | `host.end`            | —                                                              |
| C → S     | `session.leave`       | —                                                              |
| S → C     | `session.state`       | full snapshot on connect/reconnect                             |
| S → C     | `lobby.updated`       | players, seats, config, deck size                              |
| S → C     | `turn.started`        | `turnId`, `turnNumber`, `activePlayerId`                       |
| S → C     | `turn.playSegment`    | `turnId`, `listenIndex`, `positionMs`, `durationMs` (host connection only, sent as the host starts each listen) |
| S → C     | `turn.listenUpdated`  | `listenIndex`, `listensRemaining`, `playing` (broadcast)       |
| S → C     | `turn.timerStarted`   | `deadline` (null when untimed; sent once listen 1 is confirmed) |
| S → C     | `turn.revealed`       | track (title, artists, year, artwork), result, `gapIndex`, `correctGapIndex`, standings |
| S → C     | `game.ended`          | `winnerIds`, standings, `reason` (`target`, `deck_exhausted`, `players_left`, `host_ended`) |
| S → C     | `session.closed`      | `reason`                                                       |

## Domain model (sketch)

- `Session`: code, host id, state (`lobby|turn|reveal|ended`), config (target cards,
  placement timer, play mode), deck (server only), players, `activePlayerIndex`, current
  turn, timers, last activity.
- `Player`: id, nickname, isHost, competing (false for a DJ-only host), seat, timeline,
  connection state, reconnect deadline.
- `Track` (server only until revealed): uri, title, artists, album, year, artwork URL,
  duration.
- `StartingCard`: year (no song attached).
- `Turn`: id, number, active player id, track, `listenSegments` (the portions used so far),
  phase (`listening|placed`), placement (gap index and correctness), result
  (`correct|wrong|timeout|forfeited|void`).

## Requirements

Game rules, edge cases, and screens are defined in [instructions.md](./instructions.md).
The list below is the system-level checklist for the implementation.

### Functional

1. Host signs in with Spotify via OAuth (Authorization Code + PKCE). Tokens stay on the
   server and are never sent to any client. Setup shows Premium, DRM, and playback-device
   status.
2. Host creates a room from a public playlist URL/URI/ID. Playlists with fewer than 20
   playable tracks are rejected with a clear message.
3. Game config: target cards 5–15 (default 10), placement timer off or 15–90s (default
   45s), and play mode (host plays, default; or DJ only). All three are set before the
   game starts and locked once it begins.
4. The lobby updates in real time: players join with a room code and unique nickname, and
   see seats, config, and deck size. The host can start once 2 competing players are
   present (2 guests in DJ-only mode).
5. On start, the server snapshots the playlist, filters playable tracks (title, artist,
   release year, playable URI, at least 10s long), and shuffles them into a deck that
   never leaves the server.
6. The server deals each competing player a public starting card containing only a release
   year sampled from the playlist's playable tracks, using distinct years whenever
   possible. In DJ-only mode the host receives no starting card.
7. Turn order starts with the oldest starting year (ties: earliest joined) and continues in
   seat order, among competing players only.
8. At turn start the server instructs the host device to play listen 1: the first 10
   seconds of the next song from the start. Confirming playback opens the placement window.
9. The host can start listens 2 and 3 from the DJ controls, one at a time, after the
   previous listen ends. Listen requests are made in person: players have no listen button;
   the active player asks the DJ, and only the host connection can trigger listens after
   listen 1. The server chooses each random 10-second portion of the same song, never
   repeats a previous portion (non-overlapping where the song allows), and sends only that
   segment to the host device when the listen starts.
10. Every listen is capped at 10 seconds. Playback stops at the end of the segment, on
    placement, or at the deadline. In timed mode the host can start a next listen only
    while at least 10s remain in the window.
11. The active player places the song in one gap of their timeline. The server validates
    the gap against the adjacent cards' years (inclusive); the first placement is final.
12. Timed mode: no placement by the deadline is a miss. Untimed mode: no deadline, and the
    host can forfeit the active player's turn (miss).
13. Every placement ends in a reveal to all players with title, artists, year, artwork,
    result, chosen gap, and correct gap. It auto-advances after 5s or when the host skips it.
14. A correct placement inserts the card into the active player's timeline in year order;
    wrong, timeout, and forfeit discard it. Timelines, card counts, turn order, and listen
    stage are visible to all players.
15. Reaching the target ends the game immediately after the reveal. If the deck is empty at
    the start of a turn, the game ends and the most cards wins (tie: shared win).
16. A playback failure voids the turn: the track is discarded unseen and a new turn starts
    with the next track.
17. The host screen switches automatically between Player mode (the host's own turn, in
    host-plays mode) and the DJ console (all other turns, and every turn in DJ-only mode).
    The music player in both modes shows anonymised song data only; unrevealed title,
    artists, album, artwork, and year are never sent to any client, and only the host
    connection receives the playback URI and segment.
18. Reconnecting within 60s restores identity, timeline, seat, and the current turn's
    listens. An active-player disconnect pauses the turn for up to 60s then forfeits it; a
    host disconnect pauses the whole game.
19. Players can leave; they are removed from turn order and standings. With fewer than 2
    competing players left, the game ends and the remaining player wins. The host can end
    the session at any time.
20. In host-plays mode the host takes turns and places songs like any other player; in
    DJ-only mode the host never takes a turn and is not in the standings. In both modes the
    host controls Play next listen, Next (skip reveal wait), Forfeit turn (untimed mode),
    and End session.
21. Guests need no account, no install, and no Spotify login.

### Non-functional

- **Latency**: placement acknowledgement p95 under 150ms in-region; a listen started by the
  host becomes audible on the host device within 500ms p95 (excluding Spotify buffering);
  turn and reveal events reach every client within 300ms.
- **Scale (v1)**: 20 concurrent rooms × 10 players on one instance, all state in memory.
  A restart drops sessions, which is acceptable for v1.
- **Reliability**: socket drops do not lose timelines; reconnection resumes the game at the
  right point; mode switches on the host never interrupt audio.
- **Accessibility**: gaps and controls operable by keyboard, AA contrast, states conveyed by
  text and shape, not color alone; reduced-motion support.
- **Privacy**: guests are anonymous; only nicknames and game state are stored, in memory,
  and purged when the session ends or goes idle.
- **Security**: server-side input validation, join throttling per IP, OAuth `state` check,
  no tokens, deck contents, listen segments, or unrevealed track data in non-host
  payloads, and room-code enumeration throttled. The server, not the client, chooses random
  listen portions and validates every placement and listen command; only the host
  connection may start listens 2 and 3.
- **Browsers**: latest Chrome, Edge, Firefox, and Safari. The host needs DRM/Widevine
  support; Chrome/Edge are recommended.

## Constraints & risks

1. **Audio is host-only.** Spotify's Web Playback SDK plays on the host's signed-in device.
   Guests cannot stream the audio to their own phones, so all players must hear the host's
   speaker. This is a same-room/party game in v1.
2. **Spotify Premium is required for the host**, with the `streaming`,
   `user-read-playback-state`, and `user-modify-playback-state` scopes.
3. **The host can see the current answer.** Only the current track's URI is sent to the
   host device at turn start and listen segments are sent one at a time, but the host
   device needs the URI to play and could inspect it. The Spotify app and OS media controls
   on the host device may also display the playing track. The UI stays anonymised; this is
   accepted as a trust-based limitation. Groups that want a neutral DJ can use the DJ-only
   play mode.
4. **The host tab must stay open.** Playback stops if the host closes the tab, signs out, or
   starts Spotify on another device. The setup and DJ screens must surface device and DRM
   status and every playback failure.
5. **Playlist reads.** Public playlists are read with an app (client-credentials) token.
   Private playlists and liked songs need per-user authorization and are v2.
6. **Release-year accuracy.** The year comes from the track's album release date.
   Compilations, remasters, and deluxe editions can report a later year than the original
   release; skipping compilation albums (`album_type = compilation`) reduces the problem,
   and the rest is accepted as a known data caveat.
7. **Short 10-second bursts need tight playback control.** Pausing exactly at segment end
   and seeking to random offsets have some latency on the host device; the reveal must
   never wait on audio, and playback stops immediately on placement or timeout.
8. **Deprecated endpoints.** No audio-features, audio-analysis, or recommendations are
   needed; everything comes from playlist items and track metadata.
9. **Spotify Development Mode** caps authorized users at 25, but only hosts authorize, so
   guest traffic is unaffected. Production requires an extended quota review.
10. **Turn-based pacing.** With P players, each player acts once every P turns and the rest
    watch. The waiting screen and DJ console must stay informative (active player's
    timeline, listen stage, then reveal) to keep spectators engaged.
11. **Untimed mode can stall** on an idle player, so the host can forfeit a stalled turn.
12. **Preview clips are not a fallback.** `preview_url` is missing for many tracks and
    cannot be relied on for playback.

## Out of scope for v1

Hitster tokens (skip, challenge, buy, earn), Cooperative mode, Pro/Expert modes (the first
planned addition, described in
[instructions.md](./instructions.md#next-after-v1-proexpert-bonus-guesses)), individual
audio per player, private playlists and liked songs, full-song playback, re-listening
beyond the 3 listens, accounts and match history, chat or emotes, public matchmaking,
tournaments, other music providers, native apps, internationalization.
