import { useTranslation } from 'react-i18next';
import {
  AppHeader,
  HomeIndicator,
  ProgressSegments,
  ScreenIntro,
  Tag,
  TokenChip,
} from '../../components/ui';
import { formatTime, useServerNow } from '../../components/MysteryPlayer';
import { HostControls } from '../../components/HostControls';
import { Timeline } from '../../components/Timeline';
import { CHALLENGE_MODE_ENABLED } from '../../lib/features';
import type { RoomSnapshot } from '../../types/game';

export function WaitingPage({
  snapshot,
  viewerId,
  phase,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
  phase: 'listen' | 'place';
}) {
  const { t } = useTranslation(['game', 'common']);
  const now = useServerNow(snapshot.serverNow, 500);
  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const active = snapshot.players.find((p) => p.id === snapshot.activePlayerId);
  const turn = snapshot.turn;
  if (!viewer || !active || !turn) return null;

  const target = snapshot.config.targetCards;
  const isPendingListen = phase === 'listen' && turn.listenStatus === 'pending';
  const timerRemaining = turn.timerDeadline ? turn.timerDeadline - now : turn.listenEndsAt - now;
  const stageLabel =
    phase === 'listen'
      ? t('waiting.stageListen', { index: turn.listenIndex, max: turn.maxListens })
      : t('waiting.stagePlace');

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('waiting.title', { name: active.nickname })}
        right={<Tag color="sage">{t('common:waiting')}</Tag>}
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={phase === 'listen' ? t('waiting.eyebrowListen') : t('waiting.eyebrowPlace')}
          title={t('waiting.heading')}
          subtitle={
            phase === 'listen'
              ? t('waiting.subtitleListen', { name: active.nickname })
              : t('waiting.subtitlePlace', { name: active.nickname })
          }
        />

        <section className="challenge-timer">
          <span className="challenge-timer__label">
            <span className="eyebrow eyebrow--lime">{t('waiting.mysterySong')}</span>
            <span className="challenge-timer__sub">{stageLabel}</span>
          </span>
          <span className="challenge-timer__time">
            {isPendingListen
              ? '—'
              : formatTime(turn.timerDeadline ? timerRemaining : Math.max(0, timerRemaining))}
          </span>
        </section>

        {viewer.isHost && <HostControls snapshot={snapshot} viewerId={viewerId} />}

        <div className="stack stack--gap-6">
          <span className="timeline-label">
            {t('common:playerTimeline', {
              name: active.nickname.toUpperCase(),
              filled: active.timeline.length,
              total: target,
            })}
          </span>
          <Timeline cards={active.timeline} />
        </div>

        <section className="panel panel--sage">
          <div className="result-row">
            <span className="eyebrow">
              {t('common:yourTimeline', {
                filled: viewer.timeline.length,
                total: target,
              })}
            </span>
            <TokenChip tokens={viewer.tokens} compact />
          </div>
          <ProgressSegments total={target} filled={viewer.timeline.length} />
        </section>
      </main>

      <div className="bottom-actions">
        <p className="helper">
          {CHALLENGE_MODE_ENABLED ? t('waiting.helperChallenge') : t('waiting.helper')}
        </p>
      </div>
      <HomeIndicator />
    </div>
  );
}
