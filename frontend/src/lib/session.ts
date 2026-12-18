const SESSION_KEY = 'dtn_session_v1';
const NICKNAME_KEY = 'dtn_nickname_v1';

export interface StoredSession {
  code: string;
  playerId: string;
}

export function getSession(): StoredSession | null {
  try {
    const raw = sessionStorage.getItem(SESSION_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as StoredSession;
    if (!parsed?.code || !parsed?.playerId) return null;
    return parsed;
  } catch {
    return null;
  }
}

export function getSessionForRoom(code: string): StoredSession | null {
  const session = getSession();
  if (!session) return null;
  return session.code.toUpperCase() === code.toUpperCase() ? session : null;
}

export function setSession(session: StoredSession) {
  sessionStorage.setItem(SESSION_KEY, JSON.stringify(session));
}

export function clearSession() {
  sessionStorage.removeItem(SESSION_KEY);
}

export function getLastNickname(): string {
  return localStorage.getItem(NICKNAME_KEY) ?? '';
}

export function rememberNickname(nickname: string) {
  localStorage.setItem(NICKNAME_KEY, nickname);
}
