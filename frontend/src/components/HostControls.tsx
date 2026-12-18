import { useTranslation } from 'react-i18next';
import { Button, Tag } from './ui';
import { errorMessage } from '../lib/api';
import { useServerNow } from './MysteryPlayer';
import { useNextListen } from '../lib/queries';
import { useSpotifyPlayer } from '../spotify/SpotifyPlayerProvider';
import type { RoomSnapshot } from '../types/game';

export function HostControls({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const { ready, error, activate } = useSpotifyPlayer();
  const nextListen = useNextListen();
  const now = useServerNow(snapshot.serverNow, 500);
  const turn = snapshot.turn;
  if (!turn) return null;

  const status = turn.listenStatus ?? 'pending';
  const remainingListens = turn.listenIndex < turn.maxListens;
  const timedRemaining = turn.timerDeadline ? turn.timerDeadline - now : null;
  const enoughTime = timedRemaining === null || timedRemaining >= 10_000;
  const canNext = status === 'ended' && remainingListens && enoughTime && !nextListen.isPending;

  const statusLabel =
    status === 'pending'
      ? t('hostControls.statusPending')
      : status === 'playing'
        ? t('hostControls.statusPlaying', { index: turn.listenIndex, max: turn.maxListens })
        : t('hostControls.statusEnded', { index: turn.listenIndex, max: turn.maxListens });

  const hint =
    status !== 'ended'
      ? t('hostControls.hintWait')
      : !remainingListens
        ? t('hostControls.hintNoMore')
        : !enoughTime
          ? t('hostControls.hintTime')
          : t('hostControls.hintReady');

  const handleNext = () => {
    if (!canNext) return;
    activate();
    nextListen.mutate({ code: snapshot.code, playerId: viewerId });
  };

  return (
    <section className="panel panel--lavender" style={{ gap: 8 }}>
      <div className="result-row">
        <span className="eyebrow eyebrow--ink">{t('hostControls.title')}</span>
        <Tag color={ready ? 'green' : error ? 'outline' : 'white'}>
          {error
            ? t('hostControls.deviceError')
            : ready
              ? t('hostControls.deviceReady')
              : t('hostControls.deviceWait')}
        </Tag>
      </div>
      <span className="body-sm">{statusLabel}</span>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
        <Button variant="secondary" onClick={handleNext} disabled={!canNext}>
          {nextListen.isPending ? t('hostControls.starting') : t('hostControls.nextListen')}
        </Button>
        <Button variant="secondary" onClick={activate} disabled={!ready}>
          {t('common:enableAudio')}
        </Button>
      </div>
      {nextListen.isError && (
        <p className="form-error" role="alert">
          {errorMessage(nextListen.error)}
        </p>
      )}
      {!nextListen.isError && <span className="field__hint">{hint}</span>}
    </section>
  );
}
