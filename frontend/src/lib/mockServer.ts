import { BOT_PLAYERS } from './mockData';
import { TRACKS } from './mockData';
import { CHALLENGE_MODE_ENABLED, TOKEN_SHOP_ENABLED } from './features';
import {
  ROOM_CODE_ALPHABET,
  type ChallengeInput,
  type CreateRoomInput,
  type CreateRoomResult,
  type DefaultPlaylist,
  type GameConfig,
  type JoinRoomInput,
  type JoinRoomResult,
  type ListenStatus,
  type PlayerView,
  type RevealView,
  type RoomActionInput,
  type RoomPhase,
  type RoomSnapshot,
  type SubmitPlacementInput,
  type TimelineCard,
  type Track,
} from '../types/game';

const STORAGE_KEY = 'dtn_mock_rooms_v2';

export class MockApiError extends Error {
  code: string;
  constructor(code: string, message: string) {
    super(message);
    this.code = code;
  }
}

interface InternalPlayer {
  id: string;
  nickname: string;
  isHost: boolean;
  isBot: boolean;
  competing: boolean;
  seat: number;
  tokens: number;
  timeline: TimelineCard[];
  ready: boolean;
}

interface InternalTurn {
  id: string;
  track: Track;
  listenIndex: number;
  listenStatus: ListenStatus;
  listenEndsAt: number;
  timerDeadline: number | null;
  placement: { gapIndex: number; correct: boolean; nameBonus: boolean } | null;
  challenges: { playerId: string; gapIndex: number }[];
  declined: string[];
  challengeDeadline: number | null;
}

interface InternalRoom {
  code: string;
  hostId: string;
  config: GameConfig;
  phase: RoomPhase;
  players: InternalPlayer[];
  turnOrder: string[];
  activeIndex: number;
  turnNumber: number;
  deck: Track[];
  turn: InternalTurn | null;
  revealState: RevealView | null;
  pendingWinnerIds: string[];
  winnerIds: string[];
  endReason: RoomSnapshot['endReason'];
  botActAt: number | null;
  lastActivity: number;
}

type RoomStore = Record<string, InternalRoom>;

function loadRooms(): RoomStore {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    return JSON.parse(raw) as RoomStore;
  } catch {
    return {};
  }
}

function saveRooms(rooms: RoomStore) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(rooms));
  } catch {
    // Storage can be unavailable (private mode); in-memory still works per request.
  }
}

function uid(prefix: string) {
  return `${prefix}_${Math.random().toString(36).slice(2, 9)}`;
}

function randomCode() {
  let out = '';
  for (let i = 0; i < 5; i++) {
    out += ROOM_CODE_ALPHABET[Math.floor(Math.random() * ROOM_CODE_ALPHABET.length)];
  }
  return out;
}

function shuffle<T>(items: T[]): T[] {
  const arr = [...items];
  for (let i = arr.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [arr[i], arr[j]] = [arr[j], arr[i]];
  }
  return arr;
}

function delay(ms = 140 + Math.random() * 120) {
  return new Promise<void>((resolve) => setTimeout(resolve, ms));
}

async function respond<T>(fn: () => T): Promise<T> {
  await delay();
  return fn();
}

function normalize(value: string) {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ' ')
    .trim();
}

function guessMatches(guess: string | undefined, track: Track) {
  if (!guess) return false;
  const normalized = normalize(guess);
  if (!normalized) return false;
  return normalized.includes(normalize(track.title)) && normalized.includes(normalize(track.artist));
}

function validateNickname(nickname: string) {
  const trimmed = nickname.trim();
  if (trimmed.length < 2 || trimmed.length > 16) {
    throw new MockApiError('invalid_nickname', 'Nicknames must be 2–16 characters.');
  }
  return trimmed;
}

function getRoomOrThrow(rooms: RoomStore, code: string) {
  const normalizedCode = code.trim().toUpperCase();
  const room = rooms[normalizedCode];
  if (!room) {
    throw new MockApiError('room_not_found', 'That room code does not exist.');
  }
  return room;
}

function getPlayerOrThrow(room: InternalRoom, playerId: string) {
  const player = room.players.find((p) => p.id === playerId);
  if (!player) {
    throw new MockApiError('player_not_found', 'You are not part of this room.');
  }
  return player;
}

function competingPlayers(room: InternalRoom) {
  return room.turnOrder
    .map((id) => room.players.find((p) => p.id === id))
    .filter((p): p is InternalPlayer => Boolean(p));
}

function playerName(room: InternalRoom, playerId: string) {
  return room.players.find((p) => p.id === playerId)?.nickname ?? 'Player';
}

function isCorrectGap(timeline: TimelineCard[], gapIndex: number, year: number) {
  if (gapIndex < 0 || gapIndex > timeline.length) return false;
  const left = gapIndex > 0 ? timeline[gapIndex - 1] : null;
  const right = gapIndex < timeline.length ? timeline[gapIndex] : null;
  return (!left || left.year <= year) && (!right || year <= right.year);
}

function canonicalCorrectGap(timeline: TimelineCard[], year: number) {
  for (let gap = 0; gap <= timeline.length; gap++) {
    if (isCorrectGap(timeline, gap, year)) return gap;
  }
  return 0;
}

function clearRoundHighlights(room: InternalRoom) {
  for (const player of room.players) {
    for (const card of player.timeline) card.addedThisRound = false;
  }
}

function insertCard(player: InternalPlayer, track: Track, isStarting = false): TimelineCard {
  const card: TimelineCard = {
    id: uid('card'),
    year: track.year,
    title: track.title,
    artist: track.artist,
    isStarting,
    addedThisRound: !isStarting,
  };
  const next = [...player.timeline, card].sort((a, b) => a.year - b.year);
  player.timeline = next;
  return card;
}

function insertStartingCard(player: InternalPlayer, year: number) {
  const card: TimelineCard = {
    id: uid('card'),
    year,
    title: '',
    artist: '',
    isStarting: true,
    addedThisRound: false,
  };
  player.timeline = [...player.timeline, card].sort((a, b) => a.year - b.year);
  return card;
}

function dealStartingCards(room: InternalRoom) {
  // Starting cards are year-only and are not drawn from the deck, matching the
  // real engine: every playable track is shuffled into the deck.
  const years = Array.from(new Set(TRACKS.map((t) => t.year))).sort((a, b) => a - b);
  const yearPool = shuffle(years);
  let yearIndex = 0;
  for (const player of room.players) {
    player.timeline = [];
    player.tokens = 2;
    if (!player.competing || years.length === 0) continue;

    const year =
      yearIndex < yearPool.length
        ? yearPool[yearIndex++]
        : years[Math.floor(Math.random() * years.length)];
    insertStartingCard(player, year);
  }
  room.deck = shuffle(TRACKS);
  room.turn = null;
  room.revealState = null;
  room.winnerIds = [];
  room.pendingWinnerIds = [];
  room.endReason = null;
  room.botActAt = null;
  room.turnNumber = 1;

  const order = room.players
    .filter((p) => p.competing)
    .sort((a, b) => {
      const yearA = a.timeline[0]?.year ?? 0;
      const yearB = b.timeline[0]?.year ?? 0;
      if (yearA !== yearB) return yearA - yearB;
      return a.seat - b.seat;
    });
  room.turnOrder = order.map((p) => p.id);
  room.activeIndex = 0;

  for (const player of room.players) {
    player.ready = player.isBot;
  }
}

function endGameByDeck(room: InternalRoom) {
  const players = competingPlayers(room);
  const maxCards = Math.max(...players.map((p) => p.timeline.length), 0);
  room.winnerIds = players.filter((p) => p.timeline.length === maxCards).map((p) => p.id);
  room.endReason = 'deck_exhausted';
  room.phase = 'ended';
  room.turn = null;
}

function startTurn(room: InternalRoom) {
  if (room.deck.length === 0) {
    endGameByDeck(room);
    return;
  }
  const track = room.deck.shift() as Track;
  const now = Date.now();
  clearRoundHighlights(room);
  room.turn = {
    id: uid('turn'),
    track,
    listenIndex: 1,
    listenStatus: 'playing',
    listenEndsAt: now + 10_000,
    timerDeadline:
      room.config.placementTimerSec !== null
        ? now + room.config.placementTimerSec * 1000
        : null,
    placement: null,
    challenges: [],
    declined: [],
    challengeDeadline: null,
  };
  room.botActAt = null;
  room.phase = 'listen';
  room.revealState = null;
  room.lastActivity = now;
}

function finalizeReveal(room: InternalRoom, timeout = false) {
  const turn = room.turn;
  if (!turn) return;

  const active = getPlayerOrThrow(room, room.turnOrder[room.activeIndex]);
  const track = turn.track;
  const placement = turn.placement;
  const activeCorrect = !timeout && Boolean(placement?.correct);
  const correctGap = canonicalCorrectGap(active.timeline, track.year);

  clearRoundHighlights(room);

  let outcome: RevealView['outcome'] = 'missed';
  let stolenIntoPlayerId: string | null = null;
  let insertedCardId: string | null = null;
  let challengerId: string | null = null;
  let challengerNickname: string | null = null;
  let challengerGap: number | null = null;
  let challengerCorrect = false;

  if (activeCorrect) {
    const card = insertCard(active, track);
    insertedCardId = card.id;
    outcome = 'kept';
  } else {
    if (timeout) {
      outcome = 'timeout';
    }
    const winningChallenge = turn.challenges.find((ch) =>
      isCorrectGap(active.timeline, ch.gapIndex, track.year),
    );
    if (winningChallenge) {
      const challenger = getPlayerOrThrow(room, winningChallenge.playerId);
      const card = insertCard(challenger, track);
      insertedCardId = card.id;
      stolenIntoPlayerId = challenger.id;
      challengerId = challenger.id;
      challengerNickname = challenger.nickname;
      challengerGap = winningChallenge.gapIndex;
      challengerCorrect = true;
      outcome = 'stolen';
    } else {
      const firstChallenge = turn.challenges[0];
      if (firstChallenge) {
        challengerId = firstChallenge.playerId;
        challengerNickname = playerName(room, firstChallenge.playerId);
        challengerGap = firstChallenge.gapIndex;
        challengerCorrect = false;
      }
    }
  }

  const challenger = challengerId ? room.players.find((p) => p.id === challengerId) : null;

  room.revealState = {
    track,
    activePlayerId: active.id,
    activeNickname: active.nickname,
    activeCorrect,
    chosenGap: placement?.gapIndex ?? null,
    correctGap,
    outcome,
    nameBonus: Boolean(placement?.nameBonus),
    challengerId,
    challengerNickname,
    challengerGap,
    challengerCorrect,
    activeCardCount: active.timeline.length,
    challengerCardCount: challenger ? challenger.timeline.length : null,
    insertedCardId,
    stolenIntoPlayerId,
  };

  const pendingWinners: string[] = [];
  if (active.timeline.length >= room.config.targetCards) pendingWinners.push(active.id);
  if (challenger && challenger.timeline.length >= room.config.targetCards) {
    pendingWinners.push(challenger.id);
  }
  room.pendingWinnerIds = pendingWinners;
  room.turn = null;
  room.phase = 'reveal';
  room.lastActivity = Date.now();
}

function tick(room: InternalRoom) {
  const now = Date.now();
  if (room.phase === 'challenge' && room.turn?.challengeDeadline && now >= room.turn.challengeDeadline) {
    finalizeReveal(room);
    return;
  }
  if (
    room.turn &&
    (room.phase === 'listen' || room.phase === 'place') &&
    room.turn.listenStatus === 'playing' &&
    now >= room.turn.listenEndsAt
  ) {
    room.turn.listenStatus = 'ended';
  }
  if (
    (room.phase === 'listen' || room.phase === 'place') &&
    room.turn?.timerDeadline &&
    now >= room.turn.timerDeadline
  ) {
    finalizeReveal(room, true);
    return;
  }

  // Demo bots listen briefly, then pick a gap and submit so a solo host can
  // play through a whole game without other humans in the room.
  const active = room.players.find((p) => p.id === room.turnOrder[room.activeIndex]);
  if (
    active?.isBot &&
    room.turn &&
    (room.phase === 'listen' || room.phase === 'place')
  ) {
    if (room.botActAt === null) {
      room.botActAt = now + 1800;
    }
    if (now >= room.botActAt) {
      if (room.phase === 'listen') {
        room.phase = 'place';
        room.botActAt = now + 1800;
      } else {
        const year = room.turn.track.year;
        const correctGap = canonicalCorrectGap(active.timeline, year);
        let gap = correctGap;
        if (Math.random() > 0.55) {
          const alternatives = Array.from(
            { length: active.timeline.length + 1 },
            (_, index) => index,
          ).filter((index) => index !== correctGap);
          if (alternatives.length > 0) {
            gap = alternatives[Math.floor(Math.random() * alternatives.length)];
          }
        }
        room.turn.placement = {
          gapIndex: gap,
          correct: isCorrectGap(active.timeline, gap, year),
          nameBonus: false,
        };
        room.botActAt = null;
        if (CHALLENGE_MODE_ENABLED) {
          room.turn.challengeDeadline = now + 5000;
          room.turn.challenges = [];
          room.turn.declined = [];
          room.phase = 'challenge';
        } else {
          finalizeReveal(room);
        }
      }
    }
  }
}

function toPlayerView(player: InternalPlayer): PlayerView {
  return {
    id: player.id,
    nickname: player.nickname,
    isHost: player.isHost,
    isBot: player.isBot,
    competing: player.competing,
    seat: player.seat,
    tokens: player.tokens,
    timeline: player.timeline,
    ready: player.ready,
  };
}

function toSnapshot(room: InternalRoom, viewerId: string | null): RoomSnapshot {
  const activePlayerId =
    room.turnOrder.length > 0 && room.phase !== 'ended' && room.phase !== 'lobby'
      ? (room.turnOrder[room.activeIndex] ?? null)
      : null;

  return {
    code: room.code,
    phase: room.phase,
    config: room.config,
    hostId: room.hostId,
    viewerId,
    serverNow: Date.now(),
    players: room.players.map(toPlayerView),
    turnOrder: room.turnOrder,
    activePlayerId,
    turnNumber: room.turnNumber,
    deckSize: room.deck.length,
    turn: room.turn
      ? {
          id: room.turn.id,
          listenIndex: room.turn.listenIndex,
          maxListens: 3,
          listenStatus: room.turn.listenStatus,
          listenEndsAt: room.turn.listenEndsAt,
          timerDeadline: room.turn.timerDeadline,
          challengeDeadline: room.turn.challengeDeadline,
          clipDurationSec: 10,
          placementGap: room.turn.placement?.gapIndex ?? null,
          challenges: room.turn.challenges.map((ch) => ({
            playerId: ch.playerId,
            nickname: playerName(room, ch.playerId),
            gapIndex: ch.gapIndex,
          })),
          declinedPlayerIds: room.turn.declined,
        }
      : null,
    reveal: room.revealState,
    winnerIds: room.winnerIds,
    endReason: room.endReason,
  };
}

function playlistNameFromUrl(url: string) {
  if (!/spotify\.com\/playlist\/|spotify:playlist:/.test(url)) return null;
  return 'Indie & Synth Classics';
}

export async function getDefaultPlaylists(): Promise<DefaultPlaylist[]> {
  return [
    {
      id: 'default',
      name: 'Default playlist',
      url:
        import.meta.env.VITE_DEFAULT_PLAYLIST_URL?.trim() ||
        'https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=32c6d160e7274043',
      isDefault: true,
    },
  ];
}

export async function createRoom(input: CreateRoomInput): Promise<CreateRoomResult> {
  return respond(() => {
    const nickname = validateNickname(input.nickname);
    const playlistName = playlistNameFromUrl(input.config.playlistUrl);
    if (!playlistName) {
      throw new MockApiError(
        'invalid_playlist',
        'Paste a public Spotify playlist link to continue.',
      );
    }
    const rooms = loadRooms();
    let code = randomCode();
    let guard = 0;
    while (rooms[code] && guard < 20) {
      code = randomCode();
      guard++;
    }
    const now = Date.now();
    const host: InternalPlayer = {
      id: uid('p'),
      nickname,
      isHost: true,
      isBot: false,
      competing: input.config.playMode !== 'dj_only',
      seat: 0,
      tokens: 2,
      timeline: [],
      ready: false,
    };
    const bots: InternalPlayer[] = BOT_PLAYERS.map((bot, index) => ({
      id: uid('p'),
      nickname: bot.nickname,
      isHost: false,
      isBot: true,
      competing: true,
      seat: index + 1,
      tokens: 2,
      timeline: [],
      ready: true,
    }));
    const room: InternalRoom = {
      code,
      hostId: host.id,
      config: {
        targetCards: input.config.targetCards,
        placementTimerSec: input.config.placementTimerSec,
        playMode: input.config.playMode,
        gameMode: input.config.gameMode,
        playlistName,
        playlistUrl: input.config.playlistUrl,
        deckSize: TRACKS.length,
      },
      phase: 'lobby',
      players: [host, ...bots],
      turnOrder: [],
      activeIndex: 0,
      turnNumber: 1,
      deck: [],
      turn: null,
      revealState: null,
      pendingWinnerIds: [],
      winnerIds: [],
      endReason: null,
      botActAt: null,
      lastActivity: now,
    };
    rooms[code] = room;
    saveRooms(rooms);
    return { code, playerId: host.id };
  });
}

export async function joinRoom(input: JoinRoomInput): Promise<JoinRoomResult> {
  return respond(() => {
    const rooms = loadRooms();
    const room = getRoomOrThrow(rooms, input.code);
    if (room.phase !== 'lobby') {
      throw new MockApiError('game_in_progress', 'That game has already started.');
    }
    const nickname = validateNickname(input.nickname);
    if (room.players.some((p) => p.nickname.toLowerCase() === nickname.toLowerCase())) {
      throw new MockApiError('nickname_taken', 'That nickname is already taken in this room.');
    }
    const competingCount = room.players.filter((p) => p.competing).length;
    if (competingCount >= 10) {
      throw new MockApiError('room_full', 'This room is full.');
    }
    const player: InternalPlayer = {
      id: uid('p'),
      nickname,
      isHost: false,
      isBot: false,
      competing: true,
      seat: room.players.length,
      tokens: 2,
      timeline: [],
      ready: false,
    };
    room.players.push(player);
    room.lastActivity = Date.now();
    saveRooms(rooms);
    return { code: room.code, playerId: player.id };
  });
}

export async function getRoom(code: string, viewerId: string | null): Promise<RoomSnapshot> {
  return respond(() => {
    const rooms = loadRooms();
    const room = getRoomOrThrow(rooms, code);
    const before = JSON.stringify(room);
    tick(room);
    if (JSON.stringify(room) !== before) saveRooms(rooms);
    return toSnapshot(room, viewerId);
  });
}

function mutateRoom<T>(
  code: string,
  fn: (room: InternalRoom, rooms: RoomStore) => T,
): Promise<T> {
  return respond(() => {
    const rooms = loadRooms();
    const room = getRoomOrThrow(rooms, code);
    tick(room);
    const result = fn(room, rooms);
    room.lastActivity = Date.now();
    saveRooms(rooms);
    return result;
  });
}

export async function startGame(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can start the game.');
    if (room.phase !== 'lobby') throw new MockApiError('invalid_phase', 'The game already started.');
    const competing = room.players.filter((p) => p.competing);
    if (competing.length < 2) {
      throw new MockApiError('not_enough_players', 'At least 2 competing players are needed.');
    }
    dealStartingCards(room);
    room.phase = 'starting';
    if (competingPlayers(room).every((p) => p.ready)) {
      startTurn(room);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function readyPlayer(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (room.phase !== 'starting') throw new MockApiError('invalid_phase', 'Not in the deal phase.');
    if (!player.competing) throw new MockApiError('not_competing', 'You are not playing in this game.');
    player.ready = true;
    const everyoneReady = competingPlayers(room).every((p) => p.ready);
    if (everyoneReady) {
      startTurn(room);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function moveToPlace(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    if (room.phase !== 'listen') throw new MockApiError('invalid_phase', 'Not in listening phase.');
    const activeId = room.turnOrder[room.activeIndex];
    if (activeId !== input.playerId) {
      throw new MockApiError('not_active_player', 'It is not your turn.');
    }
    room.phase = 'place';
    return toSnapshot(room, input.playerId);
  });
}

export async function submitPlacement(input: SubmitPlacementInput) {
  return mutateRoom(input.code, (room) => {
    if (room.phase !== 'place' || !room.turn) {
      throw new MockApiError('invalid_phase', 'Not in placing phase.');
    }
    const activeId = room.turnOrder[room.activeIndex];
    if (activeId !== input.playerId) {
      throw new MockApiError('not_active_player', 'It is not your turn.');
    }
    const active = getPlayerOrThrow(room, input.playerId);
    const turn = room.turn;
    if (
      !Number.isInteger(input.gapIndex) ||
      input.gapIndex < 0 ||
      input.gapIndex > active.timeline.length
    ) {
      throw new MockApiError('invalid_gap', 'Pick a valid gap in your timeline.');
    }
    const correct = isCorrectGap(active.timeline, input.gapIndex, turn.track.year);
    const nameBonus = guessMatches(input.guess, turn.track);
    if (nameBonus) {
      active.tokens = Math.min(5, active.tokens + 1);
    }
    turn.placement = { gapIndex: input.gapIndex, correct, nameBonus };
    room.botActAt = null;
    if (CHALLENGE_MODE_ENABLED) {
      turn.challengeDeadline = Date.now() + 5000;
      turn.challenges = [];
      turn.declined = [];
      room.phase = 'challenge';
    } else {
      finalizeReveal(room);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function challengeTurn(input: ChallengeInput) {
  return mutateRoom(input.code, (room) => {
    if (room.phase !== 'challenge' || !room.turn?.placement) {
      throw new MockApiError('invalid_phase', 'No challenge window is open.');
    }
    const player = getPlayerOrThrow(room, input.playerId);
    const activeId = room.turnOrder[room.activeIndex];
    if (input.playerId === activeId) {
      throw new MockApiError('active_cannot_challenge', 'You cannot challenge your own pick.');
    }
    if (!player.competing) throw new MockApiError('not_competing', 'Only players can challenge.');
    if (player.tokens < 1) throw new MockApiError('no_tokens', 'You need a token to challenge.');
    if (input.gapIndex === room.turn.placement.gapIndex) {
      throw new MockApiError('same_gap', 'Pick a different gap to challenge.');
    }
    if (room.turn.declined.includes(input.playerId)) {
      throw new MockApiError('already_declined', 'You already let this one ride.');
    }
    const existing = room.turn.challenges.find((ch) => ch.playerId === input.playerId);
    if (existing) throw new MockApiError('already_challenged', 'You already challenged this pick.');
    const active = getPlayerOrThrow(room, activeId);
    if (input.gapIndex < 0 || input.gapIndex > active.timeline.length) {
      throw new MockApiError('invalid_gap', 'Pick a valid gap.');
    }
    player.tokens -= 1;
    room.turn.challenges.push({ playerId: input.playerId, gapIndex: input.gapIndex });
    return toSnapshot(room, input.playerId);
  });
}

export async function declineChallenge(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    if (room.phase !== 'challenge' || !room.turn) {
      throw new MockApiError('invalid_phase', 'No challenge window is open.');
    }
    if (!room.turn.declined.includes(input.playerId)) {
      room.turn.declined.push(input.playerId);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function advanceFromReveal(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can advance from the reveal.');
    if (room.phase !== 'reveal') throw new MockApiError('invalid_phase', 'No reveal on screen.');
    if (room.pendingWinnerIds.length > 0) {
      room.winnerIds = room.pendingWinnerIds;
      room.pendingWinnerIds = [];
      room.endReason = 'target';
      room.phase = 'ended';
    } else {
      room.phase = 'standings';
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function nextTurn(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can start the next turn.');
    if (room.phase !== 'standings') throw new MockApiError('invalid_phase', 'Not between turns.');
    if (room.pendingWinnerIds.length > 0) {
      room.winnerIds = room.pendingWinnerIds;
      room.pendingWinnerIds = [];
      room.endReason = 'target';
      room.phase = 'ended';
    } else if (room.deck.length === 0) {
      endGameByDeck(room);
    } else {
      room.activeIndex = (room.activeIndex + 1) % room.turnOrder.length;
      room.turnNumber += 1;
      startTurn(room);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function skipSong(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    if (room.phase !== 'listen' || !room.turn) {
      throw new MockApiError('invalid_phase', 'You can only skip while listening.');
    }
    const activeId = room.turnOrder[room.activeIndex];
    if (activeId !== input.playerId) {
      throw new MockApiError('not_active_player', 'It is not your turn.');
    }
    const player = getPlayerOrThrow(room, input.playerId);
    if (player.tokens < 1) throw new MockApiError('no_tokens', 'You need a token to skip.');
    if (room.deck.length === 0) throw new MockApiError('deck_empty', 'No songs left in the deck.');
    player.tokens -= 1;
    const track = room.deck.shift() as Track;
    const now = Date.now();
    room.turn = {
      id: uid('turn'),
      track,
      listenIndex: 1,
      listenStatus: 'playing',
      listenEndsAt: now + 10_000,
      timerDeadline:
        room.config.placementTimerSec !== null
          ? now + room.config.placementTimerSec * 1000
          : null,
      placement: null,
      challenges: [],
      declined: [],
      challengeDeadline: null,
    };
    return toSnapshot(room, input.playerId);
  });
}

export async function nextListen(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can start the next listen.');
    if (!room.turn || (room.phase !== 'listen' && room.phase !== 'place')) {
      throw new MockApiError('invalid_phase', 'There is no active turn.');
    }
    if (room.turn.listenIndex >= 3) {
      throw new MockApiError('invalid_phase', 'No listens remaining for this track.');
    }
    if (room.turn.listenStatus !== 'ended') {
      throw new MockApiError('invalid_phase', 'Wait for the current listen to finish.');
    }
    if (
      room.turn.timerDeadline &&
      room.turn.timerDeadline - Date.now() < 10_000
    ) {
      throw new MockApiError('invalid_phase', 'Not enough placement time remains.');
    }
    room.turn.listenIndex += 1;
    room.turn.listenStatus = 'playing';
    room.turn.listenEndsAt = Date.now() + 10_000;
    return toSnapshot(room, input.playerId);
  });
}

export async function buyCard(input: RoomActionInput): Promise<{ card: TimelineCard; snapshot: RoomSnapshot }> {
  return mutateRoom(input.code, (room) => {
    if (!TOKEN_SHOP_ENABLED) throw new MockApiError('invalid_phase', 'The token shop is disabled.');
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.competing) throw new MockApiError('not_competing', 'Only players can buy cards.');
    if (!['listen', 'place', 'challenge', 'standings', 'reveal'].includes(room.phase)) {
      throw new MockApiError('invalid_phase', 'Cards cannot be bought right now.');
    }
    if (player.tokens < 3) throw new MockApiError('no_tokens', 'You need 3 tokens to buy a card.');
    if (room.deck.length === 0) throw new MockApiError('deck_empty', 'No songs left in the deck.');
    player.tokens -= 3;
    const track = room.deck.shift() as Track;
    clearRoundHighlights(room);
    const card = insertCard(player, track);
    if (player.timeline.length >= room.config.targetCards) {
      room.winnerIds = [player.id];
      room.endReason = 'target';
      room.phase = 'ended';
      room.turn = null;
    }
    return { card, snapshot: toSnapshot(room, input.playerId) };
  });
}

export async function playAgain(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can restart.');
    if (room.phase !== 'ended') throw new MockApiError('invalid_phase', 'The game is still running.');
    dealStartingCards(room);
    room.phase = 'starting';
    if (competingPlayers(room).every((p) => p.ready)) {
      startTurn(room);
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function backToLobby(input: RoomActionInput) {
  return mutateRoom(input.code, (room) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (!player.isHost) throw new MockApiError('host_only', 'Only the host can return to lobby.');
    room.phase = 'lobby';
    room.turn = null;
    room.revealState = null;
    room.winnerIds = [];
    room.pendingWinnerIds = [];
    room.endReason = null;
    room.turnOrder = [];
    room.activeIndex = 0;
    room.turnNumber = 1;
    room.deck = [];
    room.botActAt = null;
    for (const p of room.players) {
      p.timeline = [];
      p.tokens = 2;
      p.ready = p.isBot;
    }
    return toSnapshot(room, input.playerId);
  });
}

export async function leaveRoom(input: RoomActionInput) {
  return mutateRoom(input.code, (room, rooms) => {
    const player = getPlayerOrThrow(room, input.playerId);
    if (player.isHost) {
      delete rooms[room.code];
      return null;
    }
    room.players = room.players.filter((p) => p.id !== input.playerId);
    room.turnOrder = room.turnOrder.filter((id) => id !== input.playerId);
    if (room.phase !== 'lobby' && room.phase !== 'ended') {
      const remaining = competingPlayers(room);
      if (remaining.length < 2 && remaining[0]) {
        room.winnerIds = [remaining[0].id];
        room.endReason = 'target';
        room.phase = 'ended';
        room.turn = null;
      } else if (room.turnOrder.length > 0) {
        room.activeIndex = room.activeIndex % room.turnOrder.length;
      }
    }
    return null;
  });
}

export async function resetDemoData() {
  localStorage.removeItem(STORAGE_KEY);
}
