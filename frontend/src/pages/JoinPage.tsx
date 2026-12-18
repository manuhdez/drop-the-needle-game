import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  AppHeader,
  Button,
  HomeIndicator,
  ScreenIntro,
  Tag,
} from '../components/ui';
import { errorMessage } from '../lib/api';
import { useJoinRoom } from '../lib/queries';
import { getLastNickname, rememberNickname, setSession } from '../lib/session';

export function JoinPage() {
  const { t } = useTranslation(['join', 'common']);
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [code, setCode] = useState(() => (searchParams.get('code') ?? '').toUpperCase().slice(0, 5));
  const [nickname, setNickname] = useState(() => getLastNickname());

  const joinRoom = useJoinRoom({
    onSuccess: ({ code: roomCode, playerId }) => {
      rememberNickname(nickname.trim());
      setSession({ code: roomCode, playerId });
      navigate(`/room/${roomCode}`);
    },
  });

  const codeValid = code.trim().length === 5;
  const nicknameValid = nickname.trim().length >= 2 && nickname.trim().length <= 16;

  const handleSubmit = () => {
    if (!codeValid || !nicknameValid || joinRoom.isPending) return;
    joinRoom.mutate({ code: code.trim().toUpperCase(), nickname: nickname.trim() });
  };

  return (
    <div className="screen">
      <AppHeader
        title={t('header')}
        backTo="/"
        right={<Tag color="sage">{t('common:guest')}</Tag>}
      />

      <main className="main">
        <ScreenIntro
          eyebrow={t('eyebrow')}
          title={t('title')}
          subtitle={t('subtitle')}
        />

        <div className="field">
          <label className="label" htmlFor="room-code">
            {t('roomCode')}
          </label>
          <input
            id="room-code"
            className="input input--mono"
            value={code}
            onChange={(event) =>
              setCode(
                event.target.value
                  .toUpperCase()
                  .replace(/[^A-Z2-9]/g, '')
                  .slice(0, 5),
              )
            }
            placeholder="BEAT4"
            maxLength={5}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
          />
          <span className="field__hint">{t('roomCodeHint')}</span>
        </div>

        <div className="field">
          <label className="label" htmlFor="guest-nickname">
            {t('nickname')}
          </label>
          <input
            id="guest-nickname"
            className="input"
            value={nickname}
            onChange={(event) => setNickname(event.target.value)}
            maxLength={16}
            placeholder="Mia"
            autoComplete="off"
          />
          <span className="field__hint">{t('nicknameHint')}</span>
        </div>

        <section className="panel panel--lavender">
          <span className="eyebrow">{t('before')}</span>
          <h2 className="title-md">{t('soundTitle')}</h2>
          <p className="body-md">{t('soundBody')}</p>
        </section>
      </main>

      <div className="bottom-actions">
        {joinRoom.isError && (
          <p className="form-error" role="alert">
            {errorMessage(joinRoom.error)}
          </p>
        )}
        <Button
          variant="primary"
          withArrow
          onClick={handleSubmit}
          disabled={!codeValid || !nicknameValid || joinRoom.isPending}
        >
          {joinRoom.isPending ? t('joining') : t('join')}
        </Button>
        <p className="helper">{t('helper')}</p>
      </div>
      <HomeIndicator />
    </div>
  );
}
