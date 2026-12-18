import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ListenStatus } from '../types/game';

export function formatTime(ms: number) {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
}

export function useNow(intervalMs = 250) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(id);
  }, [intervalMs]);
  return now;
}

/**
 * Returns a ticking clock aligned to the server's `serverNow` timestamps so
 * countdowns do not assume the client clock matches the server clock.
 */
export function useServerNow(serverNow?: number, intervalMs = 250) {
  const localNow = useNow(intervalMs);
  const lastServerRef = useRef<number | undefined>(undefined);
  const offsetRef = useRef(0);
  if (serverNow !== undefined && serverNow !== lastServerRef.current) {
    lastServerRef.current = serverNow;
    offsetRef.current = serverNow - Date.now();
  }
  return localNow + offsetRef.current;
}

const WAVE_BARS = [
  4, 10, 6, 14, 9, 18, 12, 22, 15, 26, 19, 12, 24, 18, 10, 28, 20, 14, 24, 30, 16, 22, 12, 18, 8, 14,
  6, 10, 5,
];

export function MysteryPlayer({
  listenIndex,
  maxListens = 3,
  listenStatus,
  listenEndsAt,
  timerDeadline,
  clipDurationSec = 10,
  serverNow,
  now: externalNow,
  compact = false,
}: {
  listenIndex: number;
  maxListens?: number;
  listenStatus?: ListenStatus;
  listenEndsAt: number;
  timerDeadline: number | null;
  clipDurationSec?: number;
  serverNow?: number;
  now?: number;
  compact?: boolean;
}) {
  const { t } = useTranslation('game');
  const localNow = useServerNow(serverNow);
  const now = externalNow ?? localNow;
  const listenRemaining = listenEndsAt - now;
  const effectiveStatus: ListenStatus =
    listenStatus ?? (listenEndsAt > 0 && listenRemaining > 0 ? 'playing' : 'ended');
  const pending = effectiveStatus === 'pending';
  const playing = effectiveStatus === 'playing' && listenRemaining > 0;
  const timerRemaining = timerDeadline ? timerDeadline - now : null;
  const displayRemaining = pending
    ? 0
    : playing
      ? listenRemaining
      : timerDeadline
        ? (timerRemaining ?? 0)
        : 0;
  const clipElapsed =
    effectiveStatus === 'playing'
      ? Math.min(clipDurationSec, Math.max(0, clipDurationSec - listenRemaining / 1000))
      : effectiveStatus === 'ended' && listenEndsAt > 0
        ? clipDurationSec
        : 0;
  const clipPct = (clipElapsed / clipDurationSec) * 100;

  return (
    <section className="mystery-player" aria-live="off">
      <div className="mystery-player__top">
        <span className="eyebrow eyebrow--lime">
          {pending
            ? t('mysteryPlayer.pending')
            : playing
              ? t('mysteryPlayer.nowPlaying', { index: listenIndex, max: maxListens })
              : t('mysteryPlayer.clipEnded', { index: listenIndex, max: maxListens })}
        </span>
        {!compact && (
          <span className="mystery-player__time" aria-label={t('mysteryPlayer.timeRemaining')}>
            {pending
              ? '—'
              : formatTime(timerDeadline ? (timerRemaining ?? 0) : displayRemaining)}
          </span>
        )}
      </div>

      <div
        className={`mystery-player__wave ${playing ? 'mystery-player__wave--playing' : ''}`}
        aria-hidden="true"
      >
        {WAVE_BARS.map((height, index) => (
          <span
            key={index}
            className={`mystery-player__bar ${playing ? '' : 'mystery-player__bar--paused'}`}
            style={{
              height: compact ? Math.max(4, height * 0.6) : height,
              animationDelay: `${(index % 7) * 90}ms`,
            }}
          />
        ))}
      </div>

      <div className="mystery-player__clip-track" aria-hidden="true">
        <div className="mystery-player__clip-fill" style={{ width: `${playing ? clipPct : 100}%` }} />
      </div>

      <div className="mystery-player__bottom">
        <span className="body-md" style={{ color: '#d6dac8', fontWeight: 500 }}>
          {playing ? t('mysteryPlayer.timeLeft') : t('mysteryPlayer.mysterySong')}
        </span>
        <span className="mono-sm" style={{ color: '#d6dac8' }}>
          {t('mysteryPlayer.clipLength', { seconds: clipDurationSec })}
        </span>
      </div>
    </section>
  );
}
