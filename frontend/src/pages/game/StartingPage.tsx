import { useTranslation } from 'react-i18next';
import { AppHeader, Button, HomeIndicator, ScreenIntro, Tag, TokenChip } from '../../components/ui';
import { PlayerRow } from '../../components/PlayerRow';
import { errorMessage } from '../../lib/api';
import { useReadyPlayer } from '../../lib/queries';
import { useSpotifyPlayer } from '../../spotify/SpotifyPlayerProvider';
import { CHALLENGE_MODE_ENABLED, TOKEN_SHOP_ENABLED } from '../../lib/features';
import type { RoomSnapshot } from '../../types/game';

export function StartingPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const ready = useReadyPlayer();
  const spotifyPlayer = useSpotifyPlayer();
  if (!viewer) return null;

  const startingCard = viewer.timeline[0];
  const orderedPlayers = snapshot.turnOrder
    .map((id) => snapshot.players.find((p) => p.id === id))
    .filter((p): p is NonNullable<typeof p> => Boolean(p));
  const firstPlayer = orderedPlayers[0];
  const isFirst = firstPlayer?.id === viewerId;

  const handleReady = () => {
    if (ready.isPending || viewer.ready) return;
    spotifyPlayer.activate();
    ready.mutate({ code: snapshot.code, playerId: viewerId });
  };

  const helper = viewer.ready
    ? t('starting.helperReady')
    : isFirst
      ? t('starting.helperFirst')
      : t('starting.helperOther', {
          name: firstPlayer?.nickname ?? t('starting.firstFallback'),
        });

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={viewer.competing ? t('starting.headerYourTimeline') : t('starting.headerRules')}
        right={
          <Tag color="lavender">
            {viewer.isHost ? t('common:host') : t('common:guest')}
          </Tag>
        }
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={t('starting.eyebrow')}
          title={viewer.competing ? t('starting.titleCompeting') : t('starting.titleSpectator')}
          subtitle={
            viewer.competing ? t('starting.subtitleCompeting') : t('starting.subtitleSpectator')
          }
        />

        {viewer.competing && startingCard && (
          <section className="panel panel--lime" style={{ gap: 5 }}>
            <span className="eyebrow eyebrow--ink">{t('starting.startingCard')}</span>
            <span className="title-xl">{startingCard.year}</span>
          </section>
        )}

        <section className="panel panel--sage">
          <span className="eyebrow">{t('starting.yourTokens')}</span>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <TokenChip tokens={viewer.tokens} />
            <span className="body-sm" style={{ flex: 1, minWidth: 160 }}>
              {CHALLENGE_MODE_ENABLED
                ? TOKEN_SHOP_ENABLED
                  ? t('starting.tokenHintChallenge')
                  : t('starting.tokenHintChallengeNoShop')
                : TOKEN_SHOP_ENABLED
                  ? t('starting.tokenHint')
                  : t('starting.tokenHintNoShop')}
            </span>
          </div>
        </section>

        <div className="stack stack--gap-6">
          <span className="eyebrow">{t('starting.turnOrder')}</span>
          {orderedPlayers.map((player) => (
            <PlayerRow
              key={player.id}
              player={player}
              viewerId={viewerId}
              targetCards={snapshot.config.targetCards}
            />
          ))}
        </div>
      </main>

      <div className="bottom-actions">
        {ready.isError && (
          <p className="form-error" role="alert">
            {errorMessage(ready.error)}
          </p>
        )}
        {viewer.competing ? (
          <Button
            variant="primary"
            withArrow
            onClick={handleReady}
            disabled={viewer.ready || ready.isPending}
          >
            {viewer.ready
              ? t('starting.ready')
              : ready.isPending
                ? t('starting.gettingReady')
                : t('starting.ready')}
          </Button>
        ) : (
          <div className="inline-note inline-note--lavender" style={{ width: '100%', textAlign: 'center' }}>
            {t('starting.waitingPlayers')}
          </div>
        )}
        <p className="helper">{helper}</p>
      </div>
      <HomeIndicator />
    </div>
  );
}
