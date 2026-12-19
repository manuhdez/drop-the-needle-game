export type PlayMode = 'host_plays' | 'dj_only';
export type GameMode = 'original' | 'pro' | 'expert' | 'coop';
export type RoomPhase =
  | 'lobby'
  | 'starting'
  | 'listen'
  | 'place'
  | 'challenge'
  | 'reveal'
  | 'standings'
  | 'ended';

export type ListenStatus = 'pending' | 'playing' | 'ended';

export interface Track {
  id: string;
  title: string;
  artist: string;
  album?: string;
  year: number;
  durationMs: number;
  artworkUrl?: string;
}

export interface TimelineCard {
  id: string;
  year: number;
  title: string;
  artist: string;
  isStarting?: boolean;
  addedThisRound?: boolean;
}

export interface GameConfig {
  targetCards: number;
  placementTimerSec: number | null;
  playMode: PlayMode;
  gameMode: GameMode;
  playlistName: string;
  playlistUrl: string;
  playlistImageUrl?: string;
  deckSize: number;
}

export interface PlayerView {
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

export interface TurnChallengeView {
  playerId: string;
  nickname: string;
  gapIndex: number;
}

export interface HostPlaybackView {
  turnId: string;
  listenIndex: number;
  trackUri: string;
  positionMs: number;
  durationMs: number;
  listenStatus: ListenStatus;
  listenEndsAt: number;
}

export interface TurnView {
  id?: string;
  listenIndex: number;
  maxListens: number;
  listenStatus?: ListenStatus;
  listenEndsAt: number;
  timerDeadline: number | null;
  challengeDeadline?: number | null;
  clipDurationSec: number;
  placementGap: number | null;
  challenges: TurnChallengeView[];
  declinedPlayerIds: string[];
  hostPlayback?: HostPlaybackView | null;
}

export interface RevealView {
  track: Track;
  activePlayerId: string;
  activeNickname: string;
  activeCorrect: boolean;
  chosenGap: number | null;
  correctGap: number;
  outcome: 'kept' | 'missed' | 'stolen' | 'timeout';
  nameBonus: boolean;
  challengerId: string | null;
  challengerNickname: string | null;
  challengerGap: number | null;
  challengerCorrect: boolean;
  activeCardCount: number;
  challengerCardCount: number | null;
  insertedCardId: string | null;
  stolenIntoPlayerId: string | null;
}

export interface RoomSnapshot {
  code: string;
  phase: RoomPhase;
  config: GameConfig;
  hostId: string;
  viewerId: string | null;
  serverNow: number;
  players: PlayerView[];
  turnOrder: string[];
  activePlayerId: string | null;
  turnNumber: number;
  deckSize: number;
  turn: TurnView | null;
  reveal: RevealView | null;
  winnerIds: string[];
  endReason: 'target' | 'deck_exhausted' | 'host_ended' | null;
}

export interface DefaultPlaylist {
  id: string;
  name: string;
  url: string;
  isDefault?: boolean;
}

export interface SpotifyStatus {
  connected: boolean;
  displayName?: string;
  product?: string;
  /** `null` means Spotify did not report the subscription tier; use the SDK. */
  premium?: boolean | null;
  scopesOk?: boolean;
}

export interface SpotifyPlaybackToken {
  accessToken: string;
  expiresAt: number;
}

export interface PlaylistInspection {
  id: string;
  url?: string;
  name: string;
  description?: string;
  imageUrl?: string;
  totalTracks: number;
  playableCount: number;
}

export interface CreateRoomInput {
  nickname: string;
  config: {
    targetCards: number;
    placementTimerSec: number | null;
    playMode: PlayMode;
    gameMode: GameMode;
    playlistUrl: string;
  };
}

export interface CreateRoomResult {
  code: string;
  playerId: string;
}

export interface JoinRoomInput {
  code: string;
  nickname: string;
}

export interface JoinRoomResult {
  code: string;
  playerId: string;
}

export interface BuyCardResult {
  card: TimelineCard;
  snapshot: RoomSnapshot;
}

export interface RoomActionInput {
  code: string;
  playerId: string;
}

export interface SubmitPlacementInput extends RoomActionInput {
  gapIndex: number;
  guess?: string;
}

export interface ChallengeInput extends RoomActionInput {
  gapIndex: number;
}

export interface PlaybackInput extends RoomActionInput {
  turnId: string;
  listenIndex: number;
  deviceId?: string;
}

export interface PlaybackTarget {
  turnId: string;
  listenIndex: number;
  trackUri: string;
  positionMs: number;
  durationMs: number;
  listenStatus: ListenStatus;
  listenEndsAt: number;
}

export interface ApiErrorShape {
  code: string;
  message: string;
}

export const ROOM_CODE_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
