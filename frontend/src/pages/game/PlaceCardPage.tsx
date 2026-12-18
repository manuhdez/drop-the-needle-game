import { Fragment, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { AppHeader, Button, HomeIndicator, ScreenIntro, Tag } from '../../components/ui';
import { TimelineCard, TimelineGap, TimelineSlot } from '../../components/Timeline';
import { HostControls } from '../../components/HostControls';
import { errorMessage } from '../../lib/api';
import { useSubmitPlacement } from '../../lib/queries';
import { CHALLENGE_MODE_ENABLED } from '../../lib/features';
import { useSpotifyPlayer } from '../../spotify/SpotifyPlayerProvider';
import type { RoomSnapshot } from '../../types/game';

export function PlaceCardPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['game', 'common']);
  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const [selectedGap, setSelectedGap] = useState<number | null>(null);
  const [guess, setGuess] = useState('');
  const submitPlacement = useSubmitPlacement();
  const spotifyPlayer = useSpotifyPlayer();

  if (!viewer) return null;
  const cards = viewer.timeline;
  const canSubmit = selectedGap !== null && !submitPlacement.isPending;

  const handleSubmit = () => {
    if (!canSubmit || selectedGap === null) return;
    void spotifyPlayer.pause();
    submitPlacement.mutate({
      code: snapshot.code,
      playerId: viewerId,
      gapIndex: selectedGap,
      guess: guess.trim() || undefined,
    });
  };

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={t('place.title')}
        right={<Tag color="white">{t('common:liveGame')}</Tag>}
      />

      <main className="main main--tight">
        <ScreenIntro
          eyebrow={t('place.eyebrow')}
          title={t('place.heading')}
          subtitle={t('place.subtitle')}
        />

        <div className="timeline">
          {Array.from({ length: cards.length + 1 }).map((_, gap) => (
            <Fragment key={gap}>
              {selectedGap === gap ? (
                <TimelineSlot
                  variant="pick"
                  label={t('place.pick')}
                  title={t('place.pickTitle')}
                />
              ) : (
                <TimelineGap
                  onClick={() => setSelectedGap(gap)}
                  selected={selectedGap === gap}
                />
              )}
              {cards[gap] && <TimelineCard card={cards[gap]} />}
            </Fragment>
          ))}
        </div>

        <div className="field">
          <label className="label-lg" htmlFor="name-it">
            {t('place.nameIt')}
          </label>
          <input
            id="name-it"
            className="input input--compact"
            value={guess}
            onChange={(event) => setGuess(event.target.value)}
            placeholder="Sweet Child o’ Mine · Guns N’ Roses"
            autoComplete="off"
          />
          <span className="field__hint">{t('place.nameHint')}</span>
        </div>

        {viewer.isHost && <HostControls snapshot={snapshot} viewerId={viewerId} />}
      </main>

      <div className="bottom-actions">
        {submitPlacement.isError && (
          <p className="form-error" role="alert">
            {errorMessage(submitPlacement.error)}
          </p>
        )}
        <Button
          variant="primary"
          withArrow
          disabled={!canSubmit}
          onClick={handleSubmit}
        >
          {submitPlacement.isPending ? t('place.locking') : t('place.lock')}
        </Button>
        <p className="helper">
          {CHALLENGE_MODE_ENABLED ? t('place.helperChallenge') : t('place.helper')}
        </p>
      </div>
      <HomeIndicator />
    </div>
  );
}
