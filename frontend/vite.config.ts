import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig(({ mode }) => {
  // Load all variables (including non-VITE_ dev settings) from .env files.
  const env = loadEnv(mode, '.', '');
  const proxyTarget = env.DEV_PROXY_TARGET || 'http://localhost:8080';
  const wsProxyTarget = proxyTarget.replace(/^http/, 'ws');

  return {
    base: env.VITE_BASE_PATH || '/',
    plugins: [react()],
    server: {
      port: Number(env.DEV_SERVER_PORT) || 5173,
      proxy: {
        '/api': proxyTarget,
        '/ws': { target: wsProxyTarget, ws: true },
      },
    },
  };
});
