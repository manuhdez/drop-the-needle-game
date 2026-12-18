/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string;
  readonly VITE_BASE_PATH?: string;
  readonly VITE_CHALLENGE_MODE_ENABLED?: string;
  readonly VITE_TOKEN_SHOP_ENABLED?: string;
  readonly VITE_USE_MOCK?: string;
  readonly VITE_DEFAULT_PLAYLIST_URL?: string;
  readonly VITE_DEFAULT_LANGUAGE?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
