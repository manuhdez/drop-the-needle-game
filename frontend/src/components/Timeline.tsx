import { useTranslation } from 'react-i18next';
import type { TimelineCard as TimelineCardType } from '../types/game';

export function TimelineCard({
  card,
  state = 'default',
}: {
  card: TimelineCardType;
  state?: 'default' | 'kept' | 'stolen';
}) {
  return (
    <div className={`timeline-card timeline-card--${state}`}>
      <span className="timeline-card__year">{card.year}</span>
      {!card.isStarting && (card.title || card.artist) && (
        <span className="timeline-card__song">
          <span className="timeline-card__title">{card.title}</span>
          <span className="timeline-card__artist">{card.artist}</span>
        </span>
      )}
    </div>
  );
}

export function TimelineGap({
  onClick,
  disabled = false,
  label,
  selected = false,
}: {
  onClick?: () => void;
  disabled?: boolean;
  label?: string;
  selected?: boolean;
}) {
  const { t } = useTranslation('game');
  const text = label ?? t('timeline.placeHere');
  if (onClick && !disabled) {
    return (
      <button
        type="button"
        className="timeline-gap"
        onClick={onClick}
        aria-pressed={selected}
      >
        {text}
      </button>
    );
  }
  return <div className="timeline-gap">{text}</div>;
}

export function TimelineSlot({
  variant,
  label,
  title,
  chosen = true,
}: {
  variant: 'pick' | 'challenge';
  label: string;
  title: string;
  chosen?: boolean;
}) {
  return (
    <div className={`timeline-slot timeline-slot--${variant}`} style={chosen ? undefined : { opacity: 0.55 }}>
      <span className="timeline-slot__mark" aria-hidden="true">
        ?
      </span>
      <span className="timeline-slot__text">
        <span className="timeline-slot__label">{label}</span>
        <span className="timeline-slot__title">{title}</span>
      </span>
    </div>
  );
}

export function Timeline({
  cards,
  highlightCardId,
  highlightKind = 'kept',
}: {
  cards: TimelineCardType[];
  highlightCardId?: string | null;
  highlightKind?: 'kept' | 'stolen';
}) {
  return (
    <div className="timeline">
      {cards.map((card) => (
        <TimelineCard
          key={card.id}
          card={card}
          state={highlightCardId && card.id === highlightCardId ? highlightKind : 'default'}
        />
      ))}
    </div>
  );
}
