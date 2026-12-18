import { useTranslation } from 'react-i18next';
import { AppHeader, Button, HomeIndicator, ScreenIntro, Tag } from '../../components/ui';
import { Timeline } from '../../components/Timeline';
import { errorMessage } from '../../lib/api';
import { useAdvanceFromReveal } from '../../lib/queries';
import { CHALLENGE_MODE_ENABLED } from '../../lib/features';
import type { RoomSnapshot } from '../../types/game';

export function RevealPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const reveal = snapshot.reveal;
  const advance = useAdvanceFromReveal();
  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const isHost = viewer?.isHost ?? false;

  if (!reveal) return null;

  const target = snapshot.config.targetCards;
  const isKept = reveal.outcome === 'kept';
  const isStolen = CHALLENGE_MODE_ENABLED && reveal.outcome === 'stolen';
  const isTimeout = reveal.outcome === 'timeout';
  const challengerName = CHALLENGE_MODE_ENABLED ? reveal.challengerNickname : null;

  const active = snapshot.players.find((p) => p.id === reveal.activePlayerId);
  const cardOwnerId = isStolen ? reveal.stolenIntoPlayerId : reveal.activePlayerId;
  const cardOwner = snapshot.players.find((p) => p.id === cardOwnerId) ?? active;

  const title = isKept
    ? t('reveal.titleKept')
    : isStolen
      ? t('reveal.titleStolen')
      : isTimeout
        ? t('reveal.titleTimeout')
        : t('reveal.titleMissed');

  const subtitle = isKept
    ? challengerName
      ? t('reveal.subtitleKeptChallenger', { name: challengerName })
      : t('reveal.subtitleKept')
    : isStolen
      ? t('reveal.subtitleStolen', {
          active: reveal.activeNickname,
          challenger: challengerName ?? '',
        })
      : isTimeout
        ? t('reveal.subtitleTimeout', { name: reveal.activeNickname })
        : challengerName
          ? t('reveal.subtitleMissedChallenger', {
              active: reveal.activeNickname,
              challenger: challengerName,
            })
          : t('reveal.subtitleMissed', { name: reveal.activeNickname });

  const label = isKept
    ? t('reveal.labelKept')
    : isStolen
      ? t('reveal.labelStolen')
      : isTimeout
        ? t('reveal.labelTimeout')
        : t('reveal.labelMissed');

  const activeIndex = snapshot.turnOrder.indexOf(reveal.activePlayerId);
  const nextPlayerId =
    activeIndex >= 0 && snapshot.turnOrder.length > 0
      ? snapshot.turnOrder[(activeIndex + 1) % snapshot.turnOrder.length]
      : null;
  const nextPlayer = snapshot.players.find((p) => p.id === nextPlayerId);

  const activeWon = reveal.activeCardCount >= target;
  const challengerWon = CHALLENGE_MODE_ENABLED && (reveal.challengerCardCount ?? 0) >= target;
  const targetReached = activeWon || challengerWon;

  const helper = targetReached
    ? isStolen && challengerWon
      ? t('reveal.helperTargetChallenger', { name: challengerName ?? '', target })
      : t('reveal.helperTarget', { name: reveal.activeNickname, target })
    : nextPlayer
      ? t('reveal.helperNext', { name: nextPlayer.nickname })
      : t('reveal.helperNextRound');

  const ownerLabel = cardOwner
    ? t('common:playerTimeline', {
        name: (isStolen ? cardOwner.nickname : reveal.activeNickname).toUpperCase(),
        filled: isStolen ? cardOwner.timeline.length : reveal.activeCardCount,
        total: target,
      })
    : '';

  const nextUpLabel = targetReached ? t('common:finalResults') : t('common:nextUp');
  const nextUpValue = targetReached
    ? null
    : nextPlayer?.nickname ?? t('common:nextPlayer');

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('reveal.header')}
        right={<Tag color="white">{t('common:liveGame')}</Tag>}
      />

      <main className="main main--tight">
        <ScreenIntro eyebrow={t('reveal.eyebrow')} title={title} subtitle={subtitle} />

        <section className={`reveal-card ${isKept ? '' : 'reveal-card--missed'}`}>
          <span className="eyebrow eyebrow--ink">{label}</span>
          {reveal.track.artworkUrl && (
            <img
              src={reveal.track.artworkUrl}
              alt={reveal.track.album ?? reveal.track.title}
              style={{
                width: 148,
                height: 148,
                borderRadius: 10,
                objectFit: 'cover',
                margin: '4px auto',
              }}
            />
          )}
          <span className="reveal-card__year">{reveal.track.year}</span>
          <span className="reveal-card__title">
            {reveal.track.title} · {reveal.track.artist}
          </span>
          {reveal.track.album && (
            <span className="body-sm" style={{ opacity: 0.75 }}>
              {reveal.track.album}
            </span>
          )}
        </section>

        <section className="result-panel">
          {isStolen ? (
            <>
              <div className="result-row">
                <span className="result-row__label">{reveal.activeNickname}</span>
                <span className="result-row__value">
                  {t('reveal.noCard', { count: reveal.activeCardCount, total: target })}
                </span>
              </div>
              <div className="result-row">
                <span className="result-row__label">{challengerName}</span>
                <span className="result-row__value">
                  {t('reveal.plusOneCard', {
                    count: reveal.challengerCardCount ?? 0,
                    total: target,
                  })}
                </span>
              </div>
            </>
          ) : (
            <>
              <div className="result-row">
                <span className="result-row__label">
                  {t('reveal.timeline', { name: reveal.activeNickname })}
                </span>
                <span className="result-row__value">
                  {isKept
                    ? `${reveal.activeCardCount} / ${target}`
                    : t('reveal.noCard', { count: reveal.activeCardCount, total: target })}
                </span>
              </div>
              {reveal.nameBonus && (
                <div className="result-row">
                  <span className="result-row__label">{t('reveal.nameBonus')}</span>
                  <span className="result-row__value">{t('reveal.plusOneToken')}</span>
                </div>
              )}
              {challengerName && (
                <div className="result-row">
                  <span className="result-row__label">
                    {t('reveal.challengeMissed', { name: challengerName })}
                  </span>
                  <span className="result-row__value">{t('reveal.missed')}</span>
                </div>
              )}
            </>
          )}
          {isStolen && reveal.nameBonus && (
            <div className="result-row">
              <span className="result-row__label">{t('reveal.nameBonus')}</span>
              <span className="result-row__value">{t('reveal.plusOneToken')}</span>
            </div>
          )}
        </section>

        {cardOwner && (
          <div className="stack stack--gap-6">
            <span className="timeline-label">{ownerLabel}</span>
            <Timeline
              cards={cardOwner.timeline}
              highlightCardId={reveal.insertedCardId}
              highlightKind={isStolen ? 'stolen' : 'kept'}
            />
          </div>
        )}
      </main>

      <div className="bottom-actions">
        {isHost ? (
          <>
            {advance.isError && (
              <p className="form-error" role="alert">
                {errorMessage(advance.error)}
              </p>
            )}
            <Button
              variant="primary"
              withArrow
              disabled={advance.isPending}
              onClick={() => advance.mutate({ code: snapshot.code, playerId: viewerId })}
            >
              {advance.isPending ? t('reveal.loading') : t('reveal.nextTurn')}
            </Button>
          </>
        ) : (
          <div className="next-up-pill" role="status" aria-live="polite">
            <span className="next-up-pill__dot" aria-hidden="true" />
            <span className="next-up-pill__label">{nextUpLabel}</span>
            {nextUpValue && <span className="next-up-pill__value">{nextUpValue}</span>}
          </div>
        )}
        <p className="helper">
          {isHost ? helper : t('common:hostContinues')}
        </p>
      </div>
      <HomeIndicator />
    </div>
  );
}
