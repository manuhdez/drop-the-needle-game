import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { AppHeader, Button, HomeIndicator, Tag } from '../components/ui';

export function LandingPage() {
  const { t } = useTranslation('landing');
  const navigate = useNavigate();

  return (
    <div className="screen">
      <AppHeader
        variant="wordmark"
        right={<Tag>VOL. 01</Tag>}
      />

      <main className="main main--landing">
        <div className="sleeve" aria-hidden="true">
          <span className="sleeve__header">{t('sleeveHeader')}</span>
          <div className="sleeve__vinyl" />
          <div className="sleeve__sticker">
            <span className="sleeve__sticker-label">{t('side')}</span>
            <span className="sleeve__sticker-letter">A</span>
          </div>
          <div className="sleeve__footer">
            <span className="sleeve__wave">
              {[6, 12, 8, 14, 6].map((height, index) => (
                <span key={index} style={{ height }} />
              ))}
            </span>
            <span>{t('listenGuessWin')}</span>
          </div>
        </div>

        <div className="intro">
          <h1 className="title-xl">
            {t('titleLine1')}
            <br />
            {t('titleLine2')}
          </h1>
          <p className="lead">{t('lead')}</p>
        </div>

        <div className="chips">
          <span className="chip">{t('players')}</span>
          <span className="chip chip--lavender">{t('liveQuiz')}</span>
        </div>
      </main>

      <div className="bottom-actions">
        <Button variant="primary" withArrow onClick={() => navigate('/host')}>
          {t('host')}
        </Button>
        <Button variant="secondary" onClick={() => navigate('/join')}>
          {t('join')}
        </Button>
      </div>
      <HomeIndicator />
    </div>
  );
}
