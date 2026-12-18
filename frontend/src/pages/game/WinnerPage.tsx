import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { AppHeader, Button, HomeIndicator, ScreenIntro, Tag } from '../../components/ui';
import { PlayerRow } from '../../components/PlayerRow';
import { errorMessage } from '../../lib/api';
import { useBackToLobby, useLeaveRoom, usePlayAgain } from '../../lib/queries';
import { clearSession } from '../../lib/session';
import type { RoomSnapshot } from '../../types/game';

export function WinnerPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const navigate = useNavigate();
  const playAgain = usePlayAgain();
  const backToLobby = useBackToLobby();
  const leaveRoom = useLeaveRoom();

  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const host = snapshot.players.find((p) => p.id === snapshot.hostId);
  if (!viewer) return null;

  const isHost = viewer.isHost;
  const target = snapshot.config.targetCards;
  const winners = snapshot.players.filter((p) => snapshot.winnerIds.includes(p.id));
  const winnerNames = winners.map((w) => w.nickname);
  const isTie = winners.length > 1;
  const winner = winners[0];
  const winnerIsYou = winners.some((w) => w.id === viewerId);

  const title = isTie
    ? t('winner.titleTie')
    : winnerIsYou
      ? t('winner.titleYou')
      : t('winner.titleWinner', { name: winner?.nickname ?? '—' });
  const subtitle =
    snapshot.endReason === 'deck_exhausted'
      ? t('winner.subtitleDeck')
      : isTie
        ? t('winner.subtitleTie', {
            names: winnerNames.join(` ${t('winner.and')} `),
            cards: winner?.timeline.length ?? target,
          })
        : t('winner.subtitleWinner', { target });

  const winningCards = winner?.timeline ?? [];
  const years = winningCards.map((c) => c.year);
  const minYear = years.length > 0 ? Math.min(...years) : null;
  const maxYear = years.length > 0 ? Math.max(...years) : null;
  const span = minYear !== null && maxYear !== null ? maxYear - minYear : 0;

  const competing = snapshot.players
    .filter((p) => p.competing)
    .sort((a, b) => {
      if (b.timeline.length !== a.timeline.length) {
        return b.timeline.length - a.timeline.length;
      }
      if (b.tokens !== a.tokens) return b.tokens - a.tokens;
      return a.seat - b.seat;
    });

  const pending = playAgain.isPending || backToLobby.isPending || leaveRoom.isPending;

  const handleLeave = () => {
    leaveRoom.mutate(
      { code: snapshot.code, playerId: viewerId },
      {
        onSettled: () => {
          clearSession();
          navigate('/', { replace: true });
        },
      },
    );
  };

  const error = playAgain.error ?? backToLobby.error ?? leaveRoom.error;

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('winner.header')}
        right={<Tag color="sage">{t('common:gameOver')}</Tag>}
      />

      <main className="main main--tight">
        <ScreenIntro eyebrow={t('winner.eyebrow')} title={title} subtitle={subtitle} />

        {winner && (
          <section className="winner-panel">
            <div className="winner-panel__vinyl" aria-hidden="true" />
            <div className="winner-panel__content">
              <span className="eyebrow eyebrow--ink">
                {isTie ? t('winner.tiedAtTop') : t('winner.winningTimeline')}
              </span>
              <span className="winner-panel__name">
                {winningCards.length} / {target}
              </span>
              {minYear !== null && maxYear !== null && (
                <span className="title-md">
                  {t('winner.yearsOfMusic', { from: minYear, to: maxYear, span })}
                </span>
              )}
              {winnerIsYou && (
                <span className="chip chip--white" style={{ alignSelf: 'flex-start', marginTop: 4 }}>
                  {t('winner.thatsYou')}
                </span>
              )}
            </div>
          </section>
        )}

        <div className="stack stack--gap-6">
          <span className="eyebrow">{t('winner.finalStandings')}</span>
          <div className="result-row" style={{ padding: '0 2px' }}>
            <span className="eyebrow">{t('common:rankPlayer')}</span>
            <span className="eyebrow">{t('common:cardsTokens')}</span>
          </div>
          {competing.map((player, index) => (
            <PlayerRow
              key={player.id}
              player={player}
              viewerId={viewerId}
              targetCards={target}
              rank={index + 1}
              highlight={snapshot.winnerIds.includes(player.id)}
            />
          ))}
        </div>
      </main>

      <div className="bottom-actions">
        {error && (
          <p className="form-error" role="alert">
            {errorMessage(error)}
          </p>
        )}
        <Button
          variant="primary"
          withArrow
          disabled={!isHost || pending}
          onClick={() => playAgain.mutate({ code: snapshot.code, playerId: viewerId })}
        >
          {playAgain.isPending ? t('winner.dealing') : t('winner.playAgain')}
        </Button>
        {isHost ? (
          <>
            <Button
              variant="secondary"
              disabled={pending}
              onClick={() => backToLobby.mutate({ code: snapshot.code, playerId: viewerId })}
            >
              {backToLobby.isPending ? t('winner.openingLobby') : t('winner.backToLobby')}
            </Button>
            <p className="helper">{t('winner.samePlayers')}</p>
          </>
        ) : (
          <>
            <Button variant="secondary" disabled={pending} onClick={handleLeave}>
              {leaveRoom.isPending ? t('winner.leaving') : t('winner.backHome')}
            </Button>
            <p className="helper">
              {t('winner.waitingHostNewGame', {
                host: host?.nickname ?? t('common:theHost'),
              })}
            </p>
          </>
        )}
      </div>
      <HomeIndicator />
    </div>
  );
}
