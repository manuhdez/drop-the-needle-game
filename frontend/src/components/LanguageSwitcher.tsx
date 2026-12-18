import { useTranslation } from 'react-i18next';
import { setLanguage, type Language } from '../i18n';

/** Compact language toggle shown in the app header. */
export function LanguageSwitcher() {
  const { i18n, t } = useTranslation('common');
  const current: Language = i18n.resolvedLanguage === 'en' ? 'en' : 'es';
  const next: Language = current === 'es' ? 'en' : 'es';

  return (
    <button
      type="button"
      className="language-toggle"
      onClick={() => setLanguage(next)}
      aria-label={`${t('language')}: ${current.toUpperCase()}`}
      title={t('language')}
    >
      {current.toUpperCase()}
    </button>
  );
}
