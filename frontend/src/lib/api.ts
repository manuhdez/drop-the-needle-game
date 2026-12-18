import type {
  ApiErrorShape,
  BuyCardResult,
  ChallengeInput,
  CreateRoomInput,
  CreateRoomResult,
  DefaultPlaylist,
  JoinRoomInput,
  JoinRoomResult,
  PlaybackInput,
  PlaybackTarget,
  PlaylistInspection,
  RoomActionInput,
  RoomSnapshot,
  SpotifyPlaybackToken,
  SpotifyStatus,
  SubmitPlacementInput,
} from '../types/game';
import i18n from '../i18n';
import * as mockServer from './mockServer';

/** Backend API base URL, e.g. `/api` or `https://api.example.com/api`. */
const API_BASE = (import.meta.env.VITE_API_BASE_URL?.trim() || '/api').replace(/\/+$/, '');

/** Use the in-browser mock server instead of the real backend. */
const USE_MOCK = import.meta.env.VITE_USE_MOCK === 'true';

/** True when the in-browser demo server is active (Spotify playback is unavailable). */
export const isMockMode = USE_MOCK;

export class ApiError extends Error {
  code: string;

  constructor(code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
  }
}

export { ApiError as MockApiError };

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });

  if (!response.ok) {
    let body: Partial<ApiErrorShape> | null = null;
    try {
      body = (await response.json()) as Partial<ApiErrorShape>;
    } catch {
      body = null;
    }
    throw new ApiError(
      body?.code ?? 'request_failed',
      body?.message ?? `Request failed with status ${response.status}.`,
    );
  }

  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

function post<T>(path: string, body: unknown): Promise<T> {
  return request<T>(path, { method: 'POST', body: JSON.stringify(body) });
}

function roomPath(code: string, action?: string): string {
  const base = `/rooms/${encodeURIComponent(code)}`;
  return action ? `${base}/${action}` : base;
}

const httpApi = {
  getDefaultPlaylists: () => request<DefaultPlaylist[]>('/playlists/defaults'),
  createRoom: (input: CreateRoomInput) =>
    post<CreateRoomResult>('/rooms', input),
  joinRoom: (input: JoinRoomInput) =>
    post<JoinRoomResult>(roomPath(input.code, 'join'), input),
  getRoom: (code: string, viewerId: string | null) => {
    const query = viewerId ? `?viewerId=${encodeURIComponent(viewerId)}` : '';
    return request<RoomSnapshot>(`${roomPath(code)}${query}`);
  },
  startGame: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'start'), input),
  readyPlayer: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'ready'), input),
  moveToPlace: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'move-to-place'), input),
  submitPlacement: (input: SubmitPlacementInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'placement'), input),
  challengeTurn: (input: ChallengeInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'challenge'), input),
  declineChallenge: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'decline-challenge'), input),
  advanceFromReveal: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'advance-from-reveal'), input),
  nextTurn: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'next-turn'), input),
  skipSong: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'skip'), input),
  buyCard: (input: RoomActionInput) =>
    post<BuyCardResult>(roomPath(input.code, 'buy'), input),
  playAgain: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'play-again'), input),
  backToLobby: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'back-to-lobby'), input),
  leaveRoom: async (input: RoomActionInput) => {
    await post<void>(roomPath(input.code, 'leave'), input);
    return null;
  },
  getSpotifyStatus: () => request<SpotifyStatus>('/auth/spotify/status'),
  disconnectSpotify: async () => {
    await post<void>('/auth/spotify/disconnect', {});
    return null;
  },
  getSpotifyPlaybackToken: () => request<SpotifyPlaybackToken>('/auth/spotify/playback-token'),
  inspectPlaylist: (playlistUrl: string) =>
    post<PlaylistInspection>('/spotify/playlists/inspect', { url: playlistUrl }),
  registerPlaybackDevice: async (input: PlaybackInput) => {
    await post<void>(roomPath(input.code, 'playback/device'), input);
    return null;
  },
  playTrack: (input: PlaybackInput) =>
    post<PlaybackTarget>(roomPath(input.code, 'playback/play'), input),
  pauseTrack: async (input: PlaybackInput) => {
    await post<void>(roomPath(input.code, 'playback/pause'), input);
    return null;
  },
  playbackStarted: (input: PlaybackInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'playback-started'), input),
  playbackFailed: (input: PlaybackInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'playback-failed'), input),
  nextListen: (input: RoomActionInput) =>
    post<RoomSnapshot>(roomPath(input.code, 'next-listen'), input),
};

export function spotifyLoginUrl(returnTo = '/host'): string {
  return `${API_BASE}/auth/spotify/login?returnTo=${encodeURIComponent(returnTo)}`;
}

const mockApi: typeof httpApi = {
  getDefaultPlaylists: () => mockServer.getDefaultPlaylists(),
  createRoom: (input) => mockServer.createRoom(input),
  joinRoom: (input) => mockServer.joinRoom(input),
  getRoom: (code, viewerId) => mockServer.getRoom(code, viewerId),
  startGame: (input) => mockServer.startGame(input),
  readyPlayer: (input) => mockServer.readyPlayer(input),
  moveToPlace: (input) => mockServer.moveToPlace(input),
  submitPlacement: (input) => mockServer.submitPlacement(input),
  challengeTurn: (input) => mockServer.challengeTurn(input),
  declineChallenge: (input) => mockServer.declineChallenge(input),
  advanceFromReveal: (input) => mockServer.advanceFromReveal(input),
  nextTurn: (input) => mockServer.nextTurn(input),
  skipSong: (input) => mockServer.skipSong(input),
  buyCard: (input) => mockServer.buyCard(input),
  playAgain: (input) => mockServer.playAgain(input),
  backToLobby: (input) => mockServer.backToLobby(input),
  leaveRoom: async (input) => {
    await mockServer.leaveRoom(input);
    return null;
  },
  getSpotifyStatus: async () => ({
    connected: true,
    displayName: 'Mock host',
    product: 'premium',
    premium: true,
    scopesOk: true,
  }),
  disconnectSpotify: async () => null,
  getSpotifyPlaybackToken: async () => ({ accessToken: 'mock-token', expiresAt: Date.now() + 3600_000 }),
  inspectPlaylist: async (playlistUrl) => {
    if (!/spotify\.com\/playlist\/|spotify:playlist:/.test(playlistUrl)) {
      throw new ApiError('invalid_playlist', 'Paste a public Spotify playlist link to continue.');
    }
    return {
      id: 'mock',
      url: playlistUrl,
      name: 'Mock playlist',
      totalTracks: 26,
      playableCount: 26,
    };
  },
  registerPlaybackDevice: async () => null,
  playTrack: async (input) => ({
    turnId: input.turnId,
    listenIndex: input.listenIndex,
    trackUri: 'spotify:track:mock',
    positionMs: 0,
    durationMs: 10_000,
    listenStatus: 'pending',
    listenEndsAt: 0,
  }),
  pauseTrack: async () => null,
  playbackStarted: (input) => mockServer.getRoom(input.code, input.playerId),
  playbackFailed: (input) => mockServer.getRoom(input.code, input.playerId),
  nextListen: (input) => mockServer.nextListen(input),
};

/**
 * Client boundary for the game server.
 *
 * By default calls the real backend at `VITE_API_BASE_URL` (through the Vite
 * proxy in development). Set `VITE_USE_MOCK=true` to use the in-browser mock
 * server instead.
 */
export const api: typeof httpApi = USE_MOCK ? mockApi : httpApi;

export function errorMessage(error: unknown): string {
  const fallback = i18n.t('errors:request_failed');
  if (!error) return fallback;
  const code =
    typeof error === 'object' && 'code' in error && typeof (error as { code: unknown }).code === 'string'
      ? (error as { code: string }).code
      : null;
  if (code) {
    return i18n.t(`errors:${code}`, {
      defaultValue: error instanceof Error ? error.message : fallback,
    });
  }
  if (error instanceof Error) return error.message;
  return fallback;
}
