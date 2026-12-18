import { useEffect, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { AppHeader, Button, HomeIndicator, LoadingScreen } from '../components/ui';
import { HostPlaybackBridge } from '../components/HostPlaybackBridge';
import { errorMessage } from '../lib/api';
import { useRoom } from '../lib/queries';
import { clearSession, getSessionForRoom } from '../lib/session';
import { CHALLENGE_MODE_ENABLED } from '../lib/features';
import { LobbyPage } from './LobbyPage';
import { StartingPage } from './game/StartingPage';
import { TurnListenPage } from './game/TurnListenPage';
import { PlaceCardPage } from './game/PlaceCardPage';
import { WaitingPage } from './game/WaitingPage';
import { ChallengePage } from './game/ChallengePage';
import { RevealPage } from './game/RevealPage';
import { StandingsPage } from './game/StandingsPage';
import { WinnerPage } from './game/WinnerPage';

export function RoomPage() {
  const { t } = useTranslation('common');
  const { code: rawCode } = useParams();
  const code = rawCode?.toUpperCase();
  const navigate = useNavigate();
  const session = code ? getSessionForRoom(code) : null;
  const playerId = session?.playerId ?? null;

  useEffect(() => {
    if (code && !playerId) {
      navigate(`/join?code=${code}`, { replace: true });
    }
  }, [code, playerId, navigate]);

  const roomQuery = useRoom(code, playerId);
  const phase = roomQuery.data?.phase;
  const turnNumber = roomQuery.data?.turnNumber;

  useEffect(() => {
    window.scrollTo(0, 0);
    document.querySelectorAll<HTMLElement>('.main').forEach((el) => el.scrollTo(0, 0));
  }, [phase, turnNumber]);

  if (!code) return null;
  if (!playerId) return <LoadingScreen label={t('joiningRedirect')} />;
  if (roomQuery.isLoading) return <LoadingScreen />;

  if (roomQuery.isError || !roomQuery.data) {
    return (
      <div className="screen">
        <AppHeader title={t('roomUnavailable')} backTo="/" />
        <div className="center-screen">
          <h1 className="title-lg">{t('lostRoom')}</h1>
          <p className="lead">
            {roomQuery.error ? errorMessage(roomQuery.error) : t('roomLoadError')}
          </p>
          <div style={{ width: '100%', maxWidth: 280, marginTop: 8 }}>
            <Button variant="primary" withArrow onClick={() => navigate('/')}>
              {t('backHome')}
            </Button>
          </div>
        </div>
        <HomeIndicator />
      </div>
    );
  }

  const snapshot = roomQuery.data;
  const viewer = snapshot.players.find((p) => p.id === playerId);

  if (!viewer) {
    return (
      <div className="screen">
        <AppHeader title={t('roomClosed')} backTo="/" />
        <div className="center-screen">
          <h1 className="title-lg">{t('notInRoom')}</h1>
          <p className="lead">{t('seatExpired')}</p>
          <div style={{ width: '100%', maxWidth: 280, marginTop: 8, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <Button
              variant="primary"
              withArrow
              onClick={() => {
                clearSession();
                navigate(`/join?code=${code}`, { replace: true });
              }}
            >
              {t('joinThisRoom')}
            </Button>
            <Button
              variant="secondary"
              onClick={() => {
                clearSession();
                navigate('/');
              }}
            >
              {t('backHome')}
            </Button>
          </div>
        </div>
        <HomeIndicator />
      </div>
    );
  }

  const isActive = snapshot.activePlayerId === playerId;
  let page: ReactNode = null;

  switch (snapshot.phase) {
    case 'lobby':
      page = <LobbyPage snapshot={snapshot} viewerId={playerId} />;
      break;
    case 'starting':
      page = <StartingPage snapshot={snapshot} viewerId={playerId} />;
      break;
    case 'listen':
      page = isActive ? (
        <TurnListenPage snapshot={snapshot} viewerId={playerId} />
      ) : (
        <WaitingPage snapshot={snapshot} viewerId={playerId} phase="listen" />
      );
      break;
    case 'place':
      page = isActive ? (
        <PlaceCardPage snapshot={snapshot} viewerId={playerId} />
      ) : (
        <WaitingPage snapshot={snapshot} viewerId={playerId} phase="place" />
      );
      break;
    case 'challenge':
      page = CHALLENGE_MODE_ENABLED ? (
        <ChallengePage snapshot={snapshot} viewerId={playerId} />
      ) : (
        <LoadingScreen label={t('resolvingPick')} />
      );
      break;
    case 'reveal':
      page = <RevealPage snapshot={snapshot} viewerId={playerId} />;
      break;
    case 'standings':
      page = <StandingsPage snapshot={snapshot} viewerId={playerId} />;
      break;
    case 'ended':
      page = <WinnerPage snapshot={snapshot} viewerId={playerId} />;
      break;
    default:
      page = null;
  }

  return (
    <>
      {viewer.isHost && <HostPlaybackBridge snapshot={snapshot} viewerId={playerId} />}
      {page}
    </>
  );
}
