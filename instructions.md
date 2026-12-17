# Drop the Needle — Game Instructions

A real-time multiplayer music timeline game inspired by Hitster. Players take turns
listening to short snippets of a song and placing it into their own timeline in
release-year order. Place it right and the card stays; place it wrong and it is gone. The
first player to build a timeline of 10 cards wins.

This file covers the game mechanics, rules, screens, and the original Hitster reference.
The technical documentation (architecture, protocol, requirements) lives in
[README.md](./README.md).

> Status: design draft. No implementation yet.

## Concept

- **Host / DJ**: creates the room from a public Spotify playlist, keeps the host tab open
  so their device plays the songs, and controls the session. By default the host plays like
  everyone else; the room can instead be set to **DJ only**, where the host runs the music
  and never collects cards.
- **Guests**: join with a 5-character room code and a nickname. No Spotify account needed.
- **Turns**: one player at a time. The host device plays the next song in short bursts:
  first the opening 10 seconds, then up to two more 10-second snippets from random parts
  of the same song, each one started by the host when the active player asks for it in
  person. The active player places the song before, between, or after the cards in their
  own timeline according to its release year. Everyone else listens and watches.
- **Cards are the score**: a correct placement adds the card to the active player's
  timeline; a wrong placement or a timeout discards it. There are no points.
- **Party mode**: audio comes from the host's Spotify playback, so everyone must be able to
  hear the host's device (same room, or a shared call/speaker). This is a hard constraint
  of Spotify playback and the main thing shaping v1 (see
  [Constraints](./README.md#constraints--risks)).

## How a game plays

1. The host opens the app and connects their Spotify account (Premium required).
2. The host pastes a public Spotify playlist link. The app validates it and shows the
   playlist name, cover, and number of playable tracks.
3. The host sets the game config: target cards (default 10), placement timer (default 45s,
   or off), and play mode: **host plays** (default) or **DJ only**.
4. The app creates a room and shows a code (plus a QR/link). 2–10 competing players join:
   in host-plays mode the host is one of them; in DJ-only mode all players are guests.
5. The host starts the game. The playlist is snapshotted. Every competing player is dealt
   a starting card: a random release year taken from the playlist's songs, with no song
   data attached. All playable tracks are shuffled into a server-side deck.
6. The player with the oldest starting year goes first. Turns then follow seat order (the
   order players joined), wrapping around.
7. On a turn the host device automatically plays the first 10 seconds of the next song from
   the start. The active player may place the song at any time, or ask the DJ in person for
   another listen: up to two more listens of at most 10 seconds each, chosen at random from
   other parts of the same song and started by the host. In timed mode the song must be
   placed before the placement timer runs out; in untimed mode there is no deadline and the
   host can forfeit a stalled turn.
8. The card is revealed to everyone: title, artists, year, artwork, and whether the
   placement was right. Right: the card joins the timeline. Wrong: it is discarded.
   Playback stops at placement or timeout.
9. If that card brings the active player to the target, they win after the reveal.
   Otherwise the next player takes their turn.
10. If the deck runs out first, the player with the most cards wins. After the final
    standings the host can start another game in the same room with the same players.

## Turn timeline and listening

**Listening rules**

- Every listen plays **at most 10 seconds**. A player may listen **at most 3 times per
  turn** (30 seconds of audio at most), and each listen is a **different portion of the
  same song**:
  - **Listen 1**: the first 10 seconds from the start of the song.
  - **Listens 2 and 3**: random 10-second portions chosen by the server when the host
    starts them. No portion repeats an earlier one; when the song is long enough, the
    server picks non-overlapping portions. For tracks too short for that, it picks distinct
    start positions.
- One listen runs at a time, and the host can start the next one once the previous one
  ends. **Listen requests are made in person**: the active player asks the DJ, and only the
  host has the control to start listens 2 and 3. Players have no listen button.
- Listen 1 starts automatically when the turn begins. Listens 2 and 3 are optional and
  started only by the host; the active player can place the song after any listen.
- Placing the song stops playback immediately. Audio never continues into the reveal.

`W` is the placement window (timed mode: default 45s, range 15–90s; or off).

| Time                | What happens                                                              |
| ------------------- | ------------------------------------------------------------------------- |
| `0.0s`              | Turn starts. Host device plays listen 1 (first 10s of the song); the placement window opens when playback is confirmed |
| until placed or `W` | Active player places the song at any time, or asks the DJ in person for listen 2 and then listen 3. The host starts each next listen after the previous one ends. Timed mode: a listen can only be started while at least 10s remain in the window |
| at placement or `W` | Playback stops. Reveal: year, title, artists, artwork, result, and the correct gap |
| `+5.0s`             | Next turn starts (the host can skip the wait), or the game ends            |

- While a song is in play it is shown as a hidden "mystery card". Its title, artists,
  album, artwork, and year stay hidden until the reveal.
- **Untimed mode (`W = off`)**: no deadline; the 3-listen cap still applies. The host can
  forfeit a stalled turn (counts as a miss).
- If the host device fails to play a song, the turn is voided: the track is discarded
  unseen and a new turn starts with the next track, with no penalty.

## Rules

### Lobby and joining

- Room codes are 5 characters from an unambiguous alphabet (no `O`, `0`, `I`, `1`),
  case-insensitive.
- Nicknames are 2–16 characters, trimmed, and unique within a room.
- 2–10 competing players per room. In host-plays mode the host counts as one of them; in
  DJ-only mode the host is not a player and all players are guests. Joining closes when
  the game starts; only reconnecting players are accepted mid-game.
- A room lives while its host session is active and is closed after 2 hours without
  activity, when the host ends it, or when the host leaves.
- A disconnected player can rejoin the same room with the same nickname within 60s and
  keeps their timeline, seat, and remaining listens for the current turn.

### Setup

- **Playable track**: a Spotify track item (not a podcast episode or local file) with a
  title, at least one artist, a release year, a playable URI, and a duration of at least
  10 seconds.
- A playlist needs at least 20 playable tracks. The lobby shows the deck size (the number
  of playable tracks).
- **Starting cards**: each competing player is dealt one starting card showing only a
  release year, sampled at random from the release years of the playlist's playable
  tracks. Players get different years whenever the playlist has enough distinct years;
  otherwise years may repeat. A starting card carries no title, artist, or artwork, is not
  drawn from the deck, and is public. It counts toward the target.
- **Target**: 10 cards by default (range 5–15). Because the starting card counts, a player
  needs 9 correct placements to win by default.
- **Placement timer**: 45s by default (range 15–90s), or off. At the default, a full run
  of three listens takes 30s, leaving 15s to decide.
- **Play mode**: set before the game starts and locked once it begins.
  - **Host plays** (default): the host has a starting card, takes turns, and appears in the
    standings.
  - **DJ only**: the host stays on the DJ console for the whole game, gets no starting
    card, has no timeline, never takes a turn, and is not in the standings.
- **Turn order**: the oldest starting year goes first (ties: earliest joined), then seat
  order, wrapping around. Only competing players take turns.

### Placing a song

- The active player chooses one gap in their own timeline: before the first card, between
  two adjacent cards, or after the last card.
- **Correct placement**: a gap is correct if and only if the song's year falls between the
  years of the cards on either side of the gap, inclusive. End gaps have only one side.
- **Same-year rule**: if the song's year matches a card already in the timeline, placing it
  directly before or directly after that card is correct.
- The active player can place at any time while the window is open. The first placement is
  final.
- **Miss**: a wrong gap, a timeout, or a forfeited turn discards the card. The timeline is
  unchanged.

### Winning

- The first player to reach the target number of cards wins immediately after that turn's
  reveal.
- If the deck is empty when a new turn would start, the game ends: the player with the most
  cards wins. A tie for most cards is a shared win.
- If all but one competing player leave, the game ends and the remaining player wins.

### Disconnects and leaving

- **Active player disconnects**: playback stops and the turn pauses for up to 60s. If they
  do not return, the turn is forfeited (miss) and play continues. Listen 1 still counts as
  used if it was already played.
- **Host disconnects**: the whole game pauses until the host reconnects or the room expires.
- **Voluntary leave**: the player is removed from turn order and standings and their
  timeline is discarded. Leaving on your own turn forfeits the turn.
- **Host ends the session**: everyone returns to the landing screen with a message.

## Screens

| Screen        | Audience      | Contents                                                              |
| ------------- | ------------- | --------------------------------------------------------------------- |
| Landing       | all           | "Host a game" / "Join a game"                                         |
| Spotify setup | host          | Connect Spotify; Premium, DRM, and playback-device status             |
| Playlist setup | host         | Playlist URL input, validation result, target cards, placement timer, play mode (host plays / DJ only) |
| Lobby         | all           | Room code + QR/link, players and seat order, config, deck size, start; host also sees Spotify readiness |
| Your turn     | active player | Mystery song player (listen `x` of 3, progress of the current 10s segment, listens left with a note to ask the DJ in person for another), timeline with tappable gaps, timer. No listen button |
| Waiting       | other players | Active player's name and timeline (read-only), listen stage, your own timeline and card count |
| Host display  | host          | Player mode or DJ console depending on the play mode and whose turn it is (see below) |
| Reveal        | all           | Title, artists, year, artwork; right/wrong; chosen gap vs. correct gap; standings |
| Game over     | all           | Winner, final standings by cards, "play again"                        |
| Errors        | all           | Invalid/expired room, nickname taken, room full, game in progress, playlist too small, playback failure |

Guest screens are mobile-first (≥360px). Host setup and DJ controls are designed for
desktop/laptop.

### Host display modes

The host screen is the only device that plays audio, and it has two layouts. It switches
automatically based on the play mode and whose turn it is; there is no manual toggle.

| Host mode       | When                                   | What the host sees                                                       |
| --------------- | -------------------------------------- | ------------------------------------------------------------------------ |
| **DJ console**  | Every turn in DJ-only mode; someone else's turn in host-plays mode; and during the lobby | Music player panel with **anonymised song data**: "Mystery song", listen stage (`Listen 2 of 3`), progress of the current 10s segment, playing/paused state. No title, artists, album, artwork, or year. Beside it: the active player's name and read-only timeline, standings, and DJ controls: **Play next listen** (enabled once the current listen ends, while listens remain, and in timed mode only with at least 10s left), Next during the reveal, Forfeit turn in untimed mode, End session. |
| **Player mode** | The host's own turn (host-plays mode only) | The guest turn view: mystery song player, timeline with tappable gaps, timer, no listen button. The host's DJ controls, including **Play next listen**, stay available in a compact strip. |
| **Reveal**      | After any placement, timeout, or forfeit | Full-screen reveal overlay on top of either mode; auto-dismisses after 5s or via Next. |

- **DJ-only mode**: the host stays on the DJ console for the whole game.
- **Host-plays mode**: the screen shows Player mode on the host's own turn and switches
  back to the DJ console for everyone else's turn, with a short crossfade.
- Switching layouts never interrupts the song: the current listen keeps playing across a
  switch.
- During the host's own turn the host starts any additional listens from the DJ controls
  strip. The player turn view itself has no listen button, for the host or for guests.
- **Anonymised song data**: a song in play is always shown as "Mystery song" with its
  listen stage and segment progress. Its title, artists, album, artwork, and year are only
  shown at the reveal. (The host's Spotify app or device media controls may still show what
  is playing; the host is trusted not to use that.)

## Original Hitster rules (reference)

Summary of the published Jumbo rules, kept here because the game adapts them (sources:
the official Hitster how-to-play pages and published rule summaries).

- **Players**: 2–10, individually or in teams, ages 16+, about 30 minutes.
- **Cards**: one side has a QR code; the other has the song's title, artist, and release year.
- **Setup**: each player takes 1 card and lays it face up with the year showing; this starts
  their timeline. The rest of the deck sits in the middle, QR side up. A DJ is chosen, who
  scans cards and still plays. Each player starts with 2 tokens (optional, max 5).
- **First player**: everyone draws a card; the oldest year starts, then play goes clockwise.
- **A turn**: the DJ draws and scans the top card and the song plays. The active player
  places the card in their own timeline, before, between, or after existing cards, without
  seeing its year. Then they flip it: correct spot keeps the card, wrong spot discards it.
- **Same year**: if the new card's year matches a card in the timeline, placing it directly
  before or after that card is correct.
- **Hitster tokens**: pay 1 to skip a song you don't know (the DJ draws a new card); pay 1
  to shout "Hitster!" and challenge another player's placement (if you are right, the card
  goes into your timeline; the token is spent either way); pay 3 to buy a card from the
  deck straight into your timeline, at any time; earn 1 token by naming the title and artist
  on your turn, even if the placement is wrong. Spent tokens return to the box.
- **Modes**: Original (place correctly, 2 starting tokens, earn via naming), Pro (also name
  artist and title to keep or steal a card; 5 tokens, no earning), Expert (also the exact
  year; 3 tokens, no earning), Cooperative (one shared timeline and 5 shared tokens; lose a
  token per mistake; place 10 cards before tokens run out).
- **Winner**: the first player or team with 10 correctly placed cards.

### What the digital game keeps and changes

| Hitster                                         | Drop the Needle v1                                    |
| ----------------------------------------------- | ----------------------------------------------------- |
| Turn-based, one active player                   | Same                                                   |
| Private timeline per player                     | Same                                                   |
| Starting card is a real card, face up           | Starting card is a random release year from the playlist, no song attached |
| Oldest starting card goes first                 | Same (seats follow join order)                         |
| DJ scans cards and also plays                   | Host device is the DJ and also plays; a DJ-only mode can be configured before the game |
| Song plays in full until the player decides     | At most 3 listens of 10s each: opening 10s, then two random portions started by the host |
| Correct keeps the card, wrong discards it       | Same                                                   |
| Same-year rule                                  | Same                                                   |
| Tokens (skip, challenge, buy, earn)             | Out of v1                                              |
| Pro, Expert, Cooperative modes                  | Out of v1; Pro/Expert bonus guesses are the first planned addition ([next after v1](#next-after-v1-proexpert-bonus-guesses)) |
| First to 10 cards                               | Same; target configurable 5–15                         |

## Next after v1: Pro/Expert bonus guesses

The first addition planned after v1 is a Pro/Expert layer built on the same game loop:

- Only after a **correct** placement, the active player gets a bonus guess: they pick the
  song's **title** or the **artist** from a list of **4 options** (the real answer plus 3
  distractors taken from the playlist).
- A correct bonus guess earns **extra points** on top of keeping the card. A wrong
  placement gets no bonus guess.
- Because the bonus guess is about the title or artist, the turn's reveal is held until
  after the bonus guess is made.
- Still to define when this is designed: how Pro and Expert differ (for example, one
  4-option guess versus both a title and an artist guess), how many points a bonus guess is
  worth, and how bonus points count toward the result of a card-based game (for example as
  a tie-breaker or as separate bonus standings).
