/**
 * Feature flags, driven by Vite environment variables (see frontend/.env).
 *
 * Challenge mode is disabled by default: the backend resolves a pick straight
 * into the reveal without a challenge window. Set VITE_CHALLENGE_MODE_ENABLED=true
 * to re-enable the challenge UI once the server supports it again.
 */
export const CHALLENGE_MODE_ENABLED =
  import.meta.env.VITE_CHALLENGE_MODE_ENABLED === 'true';
