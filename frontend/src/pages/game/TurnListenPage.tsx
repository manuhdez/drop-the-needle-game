import { useTranslation } from 'react-i18next';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ProgressSegments,
  ScreenIntro,
  Tag,
  TokenChip,
} from '../../components/ui';
import { MysteryPlayer } from '../../components/MysteryPlayer';
import { HostControls } from '../../components/HostControls';
import { Timeline } from '../../components/Timeline';
import { errorMessage } from '../../lib/api';
import { useMoveToPlace, useSkipSong } from '../../lib/queries';
import { useSpotifyPlayer } from '../../spotify/SpotifyPlayerProvider';
import type { RoomSnapshot } from '../../types/game';

export function TurnListenPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const turn = snapshot.turn;
  const moveToPlace = useMoveToPlace();
  const skipSong = useSkipSong();
  const spotifyPlayer = useSpotifyPlayer();
  if (!viewer || !turn) return null;

  const target = snapshot.config.targetCards;

  const skip = () => {
    if (skipSong.isPending) return;
    void spotifyPlayer.pause();
    skipSong.mutate({ code: snapshot.code, playerId: viewerId });
  };

  const handleMoveToPlace = () => {
    void spotifyPlayer.pause();
    moveToPlace.mutate({ code: snapshot.code, playerId: viewerId });
  };

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('listen.title')}
        right={<Tag color="white">{t('common:liveGame')}</Tag>}
      />

      <main className="main main--tight">
        <ProgressSegments total={target} filled={viewer.timeline.length} />

        <ScreenIntro
          eyebrow={t('listen.eyebrow')}
          title={t('listen.heading')}
          subtitle={t('listen.subtitle')}
        />

        <MysteryPlayer
          listenIndex={turn.listenIndex}
          maxListens={turn.maxListens}
          listenStatus={turn.listenStatus}
          listenEndsAt={turn.listenEndsAt}
          timerDeadline={turn.timerDeadline}
          clipDurationSec={turn.clipDurationSec}
          serverNow={snapshot.serverNow}
        />

        {viewer.isHost && <HostControls snapshot={snapshot} viewerId={viewerId} />}

        <section className="token-hint">
          <TokenChip tokens={viewer.tokens} />
          <span className="token-hint__text">{t('listen.tokenHint')}</span>
        </section>

        <div className="stack stack--gap-6">
          <span className="timeline-label">
            {t('common:yourTimeline', {
              filled: viewer.timeline.length,
              total: target,
            })}
          </span>
          <Timeline cards={viewer.timeline} />
        </div>
      </main>

      <div className="bottom-actions">
        {(moveToPlace.isError || skipSong.isError) && (
          <p className="form-error" role="alert">
            {errorMessage(moveToPlace.error ?? skipSong.error)}
          </p>
        )}
        <Button
          variant="primary"
          withArrow
          disabled={moveToPlace.isPending}
          onClick={handleMoveToPlace}
        >
          {moveToPlace.isPending ? t('listen.opening') : t('listen.place')}
        </Button>
        <Button
          variant="secondary"
          disabled={viewer.tokens < 1 || snapshot.deckSize === 0 || skipSong.isPending}
          onClick={skip}
        >
          {skipSong.isPending ? t('listen.skipping') : t('listen.skip')}
        </Button>
      </div>
      <HomeIndicator />
    </div>
  );
}
