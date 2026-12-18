import { useTranslation } from 'react-i18next';
import type { PlayerView } from '../types/game';
import { PlayerBadge } from './ui';

export function PlayerRow({
  player,
  viewerId,
  targetCards,
  showTokens = true,
  rank,
  highlight = false,
}: {
  player: PlayerView;
  viewerId: string | null;
  targetCards: number;
  showTokens?: boolean;
  rank?: number;
  highlight?: boolean;
}) {
  const { t } = useTranslation('common');
  const isYou = player.id === viewerId;
  return (
    <div
      className="player-row"
      style={
        highlight
          ? { background: 'var(--lavender)', borderColor: 'rgba(24, 26, 23, 0.08)' }
          : undefined
      }
    >
      {rank !== undefined && (
        <span className="mono-sm" style={{ color: 'var(--muted)', width: 18, flexShrink: 0 }}>
          {String(rank).padStart(2, '0')}
        </span>
      )}
      <PlayerBadge seat={player.seat} />
      <span className="player-row__name">
        {player.nickname}
        {isYou ? ` · ${t('you')}` : ''}
      </span>
      <span className="player-row__stats">
        <span className="player-row__stat">
          {player.timeline.length} / {targetCards}
        </span>
        {showTokens && (
          <span className="player-row__stat">
            {player.tokens} {t('tokenShort')}
          </span>
        )}
      </span>
    </div>
  );
}
