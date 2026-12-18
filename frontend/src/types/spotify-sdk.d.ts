interface SpotifyImage {
  url: string;
  height?: number;
  width?: number;
}

interface SpotifyPlaybackTrack {
  id?: string | null;
  uri?: string;
  name?: string;
  artists?: Array<{ name?: string }>;
  album?: {
    name?: string;
    images?: SpotifyImage[];
  };
}

interface SpotifyPlayerState {
  paused: boolean;
  position: number;
  duration: number;
  track_window: {
    current_track?: SpotifyPlaybackTrack | null;
  };
}

interface SpotifyPlayer {
  connect(): Promise<boolean>;
  disconnect(): void;
  pause(): Promise<void>;
  resume(): Promise<void>;
  activateElement(): Promise<void>;
  addListener(event: string, callback: (payload: unknown) => void): boolean;
  removeListener(event: string, callback?: (payload: unknown) => void): boolean;
}

interface SpotifyPlayerOptions {
  name: string;
  getOAuthToken: (callback: (token: string) => void) => void;
  volume?: number;
}

interface SpotifySdk {
  Player: new (options: SpotifyPlayerOptions) => SpotifyPlayer;
}

interface Window {
  Spotify?: SpotifySdk;
  onSpotifyWebPlaybackSDKReady?: () => void;
}
