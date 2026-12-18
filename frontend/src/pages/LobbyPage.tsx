import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { AppHeader, Button, HomeIndicator, PlayerBadge, Tag } from '../components/ui';
import { errorMessage } from '../lib/api';
import { useLeaveRoom, useStartGame } from '../lib/queries';
import { useSpotifyPlayer } from '../spotify/SpotifyPlayerProvider';
import { clearSession } from '../lib/session';
import type { RoomSnapshot } from '../types/game';

export function LobbyPage({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { t } = useTranslation(['lobby', 'common']);
  const navigate = useNavigate();
  const [copied, setCopied] = useState(false);

  const viewer = snapshot.players.find((p) => p.id === viewerId);
  const host = snapshot.players.find((p) => p.id === snapshot.hostId);
  const isHost = viewer?.isHost ?? false;
  const competingCount = snapshot.players.filter((p) => p.competing).length;

  const startGame = useStartGame();
  const leaveRoom = useLeaveRoom();
  const spotifyPlayer = useSpotifyPlayer();

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(snapshot.code);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setCopied(false);
    }
  };

  const handleLeave = () => {
    if (leaveRoom.isPending) return;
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

  const timerLabel =
    snapshot.config.placementTimerSec === null
      ? t('common:noTimer')
      : t('common:secondsTimer', { seconds: snapshot.config.placementTimerSec });
  const modeLabel =
    snapshot.config.playMode === 'host_plays' ? t('common:hostPlays') : t('common:djOnly');
  const hostName = host?.nickname ?? t('hostFallback');

  return (
    <div className="screen">
      <AppHeader
        indicator
        title={isHost ? t('hostLobby') : t('guestLobby')}
        right={
          <Tag color={isHost ? 'lavender' : 'sage'}>
            {isHost ? t('common:host') : t('common:guest')}
          </Tag>
        }
      />

      <main className="main main--tight">
        <div className="intro">
          <span className="eyebrow">{isHost ? t('invitePlayers') : t('youAreInEyebrow')}</span>
          <h1 className="title-lg">{isHost ? t('backstage') : t('youAreIn')}</h1>
          <p className="lead">
            {isHost ? t('shareCode') : t('joinedHost', { host: hostName })}
          </p>
        </div>

        <section className={`code-panel ${isHost ? '' : 'code-panel--guest'}`}
          style={isHost ? undefined : { background: 'var(--lavender)' }}>
          <span className="eyebrow eyebrow--ink">{t('roomCode')}</span>
          <div className="code-row">
            <span className="code-value">{snapshot.code}</span>
            {isHost ? (
              <button type="button" className="copy-button" onClick={handleCopy}>
                {copied ? t('copied') : t('copyCode')}
              </button>
            ) : (
              <Tag color="white" mono>
                {t('connected')}
              </Tag>
            )}
          </div>
          <span className="body-sm">
            {t('config', {
              cards: snapshot.config.targetCards,
              timer: timerLabel,
              mode: modeLabel,
            })}
          </span>
        </section>

        {snapshot.config.playlistImageUrl && (
          <img
            src={snapshot.config.playlistImageUrl}
            alt=""
            style={{ width: 96, height: 96, borderRadius: 10, objectFit: 'cover', alignSelf: 'center' }}
          />
        )}

        <div className="body-sm" style={{ padding: '0 2px' }}>
          {t('playlist', {
            name: snapshot.config.playlistName,
            count: snapshot.config.deckSize,
          })}
        </div>

        <div className="roster-heading">
          <h2 className="roster-heading__title">{t('playersInRoom')}</h2>
          <span className="chip chip--sage">
            {t('playerCount', { count: snapshot.players.length })}
          </span>
        </div>

        <div className="roster">
          {snapshot.players.map((player) => {
            const isYou = player.id === viewerId;
            return (
              <div key={player.id} className="roster-row">
                <PlayerBadge seat={player.seat} />
                <span className="roster-row__name">{player.nickname}</span>
                {player.isHost && (
                  <span className="chip chip--lavender">
                    {isYou ? t('youHost') : t('host')}
                  </span>
                )}
                {!player.isHost && isYou && <span className="chip chip--green">{t('you')}</span>}
              </div>
            );
          })}
        </div>
      </main>

      <div className="bottom-actions">
        {isHost ? (
          <>
            {startGame.isError && (
              <p className="form-error" role="alert">
                {errorMessage(startGame.error)}
              </p>
            )}
            <Button
              variant="primary"
              withArrow
              disabled={competingCount < 2 || startGame.isPending}
              onClick={() => {
                spotifyPlayer.activate();
                startGame.mutate({ code: snapshot.code, playerId: viewerId });
              }}
            >
              {startGame.isPending ? t('starting') : t('startGame')}
            </Button>
            <p className="helper">
              {competingCount < 2 ? t('waitingTwo') : t('startWhenReady')}
            </p>
          </>
        ) : (
          <>
            {leaveRoom.isError && (
              <p className="form-error" role="alert">
                {errorMessage(leaveRoom.error)}
              </p>
            )}
            <Button variant="secondary" onClick={handleLeave} disabled={leaveRoom.isPending}>
              {leaveRoom.isPending ? t('leaving') : t('leaveRoom')}
            </Button>
            <p className="helper">{t('waitingForStart', { host: hostName })}</p>
          </>
        )}
      </div>
      <HomeIndicator />
    </div>
  );
}
