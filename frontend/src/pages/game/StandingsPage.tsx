import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ScreenIntro,
  Tag,
  TokenChip,
} from '../../components/ui';
import { PlayerRow } from '../../components/PlayerRow';
import { errorMessage } from '../../lib/api';
import { useBuyCard, useNextTurn } from '../../lib/queries';
import { TOKEN_SHOP_ENABLED } from '../../lib/features';
import type { RoomSnapshot } from '../../types/game';

export function StandingsPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const [boughtCard, setBoughtCard] = useState<{ title: string; artist: string } | null>(null);
  const nextTurn = useNextTurn();
  const buyCard = useBuyCard();

  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const active = snapshot.players.find((p) => p.id === snapshot.activePlayerId);
  const reveal = snapshot.reveal;
  if (!viewer) return null;

  const isHost = viewer.isHost;
  const target = snapshot.config.targetCards;
  const competing = snapshot.players
    .filter((p) => p.competing)
    .sort((a, b) => {
      if (b.timeline.length !== a.timeline.length) {
        return b.timeline.length - a.timeline.length;
      }
      if (b.tokens !== a.tokens) return b.tokens - a.tokens;
      return a.seat - b.seat;
    });

  const activeIndex = snapshot.turnOrder.indexOf(snapshot.activePlayerId ?? '');
  const nextPlayerId =
    activeIndex >= 0 && snapshot.turnOrder.length > 0
      ? snapshot.turnOrder[(activeIndex + 1) % snapshot.turnOrder.length]
      : null;
  const nextPlayer = snapshot.players.find((p) => p.id === nextPlayerId);
  const pending = nextTurn.isPending || buyCard.isPending;
  const deckEmpty = snapshot.deckSize === 0;

  const handleBuy = () => {
    if (buyCard.isPending) return;
    buyCard.mutate(
      { code: snapshot.code, playerId: viewerId },
      {
        onSuccess: ({ card }) => {
          setBoughtCard({ title: card.title, artist: card.artist });
        },
      },
    );
  };

  const helper =
    viewer.competing && viewer.tokens >= 5
      ? t('standings.tokenLimit')
      : isHost
        ? nextPlayer
          ? t('standings.nextInHotSeat', { name: nextPlayer.nickname })
          : t('standings.nextPlayerUp')
        : t('common:hostContinues');

  const nextUpLabel = deckEmpty ? t('common:finalResults') : t('common:nextUp');
  const nextUpValue = deckEmpty ? null : nextPlayer?.nickname ?? t('common:nextPlayer');
  const error = nextTurn.isError
    ? nextTurn.error
    : TOKEN_SHOP_ENABLED && buyCard.isError
      ? buyCard.error
      : null;

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('standings.header')}
        right={
          <Tag color="sage">
            {t('standings.round', { number: snapshot.turnNumber })}
          </Tag>
        }
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={t('standings.eyebrow')}
          title={t('standings.title', { target })}
          subtitle={t('standings.subtitle', {
            name: active?.nickname ?? t('common:nextPlayer'),
          })}
        />

        {reveal && (
          <section className="panel panel--lavender" style={{ gap: 5 }}>
            <div className="result-row">
              <span className="eyebrow eyebrow--ink">{t('standings.correctTrack')}</span>
              <Tag color="white" mono>
                {t('standings.roundComplete')}
              </Tag>
            </div>
            <span className="title-md">
              {reveal.track.title} · {reveal.track.artist}
            </span>
          </section>
        )}

        <div className="result-row" style={{ padding: '0 2px' }}>
          <span className="eyebrow">{t('common:rankPlayer')}</span>
          <span className="eyebrow">{t('common:cardsTokens')}</span>
        </div>

        <div className="roster">
          {competing.map((player, index) => (
            <PlayerRow
              key={player.id}
              player={player}
              viewerId={viewerId}
              targetCards={target}
              rank={index + 1}
              highlight={player.id === viewerId}
            />
          ))}
        </div>

        {TOKEN_SHOP_ENABLED && (
          <section className="panel panel--sage">
            <span className="eyebrow">{t('standings.tokenShop')}</span>
            <span className="title-md" style={{ fontSize: 17, lineHeight: '22px' }}>
              {t('standings.shopTitle')}
            </span>
            <p className="body-sm">{t('standings.shopBody')}</p>
            {boughtCard && (
              <div className="inline-note inline-note--green">
                {t('standings.boughtNote', boughtCard)}
              </div>
            )}
            <Button
              variant="secondary"
              disabled={
                !viewer.competing ||
                viewer.tokens < 3 ||
                deckEmpty ||
                buyCard.isPending ||
                pending
              }
              onClick={handleBuy}
            >
              {buyCard.isPending ? t('standings.buying') : t('standings.buy')}
            </Button>
          </section>
        )}
        {viewer.competing && (
          <div style={{ display: 'flex', justifyContent: 'center' }}>
            <TokenChip tokens={viewer.tokens} />
          </div>
        )}
      </main>

      <div className="bottom-actions">
        {error && (
          <p className="form-error" role="alert">
            {errorMessage(error)}
          </p>
        )}
        {isHost ? (
          <Button
            variant="primary"
            withArrow
            disabled={pending}
            onClick={() => nextTurn.mutate({ code: snapshot.code, playerId: viewerId })}
          >
            {nextTurn.isPending
              ? t('standings.startingNext')
              : deckEmpty
                ? t('common:finalResults')
                : t('standings.nextTurn', {
                    name: nextPlayer?.nickname ?? t('common:nextPlayer'),
                  })}
          </Button>
        ) : (
          <div className="next-up-pill" role="status" aria-live="polite">
            <span className="next-up-pill__dot" aria-hidden="true" />
            <span className="next-up-pill__label">{nextUpLabel}</span>
            {nextUpValue && <span className="next-up-pill__value">{nextUpValue}</span>}
          </div>
        )}
        <p className="helper">{helper}</p>
      </div>
      <HomeIndicator />
    </div>
  );
}
