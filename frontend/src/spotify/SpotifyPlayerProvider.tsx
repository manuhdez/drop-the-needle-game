import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { api, isMockMode } from '../lib/api';
import { useSpotifyStatus } from '../lib/queries';

interface SpotifyPlayerContextValue {
  ready: boolean;
  deviceId: string | null;
  error: string | null;
  /** Increments whenever the SDK reports a playback/auth/init error. */
  errorVersion: number;
  activate: () => void;
  pause: () => Promise<void>;
}

const SpotifyPlayerContext = createContext<SpotifyPlayerContextValue>({
  ready: false,
  deviceId: null,
  error: null,
  errorVersion: 0,
  activate: () => undefined,
  pause: async () => undefined,
});

export function useSpotifyPlayer() {
  return useContext(SpotifyPlayerContext);
}

function errorCode(error: unknown): string {
  if (
    typeof error === 'object' &&
    error !== null &&
    'code' in error &&
    typeof (error as { code?: unknown }).code === 'string'
  ) {
    const code = (error as { code: string }).code;
    if (code === 'spotify_auth_required' || code === 'spotify_not_premium') {
      return code;
    }
  }
  return 'playback_unavailable';
}

function failureMessage(payload: unknown, fallback: string): string {
  const message =
    typeof payload === 'object' &&
    payload !== null &&
    'message' in payload &&
    typeof (payload as { message?: unknown }).message === 'string'
      ? (payload as { message: string }).message
      : '';
  return message || fallback;
}

export function SpotifyPlayerProvider({ children }: { children: ReactNode }) {
  const statusQuery = useSpotifyStatus();
  const status = statusQuery.data;
  // Spotify no longer reports the subscription tier to development-mode apps,
  // so connect the SDK unless the API explicitly says the account is free. The
  // SDK's account_error event is then the source of truth.
  const shouldConnect = Boolean(
    !isMockMode && status?.connected && status.scopesOk && status.premium !== false,
  );
  const [deviceId, setDeviceId] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errorVersion, setErrorVersion] = useState(0);

  const reportError = useCallback((code: string) => {
    setError(code);
    setErrorVersion((value) => value + 1);
  }, []);
  const playerRef = useRef<SpotifyPlayer | null>(null);

  useEffect(() => {
    if (!shouldConnect) {
      setReady(false);
      setDeviceId(null);
      setError(null);
      return;
    }

    let cancelled = false;
    let player: SpotifyPlayer | null = null;
    let setupStarted = false;

    const setup = () => {
      if (cancelled || setupStarted) return;
      const PlayerCtor = window.Spotify?.Player;
      if (!PlayerCtor) {
        reportError('sdk_unavailable');
        return;
      }
      setupStarted = true;
      setError(null);
      try {
        player = new PlayerCtor({
          name: 'Drop the Needle',
          volume: 1,
          getOAuthToken: (callback) => {
            api
              .getSpotifyPlaybackToken()
              .then((token) => callback(token.accessToken))
              .catch((err: unknown) => reportError(errorCode(err)));
          },
        });
        playerRef.current = player;
        player.addListener('ready', (payload) => {
          const data = payload as { device_id?: string } | undefined;
          if (!data?.device_id) return;
          setDeviceId(data.device_id);
          setReady(true);
          setError(null);
        });
        player.addListener('not_ready', () => {
          setReady(false);
          setDeviceId(null);
        });
        const handleFailure = (payload: unknown) => {
          const message = failureMessage(payload, 'playback_unavailable');
          setError(message);
          setErrorVersion((value) => value + 1);
        };
        player.addListener('initialization_error', handleFailure);
        player.addListener('authentication_error', handleFailure);
        // The SDK emits account_error when the account cannot play protected
        // content, which is the authoritative non-Premium signal.
        player.addListener('account_error', () => {
          setError('spotify_not_premium');
          setErrorVersion((value) => value + 1);
        });
        player.addListener('playback_error', handleFailure);
        player
          .connect()
          .then((connected) => {
            if (!cancelled && !connected) reportError('playback_unavailable');
          })
          .catch(() => {
            if (!cancelled) reportError('playback_unavailable');
          });
      } catch {
        reportError('playback_unavailable');
      }
    };

    const previousSdkReady = window.onSpotifyWebPlaybackSDKReady;
    if (window.Spotify) {
      setup();
    } else {
      window.onSpotifyWebPlaybackSDKReady = () => {
        previousSdkReady?.();
        setup();
      };
    }

    return () => {
      cancelled = true;
      if (window.onSpotifyWebPlaybackSDKReady !== previousSdkReady) {
        window.onSpotifyWebPlaybackSDKReady = previousSdkReady;
      }
      if (player) {
        player.disconnect();
      }
      playerRef.current = null;
      setReady(false);
      setDeviceId(null);
    };
  }, [shouldConnect, reportError]);

  // Mobile browsers restrict autoplay when playback is started by a server
  // command. Spotify recommends unlocking the player's audio element during a
  // user gesture; catch any tap/keypress while the player is ready.
  useEffect(() => {
    if (!ready) return;
    const unlock = () => {
      playerRef.current?.activateElement().catch(() => undefined);
    };
    window.addEventListener('pointerdown', unlock, { capture: true });
    window.addEventListener('touchstart', unlock, { capture: true, passive: true });
    window.addEventListener('keydown', unlock, { capture: true });
    return () => {
      window.removeEventListener('pointerdown', unlock, { capture: true });
      window.removeEventListener('touchstart', unlock, { capture: true });
      window.removeEventListener('keydown', unlock, { capture: true });
    };
  }, [ready]);

  const activate = useCallback(() => {
    playerRef.current?.activateElement().catch(() => undefined);
  }, []);

  const pause = useCallback(async () => {
    try {
      await playerRef.current?.pause();
    } catch {
      // Player not initialized or already stopped.
    }
  }, []);

  const value = useMemo<SpotifyPlayerContextValue>(
    () => ({ ready, deviceId, error, errorVersion, activate, pause }),
    [ready, deviceId, error, errorVersion, activate, pause],
  );

  return (
    <SpotifyPlayerContext.Provider value={value}>{children}</SpotifyPlayerContext.Provider>
  );
}
