import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ScreenIntro,
  Tag,
} from '../components/ui';
import { api, errorMessage, isMockMode, spotifyLoginUrl } from '../lib/api';
import { useCreateRoom, useSpotifyStatus } from '../lib/queries';
import { getLastNickname, rememberNickname, setSession } from '../lib/session';
import { useSpotifyPlayer } from '../spotify/SpotifyPlayerProvider';
import type { GameMode, PlaylistInspection, PlayMode } from '../types/game';

const DRAFT_KEY = 'dtn_host_draft_v1';
const DEFAULT_PLAYLIST =
  import.meta.env.VITE_DEFAULT_PLAYLIST_URL?.trim() ||
  'https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL';
const targetOptions = [8, 10, 12];
const timerOptions: { labelKey: string; value: number | null }[] = [
  { labelKey: 'timerOff', value: null },
  { labelKey: 'timer30', value: 30 },
  { labelKey: 'timer45', value: 45 },
  { labelKey: 'timer60', value: 60 },
];
const playModes: { labelKey: string; value: PlayMode }[] = [
  { labelKey: 'hostPlays', value: 'host_plays' },
  { labelKey: 'djOnly', value: 'dj_only' },
];
const gameModes: { labelKey: string; value: GameMode; disabled?: boolean }[] = [
  { labelKey: 'original', value: 'original' },
  { labelKey: 'pro', value: 'pro', disabled: true },
  { labelKey: 'expert', value: 'expert', disabled: true },
  { labelKey: 'coop', value: 'coop', disabled: true },
];

function looksLikePlaylistUrl(value: string) {
  return /spotify\.com\/(?:intl-[a-z-]+\/)?playlist\/|spotify:playlist:/.test(value.trim());
}

interface HostDraft {
  nickname?: string;
  playlistUrl?: string;
  targetCards?: number;
  placementTimerSec?: number | null;
  playMode?: PlayMode;
  gameMode?: GameMode;
}

function readDraft(): HostDraft {
  try {
    const raw = sessionStorage.getItem(DRAFT_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as HostDraft;
    if (!parsed || typeof parsed !== 'object') return {};
    return parsed;
  } catch {
    return {};
  }
}

export function HostSetupPage() {
  const { t } = useTranslation(['host', 'common', 'errors']);
  const navigate = useNavigate();
  const [initialDraft] = useState<HostDraft>(() => readDraft());
  const [nickname, setNickname] = useState(
    () => initialDraft.nickname?.trim() || getLastNickname() || 'Kai',
  );
  const [playlistUrl, setPlaylistUrl] = useState(
    () => initialDraft.playlistUrl?.trim() || DEFAULT_PLAYLIST,
  );
  const [targetCards, setTargetCards] = useState(() =>
    targetOptions.includes(initialDraft.targetCards ?? -1)
      ? (initialDraft.targetCards as number)
      : 10,
  );
  const [placementTimerSec, setPlacementTimerSec] = useState<number | null>(() =>
    timerOptions.some((option) => option.value === initialDraft.placementTimerSec)
      ? (initialDraft.placementTimerSec ?? null)
      : 45,
  );
  const [playMode, setPlayMode] = useState<PlayMode>(() =>
    playModes.some((mode) => mode.value === initialDraft.playMode)
      ? (initialDraft.playMode as PlayMode)
      : 'host_plays',
  );
  const [gameMode, setGameMode] = useState<GameMode>(() =>
    gameModes.some((mode) => mode.value === initialDraft.gameMode && !mode.disabled)
      ? (initialDraft.gameMode as GameMode)
      : 'original',
  );

  const [callbackError, setCallbackError] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('spotifyError');
  });
  const [inspected, setInspected] = useState<PlaylistInspection | null>(null);
  const [inspectedUrl, setInspectedUrl] = useState('');
  const [inspectError, setInspectError] = useState<Error | null>(null);
  const [inspectLoading, setInspectLoading] = useState(false);
  const [disconnecting, setDisconnecting] = useState(false);
  const inspectSeq = useRef(0);

  const statusQuery = useSpotifyStatus();
  const status = statusQuery.data;
  const spotifyPlayer = useSpotifyPlayer();

  useEffect(() => {
    try {
      sessionStorage.setItem(
        DRAFT_KEY,
        JSON.stringify({
          nickname: nickname.trim(),
          playlistUrl: playlistUrl.trim(),
          targetCards,
          placementTimerSec,
          playMode,
          gameMode,
        }),
      );
    } catch {
      // Draft persistence is best-effort.
    }
  }, [nickname, playlistUrl, targetCards, placementTimerSec, playMode, gameMode]);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.has('spotify') || params.has('spotifyError')) {
      navigate('/host', { replace: true });
    }
  }, [navigate]);

  useEffect(() => {
    const trimmed = playlistUrl.trim();
    inspectSeq.current += 1;
    const seq = inspectSeq.current;
    setInspected(null);
    setInspectedUrl('');
    setInspectError(null);
    if (!looksLikePlaylistUrl(trimmed)) {
      setInspectLoading(false);
      return;
    }
    setInspectLoading(true);
    const timer = window.setTimeout(() => {
      api
        .inspectPlaylist(trimmed)
        .then((result) => {
          if (inspectSeq.current !== seq) return;
          setInspected(result);
          setInspectedUrl(trimmed);
          setInspectLoading(false);
        })
        .catch((error: unknown) => {
          if (inspectSeq.current !== seq) return;
          setInspectError(error instanceof Error ? error : new Error('inspect_failed'));
          setInspectLoading(false);
        });
    }, 400);
    return () => window.clearTimeout(timer);
  }, [playlistUrl]);

  const createRoom = useCreateRoom({
    onSuccess: ({ code, playerId }) => {
      rememberNickname(nickname.trim());
      setSession({ code, playerId });
      navigate(`/room/${code}`);
    },
  });

  const playlistValid = looksLikePlaylistUrl(playlistUrl);
  const nicknameValid = nickname.trim().length >= 2 && nickname.trim().length <= 16;
  const scopesOk = status?.scopesOk === true;
  // Spotify stopped returning the subscription tier to development-mode apps,
  // so premium is tri-state: false = explicitly free, true = confirmed, null =
  // unknown and left to the playback SDK (account_error vs ready).
  const premiumMissing =
    status?.premium === false || spotifyPlayer.error === 'spotify_not_premium';
  const premiumConfirmed = status?.premium === true || spotifyPlayer.ready;
  const premiumChecking =
    Boolean(status?.connected) &&
    scopesOk &&
    status?.premium == null &&
    !premiumMissing &&
    !premiumConfirmed;
  const spotifyReady = Boolean(status?.connected && scopesOk && !premiumMissing);
  const playlistReady = Boolean(
    inspected &&
      inspectedUrl === playlistUrl.trim() &&
      inspected.playableCount >= 20 &&
      !inspectLoading,
  );

  const handleConnect = () => {
    setCallbackError(null);
    spotifyPlayer.activate();
    try {
      sessionStorage.setItem(
        DRAFT_KEY,
        JSON.stringify({
          nickname: nickname.trim(),
          playlistUrl: playlistUrl.trim(),
          targetCards,
          placementTimerSec,
          playMode,
          gameMode,
        }),
      );
    } catch {
      // Draft persistence is best-effort.
    }
    window.location.assign(spotifyLoginUrl('/host'));
  };

  const handleDisconnect = async () => {
    if (disconnecting) return;
    setDisconnecting(true);
    try {
      await api.disconnectSpotify();
      await statusQuery.refetch();
    } finally {
      setDisconnecting(false);
    }
  };

  const handleSubmit = () => {
    if (!nicknameValid || !spotifyReady || !playlistReady || createRoom.isPending) return;
    createRoom.mutate({
      nickname: nickname.trim(),
      config: {
        targetCards,
        placementTimerSec,
        playMode,
        gameMode,
        playlistUrl: playlistUrl.trim(),
      },
    });
  };

  const callbackErrorMessage = callbackError
    ? t(`errors:${callbackError}`, {
        defaultValue: t('errors:spotify_auth_required'),
      })
    : null;

  return (
    <div className="screen">
      <AppHeader
        title={t('header')}
        backTo="/"
        right={<Tag color="lavender">{t('common:host')}</Tag>}
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={t('eyebrow')}
          title={t('title')}
          subtitle={t('subtitle')}
        />

        <div className="field">
          <label className="label" htmlFor="host-nickname">
            {t('nickname')}
          </label>
          <input
            id="host-nickname"
            className="input"
            value={nickname}
            onChange={(event) => setNickname(event.target.value)}
            maxLength={16}
            placeholder="Kai"
            autoComplete="off"
          />
          <span className="field__hint">{t('nicknameHint')}</span>
        </div>

        <section className="settings-card">
          <div className="result-row">
            <span className="label-lg">{t('spotifyAccount')}</span>
            <Tag
              color={
                !status?.connected
                  ? 'white'
                  : premiumMissing || !scopesOk
                    ? 'outline'
                    : premiumChecking
                      ? 'white'
                      : 'green'
              }
            >
              {!status?.connected
                ? t('notConnected')
                : premiumMissing || !scopesOk
                  ? t('notPremium')
                  : premiumChecking
                    ? t('premiumChecking')
                    : t('premiumReady')}
            </Tag>
          </div>
          {statusQuery.isLoading ? (
            <p className="field__hint">{t('checkingSpotify')}</p>
          ) : status?.connected ? (
            <>
              <p className="body-sm">
                {t('connectedAs', { name: status.displayName ?? 'Spotify' })}
              </p>
              {premiumMissing && (
                <p className="form-error" role="alert">
                  {t('premiumRequired')}
                </p>
              )}
              {!scopesOk && (
                <p className="form-error" role="alert">
                  {t('scopesRequired')}
                </p>
              )}
              <Button variant="secondary" onClick={handleDisconnect} disabled={disconnecting}>
                {disconnecting ? t('disconnecting') : t('disconnectSpotify')}
              </Button>
            </>
          ) : (
            <>
              <p className="field__hint">{t('spotifyConnectHint')}</p>
              <Button variant="primary" onClick={handleConnect}>
                {t('connectSpotify')}
              </Button>
            </>
          )}
          {callbackErrorMessage && (
            <p className="form-error" role="alert">
              {callbackErrorMessage}
            </p>
          )}
          {statusQuery.isError && (
            <p className="form-error" role="alert">
              {errorMessage(statusQuery.error)}
            </p>
          )}
        </section>

        <section className="settings-card">
          <div className="result-row">
            <span className="label-lg">{t('playback')}</span>
            {isMockMode ? (
              <Tag color="outline">{t('demoMode')}</Tag>
            ) : !status?.connected ? (
              <Tag color="white">{t('deviceNeedsSpotify')}</Tag>
            ) : spotifyPlayer.drmSupported === false ? (
              <Tag color="outline">{t('deviceUnsupported')}</Tag>
            ) : spotifyPlayer.error ? (
              <Tag color="outline">{t('deviceError')}</Tag>
            ) : spotifyPlayer.ready && spotifyPlayer.deviceId ? (
              <Tag color="green">{t('deviceReady')}</Tag>
            ) : (
              <Tag color="white">{t('deviceConnecting')}</Tag>
            )}
          </div>
          {isMockMode ? (
            <p className="field__hint">{t('demoPlaybackUnsupported')}</p>
          ) : !status?.connected || premiumMissing || !scopesOk ? (
            <p className="field__hint">{t('playbackConnectHint')}</p>
          ) : spotifyPlayer.drmSupported === false ? (
            <p className="form-error" role="alert">
              {t('browserUnsupported')}
            </p>
          ) : (
            <>
              {spotifyPlayer.error && (
                <p className="form-error" role="alert">
                  {t(`errors:${spotifyPlayer.error}`, {
                    defaultValue: spotifyPlayer.error,
                  })}
                </p>
              )}
              <p className="field__hint">
                {spotifyPlayer.ready ? t('deviceReadyHint') : t('deviceConnectingHint')}
              </p>
              <Button
                variant="secondary"
                onClick={() => spotifyPlayer.activate()}
                disabled={!spotifyPlayer.ready}
              >
                {t('enableAudio')}
              </Button>
            </>
          )}
        </section>

        <section className="settings-card">
          <div className="result-row">
            <span className="label-lg">{t('playlist')}</span>
            {playlistReady && inspected && (
              <Tag color="green">{t('playableTracks', { count: inspected.playableCount })}</Tag>
            )}
          </div>
          <input
            className="input input--compact"
            value={playlistUrl}
            onChange={(event) => setPlaylistUrl(event.target.value)}
            placeholder={t('playlistPlaceholder')}
            aria-label={t('playlistAria')}
            autoComplete="off"
            spellCheck={false}
          />
          {!playlistValid && <p className="field__hint">{t('playlistHint')}</p>}
          {playlistValid && inspectLoading && (
            <p className="field__hint">{t('inspectingPlaylist')}</p>
          )}
          {playlistValid && !inspectLoading && inspectError && (
            <p className="form-error" role="alert">
              {errorMessage(inspectError)}
            </p>
          )}
          {playlistReady && inspected && !inspectLoading && (
            <div style={{ display: 'flex', gap: 12, alignItems: 'center' }}>
              {inspected.imageUrl && (
                <img
                  src={inspected.imageUrl}
                  alt=""
                  style={{ width: 64, height: 64, borderRadius: 8, objectFit: 'cover' }}
                />
              )}
              <div style={{ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }}>
                <span className="title-md" style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                  {inspected.name}
                </span>
                <span className="body-sm">
                  {t('playlistSummary', {
                    playable: inspected.playableCount,
                    total: inspected.totalTracks,
                  })}
                </span>
              </div>
            </div>
          )}
          <p className="field__hint">{t('playlistHint')}</p>
        </section>

        <section className="settings-card">
          <div className="stack stack--gap-6">
            <span className="label-lg">{t('cardsToWin')}</span>
            <div className="choice-group" role="radiogroup" aria-label={t('cardsToWin')}>
              {targetOptions.map((count) => (
                <button
                  key={count}
                  type="button"
                  role="radio"
                  aria-checked={targetCards === count}
                  className={`choice ${targetCards === count ? 'choice--selected' : ''}`}
                  onClick={() => setTargetCards(count)}
                >
                  {count}
                </button>
              ))}
            </div>
          </div>

          <div className="stack stack--gap-6">
            <span className="label-lg">{t('placementTimer')}</span>
            <div className="choice-group" style={{ ['--cols' as string]: 4 }} role="radiogroup" aria-label={t('placementTimer')}>
              {timerOptions.map((option) => (
                <button
                  key={option.labelKey}
                  type="button"
                  role="radio"
                  aria-checked={placementTimerSec === option.value}
                  className={`choice ${placementTimerSec === option.value ? 'choice--selected' : ''}`}
                  onClick={() => setPlacementTimerSec(option.value)}
                >
                  {t(option.labelKey)}
                </button>
              ))}
            </div>
          </div>

          <div className="stack stack--gap-6">
            <span className="label-lg">{t('playMode')}</span>
            <div className="choice-group" style={{ ['--cols' as string]: 2 }} role="radiogroup" aria-label={t('playMode')}>
              {playModes.map((mode) => (
                <button
                  key={mode.value}
                  type="button"
                  role="radio"
                  aria-checked={playMode === mode.value}
                  className={`choice ${playMode === mode.value ? 'choice--selected' : ''}`}
                  onClick={() => setPlayMode(mode.value)}
                >
                  {t(mode.labelKey)}
                </button>
              ))}
            </div>
            <p className="field__hint">
              {playMode === 'host_plays' ? t('hostPlaysHint') : t('djOnlyHint')}
            </p>
          </div>

          <div className="stack stack--gap-6">
            <span className="label-lg">{t('gameMode')}</span>
            <div className="choice-group" style={{ ['--cols' as string]: 2 }} role="radiogroup" aria-label={t('gameMode')}>
              {gameModes.map((mode) => (
                <button
                  key={mode.value}
                  type="button"
                  role="radio"
                  aria-checked={gameMode === mode.value}
                  disabled={mode.disabled}
                  title={mode.disabled ? t('comingSoon') : undefined}
                  className={`choice ${gameMode === mode.value ? 'choice--selected' : ''}`}
                  onClick={() => setGameMode(mode.value)}
                >
                  {t(mode.labelKey)}
                </button>
              ))}
            </div>
            <p className="field__hint">{t('gameModeHint')}</p>
          </div>
        </section>
      </main>

      <div className="bottom-actions">
        {createRoom.isError && (
          <p className="form-error" role="alert">
            {errorMessage(createRoom.error)}
          </p>
        )}
        <Button
          variant="primary"
          withArrow
          onClick={handleSubmit}
          disabled={!nicknameValid || !spotifyReady || !playlistReady || createRoom.isPending}
        >
          {createRoom.isPending ? t('creatingRoom') : t('createRoom')}
        </Button>
        <p className="helper">
          {!status?.connected
            ? t('connectToHost')
            : premiumMissing
              ? t('premiumRequired')
              : t('helper')}
        </p>
      </div>
      <HomeIndicator />
    </div>
  );
}
