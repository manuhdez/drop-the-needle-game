import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ScreenIntro,
  Tag,
} from '../components/ui';
import { errorMessage } from '../lib/api';
import { useCreateRoom } from '../lib/queries';
import { getLastNickname, rememberNickname, setSession } from '../lib/session';
import type { GameMode, PlayMode } from '../types/game';

const DEFAULT_PLAYLIST =
  import.meta.env.VITE_DEFAULT_PLAYLIST_URL?.trim() ||
  'https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M';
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

export function HostSetupPage() {
  const { t } = useTranslation(['host', 'common']);
  const navigate = useNavigate();
  const [nickname, setNickname] = useState(() => getLastNickname() || 'Kai');
  const [playlistUrl, setPlaylistUrl] = useState(DEFAULT_PLAYLIST);
  const [targetCards, setTargetCards] = useState(10);
  const [placementTimerSec, setPlacementTimerSec] = useState<number | null>(45);
  const [playMode, setPlayMode] = useState<PlayMode>('host_plays');
  const [gameMode, setGameMode] = useState<GameMode>('original');

  const createRoom = useCreateRoom({
    onSuccess: ({ code, playerId }) => {
      rememberNickname(nickname.trim());
      setSession({ code, playerId });
      navigate(`/room/${code}`);
    },
  });

  const playlistValid = useMemo(
    () => /spotify\.com\/playlist\/|spotify:playlist:/.test(playlistUrl.trim()),
    [playlistUrl],
  );
  const nicknameValid = nickname.trim().length >= 2 && nickname.trim().length <= 16;

  const handleSubmit = () => {
    if (!nicknameValid || !playlistValid || createRoom.isPending) return;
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
            <span className="label-lg">{t('playlist')}</span>
            <Tag color="green">{t('premiumReady')}</Tag>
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
          {playlistValid ? (
            <div className="inline-note inline-note--green">{t('playlistValid')}</div>
          ) : (
            <p className="field__hint">{t('playlistHint')}</p>
          )}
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
          disabled={!nicknameValid || !playlistValid || createRoom.isPending}
        >
          {createRoom.isPending ? t('creatingRoom') : t('createRoom')}
        </Button>
        <p className="helper">{t('helper')}</p>
      </div>
      <HomeIndicator />
    </div>
  );
}
