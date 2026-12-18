import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { PLAYER_BADGE_STYLES } from '../lib/mockData';
import { LanguageSwitcher } from './LanguageSwitcher';

export function ArrowRight({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M4 10h11M11 5.5 15.5 10 11 14.5"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function ChevronLeft({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M12 4.5 6.5 10l5.5 5.5"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function AudioMark({ light = false }: { light?: boolean }) {
  const heights = [9, 16, 12, 6];
  return (
    <span className="audio-mark" aria-hidden="true">
      {heights.map((height, index) => (
        <span
          key={index}
          style={{ height, background: light ? 'var(--lime)' : 'var(--ink)' }}
        />
      ))}
    </span>
  );
}

export function Button({
  variant = 'primary',
  withArrow = false,
  className = '',
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'secondary' | 'dark';
  withArrow?: boolean;
}) {
  return (
    <button
      type="button"
      className={`btn btn--${variant} ${className}`}
      {...rest}
    >
      <span>{children}</span>
      {withArrow && <ArrowRight />}
    </button>
  );
}

export function Tag({
  children,
  color = 'default',
  mono = false,
}: {
  children: ReactNode;
  color?: 'default' | 'lavender' | 'sage' | 'white' | 'green' | 'lime' | 'outline';
  mono?: boolean;
}) {
  return (
    <span className={`tag ${color !== 'default' ? `tag--${color}` : ''} ${mono ? 'tag--mono' : ''}`}>
      {children}
    </span>
  );
}

export function AppHeader({
  variant = 'screen',
  title,
  backTo,
  onBack,
  indicator = false,
  right,
}: {
  variant?: 'screen' | 'wordmark';
  title?: string;
  backTo?: string;
  onBack?: () => void;
  indicator?: boolean;
  right?: ReactNode;
}) {
  const navigate = useNavigate();
  const { t } = useTranslation('common');

  const handleBack = () => {
    if (onBack) {
      onBack();
      return;
    }
    if (backTo) {
      navigate(backTo);
      return;
    }
    navigate(-1);
  };

  return (
    <header className="app-header">
      {variant === 'wordmark' ? (
        <div className="wordmark">
          <AudioMark />
          <span className="wordmark__text">DROP THE NEEDLE</span>
        </div>
      ) : (
        <div className="app-header__left">
          {(backTo || onBack) && (
            <button type="button" className="back-button" onClick={handleBack} aria-label={t('back')}>
              <ChevronLeft />
            </button>
          )}
          {indicator && <span className="session-dot" aria-hidden="true" />}
          <span className="header-title">{title}</span>
        </div>
      )}
      <div className="app-header__right">
        <LanguageSwitcher />
        {right}
      </div>
    </header>
  );
}

export function ScreenIntro({
  eyebrow,
  title,
  subtitle,
  size = 'lg',
}: {
  eyebrow: string;
  title: ReactNode;
  subtitle?: ReactNode;
  size?: 'lg' | 'md';
}) {
  return (
    <div className="intro">
      <span className="eyebrow">{eyebrow}</span>
      <h1 className={size === 'lg' ? 'title-lg' : 'title-md'}>{title}</h1>
      {subtitle && <p className="lead">{subtitle}</p>}
    </div>
  );
}

export function HomeIndicator() {
  return (
    <div className="home-indicator" aria-hidden="true">
      <div className="home-indicator__bar" />
    </div>
  );
}

export function PlayerBadge({
  seat,
  small = false,
  glyph,
}: {
  seat: number;
  small?: boolean;
  glyph?: string;
}) {
  const style = PLAYER_BADGE_STYLES[seat % PLAYER_BADGE_STYLES.length];
  return (
    <span
      className={`player-badge ${small ? 'player-badge--sm' : ''}`}
      style={{ background: style.bg }}
      aria-hidden="true"
    >
      {glyph ?? style.glyph}
    </span>
  );
}

export function ProgressSegments({ total, filled }: { total: number; filled: number }) {
  const { t } = useTranslation('common');
  return (
    <div
      className="progress-segments"
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={total}
      aria-valuenow={Math.min(filled, total)}
      aria-label={t('progressLabel', { filled, total })}
    >
      {Array.from({ length: total }).map((_, index) => (
        <span
          key={index}
          className={`progress-segments__seg ${index < filled ? 'progress-segments__seg--filled' : ''}`}
        />
      ))}
    </div>
  );
}

export function TokenChip({ tokens, compact = false }: { tokens: number; compact?: boolean }) {
  const { t } = useTranslation('common');
  const label = compact ? t('tokenShort') : tokens === 1 ? t('token') : t('tokens');
  return (
    <span className="token-chip">
      <span className="token-chip__dot" aria-hidden="true" />
      <span>
        {tokens} {label}
      </span>
    </span>
  );
}

export function LoadingScreen({ label }: { label?: string }) {
  const { t } = useTranslation('common');
  return (
    <div className="screen">
      <div className="center-screen">
        <div className="spinner" aria-hidden="true" />
        <p className="body-sm">{label ?? t('loadingRoom')}</p>
      </div>
    </div>
  );
}
