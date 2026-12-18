import { Fragment, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ScreenIntro,
  Tag,
} from '../../components/ui';
import { formatTime, useNow } from '../../components/MysteryPlayer';
import { TimelineCard, TimelineGap, TimelineSlot } from '../../components/Timeline';
import { errorMessage } from '../../lib/api';
import { useChallengeTurn, useDeclineChallenge } from '../../lib/queries';
import type { RoomSnapshot } from '../../types/game';

export function ChallengePage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const now = useNow(200);
  const [selectedGap, setSelectedGap] = useState<number | null>(null);
  const challengeTurn = useChallengeTurn();
  const declineChallenge = useDeclineChallenge();

  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const active = snapshot.players.find((p) => p.id === snapshot.activePlayerId);
  const turn = snapshot.turn;
  if (!viewer || !active || !turn) return null;

  const isActive = active.id === viewerId;
  const target = snapshot.config.targetCards;
  // Some server builds omit the absolute challenge deadline. The window is
  // always 5 seconds from when the pick was locked, so fall back to a local
  // countdown started when this screen mounted.
  const fallbackDeadline = useRef(Date.now() + 5000).current;
  const challengeDeadline = turn.challengeDeadline ?? fallbackDeadline;
  const remaining = Math.max(0, challengeDeadline - now);
  const placementGap = turn.placementGap ?? 0;
  const myChallenge = turn.challenges.find((ch) => ch.playerId === viewerId);
  const hasChallenged = Boolean(myChallenge);
  const hasDeclined = turn.declinedPlayerIds.includes(viewerId);
  const canAct = !isActive && viewer.competing && !hasChallenged && !hasDeclined;
  const pending = challengeTurn.isPending || declineChallenge.isPending;
  const tokenUnit =
    viewer.tokens === 1 ? t('challenge.tokenSingular') : t('challenge.tokenPlural');

  if (isActive) {
    return (
      <div className="screen">
        <AppHeader
          indicator
          title={t('challenge.activeTitle')}
          right={<Tag color="white">{t('common:liveGame')}</Tag>}
        />
        <main className="main main--tight">
          <ScreenIntro
            eyebrow={t('challenge.eyebrowPickSaved')}
            title={t('challenge.pickLocked')}
            subtitle={t('challenge.pickSavedSubtitle')}
          />
          <section className="challenge-timer">
            <span className="challenge-timer__label">
              <span className="eyebrow eyebrow--lime">{t('challenge.challengeWindow')}</span>
              <span className="challenge-timer__sub">{t('challenge.deciding')}</span>
            </span>
            <span className="challenge-timer__time">{formatTime(remaining)}</span>
          </section>
          <div className="stack stack--gap-6">
            <span className="timeline-label">
              {t('common:yourTimeline', {
                filled: active.timeline.length,
                total: target,
              })}
            </span>
            <div className="timeline">
              {Array.from({ length: active.timeline.length + 1 }).map((_, gap) => (
                <Fragment key={gap}>
                  {gap === placementGap ? (
                    <TimelineSlot
                      variant="pick"
                      label={t('place.pick')}
                      title={t('place.pickTitle')}
                    />
                  ) : (
                    <TimelineGap label={t('challenge.openGap')} disabled />
                  )}
                  {active.timeline[gap] && <TimelineCard card={active.timeline[gap]} />}
                </Fragment>
              ))}
            </div>
          </div>
        </main>
        <div className="bottom-actions">
          <p className="helper">{t('challenge.revealComing')}</p>
        </div>
        <HomeIndicator />
      </div>
    );
  }

  const handleChallenge = () => {
    if (selectedGap === null || pending) return;
    challengeTurn.mutate(
      { code: snapshot.code, playerId: viewerId, gapIndex: selectedGap },
      { onSuccess: () => setSelectedGap(null) },
    );
  };

  const handleDecline = () => {
    if (pending) return;
    declineChallenge.mutate({ code: snapshot.code, playerId: viewerId });
  };

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('challenge.title', { name: active.nickname })}
        right={
          <Tag color="sage">
            {viewer.isHost ? t('common:host') : t('common:guest')}
          </Tag>
        }
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={t('challenge.eyebrow')}
          title={t('challenge.heading', { name: active.nickname })}
          subtitle={t('challenge.subtitle')}
        />

        <section className="challenge-timer">
          <span className="challenge-timer__label">
            <span className="eyebrow eyebrow--lime">{t('challenge.challengeWindow')}</span>
            <span className="challenge-timer__sub">
              {t('challenge.youHave', { count: viewer.tokens, unit: tokenUnit })}
            </span>
          </span>
          <span className="challenge-timer__time">{formatTime(remaining)}</span>
        </section>

        <div className="timeline">
          {Array.from({ length: active.timeline.length + 1 }).map((_, gap) => {
            const otherChallenge = turn.challenges.find(
              (ch) => ch.gapIndex === gap && ch.playerId !== viewerId,
            );
            const myGap =
              myChallenge?.gapIndex === gap ||
              (selectedGap === gap && !hasChallenged && !hasDeclined);

            let slot: ReactNode = null;
            if (gap === placementGap) {
              slot = (
                <TimelineSlot
                  variant="pick"
                  label={t('challenge.pickLabel', { name: active.nickname.toUpperCase() })}
                  title={t('challenge.pickTitle', { name: active.nickname })}
                />
              );
            } else if (myGap) {
              slot = (
                <TimelineSlot
                  variant="challenge"
                  label={t('challenge.yourChallenge')}
                  title={t('challenge.yourChallengeTitle')}
                  chosen={selectedGap === gap}
                />
              );
            } else if (otherChallenge) {
              slot = (
                <TimelineSlot
                  variant="challenge"
                  label={t('challenge.otherChallenge', {
                    name: otherChallenge.nickname.toUpperCase(),
                  })}
                  title={t('challenge.otherChallengeTitle', {
                    name: otherChallenge.nickname,
                  })}
                />
              );
            } else {
              slot = (
                <TimelineGap
                  onClick={canAct ? () => setSelectedGap(gap) : undefined}
                  disabled={!canAct}
                  selected={selectedGap === gap}
                  label={canAct ? t('challenge.placeChallenge') : t('challenge.openGap')}
                />
              );
            }

            return (
              <Fragment key={gap}>
                {slot}
                {active.timeline[gap] && <TimelineCard card={active.timeline[gap]} />}
              </Fragment>
            );
          })}
        </div>
        <span className="timeline-label">
          {t('common:playerTimeline', {
            name: active.nickname.toUpperCase(),
            filled: active.timeline.length,
            total: target,
          })}
        </span>
      </main>

      <div className="bottom-actions">
        {!viewer.competing ? (
          <>
            <div className="inline-note inline-note--lavender" style={{ width: '100%', textAlign: 'center' }}>
              {t('challenge.djNote')}
            </div>
            <p className="helper">{t('challenge.revealMoment')}</p>
          </>
        ) : hasChallenged || hasDeclined ? (
          <>
            <div className="inline-note inline-note--green" style={{ width: '100%', textAlign: 'center' }}>
              {hasChallenged ? t('challenge.locked') : t('challenge.letRideWaiting')}
            </div>
            <p className="helper">{t('challenge.revealMoment')}</p>
          </>
        ) : (
          <>
            {(challengeTurn.isError || declineChallenge.isError) && (
              <p className="form-error" role="alert">
                {errorMessage(challengeTurn.error ?? declineChallenge.error)}
              </p>
            )}
            <Button
              variant="primary"
              withArrow
              disabled={selectedGap === null || viewer.tokens < 1 || pending}
              onClick={handleChallenge}
            >
              {challengeTurn.isPending ? t('challenge.locking') : t('challenge.action')}
            </Button>
            <Button variant="secondary" disabled={pending} onClick={handleDecline}>
              {declineChallenge.isPending ? t('challenge.passing') : t('challenge.letItRide')}
            </Button>
            <p className="helper">
              {viewer.tokens < 1 ? t('challenge.outOfTokens') : t('challenge.anyGap')}
            </p>
          </>
        )}
      </div>
      <HomeIndicator />
    </div>
  );
}
