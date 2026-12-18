import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';

import enCommon from './locales/en/common.json';
import enLanding from './locales/en/landing.json';
import enHost from './locales/en/host.json';
import enJoin from './locales/en/join.json';
import enLobby from './locales/en/lobby.json';
import enGame from './locales/en/game.json';
import enErrors from './locales/en/errors.json';

import esCommon from './locales/es/common.json';
import esLanding from './locales/es/landing.json';
import esHost from './locales/es/host.json';
import esJoin from './locales/es/join.json';
import esLobby from './locales/es/lobby.json';
import esGame from './locales/es/game.json';
import esErrors from './locales/es/errors.json';

export const SUPPORTED_LANGUAGES = ['es', 'en'] as const;
export type Language = (typeof SUPPORTED_LANGUAGES)[number];

const LANGUAGE_KEY = 'dtn_language_v1';
const DEFAULT_LANGUAGE = (import.meta.env.VITE_DEFAULT_LANGUAGE || 'es') as Language;

function readStoredLanguage(): Language | null {
  try {
    const stored = localStorage.getItem(LANGUAGE_KEY);
    return stored === 'es' || stored === 'en' ? stored : null;
  } catch {
    return null;
  }
}

const resources = {
  en: {
    common: enCommon,
    landing: enLanding,
    host: enHost,
    join: enJoin,
    lobby: enLobby,
    game: enGame,
    errors: enErrors,
  },
  es: {
    common: esCommon,
    landing: esLanding,
    host: esHost,
    join: esJoin,
    lobby: esLobby,
    game: esGame,
    errors: esErrors,
  },
};

void i18n.use(initReactI18next).init({
  resources,
  lng: readStoredLanguage() ?? (SUPPORTED_LANGUAGES.includes(DEFAULT_LANGUAGE) ? DEFAULT_LANGUAGE : 'es'),
  fallbackLng: 'en',
  ns: ['common', 'landing', 'host', 'join', 'lobby', 'game', 'errors'],
  defaultNS: 'common',
  interpolation: {
    escapeValue: false,
  },
});

export function setLanguage(language: Language) {
  void i18n.changeLanguage(language);
  try {
    localStorage.setItem(LANGUAGE_KEY, language);
  } catch {
    // Ignore storage failures (private mode, disabled storage).
  }
  document.documentElement.lang = language;
}

document.documentElement.lang = i18n.resolvedLanguage === 'en' ? 'en' : 'es';

export default i18n;
