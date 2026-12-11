import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { tanstackRouter } from '@tanstack/router-plugin/vite';
import path from 'path';

// The devenv shell sets API_TARGET to this worktree's server, and the devenv
// vite process passes its port (docs/agents/dev-instance.md). Outside devenv,
// the API defaults to the main checkout's http://localhost:8000.
const apiTarget = process.env.API_TARGET ?? 'http://localhost:8000';

export default defineConfig({
  plugins: [
    tanstackRouter({
      routesDirectory: './src/routes',
      routeFileIgnorePattern: '\\.(test|spec)\\.(ts|tsx)$',
    }),
    react(),
  ],
  resolve: {
    alias: { '@': path.resolve(__dirname, './src') },
  },
  server: {
    host: true,
    port: 3000,
    proxy: {
      '/api': apiTarget,
      '/static': apiTarget,
      '/health': apiTarget,
    },
  },
  build: {
    outDir: 'dist',
    chunkSizeWarningLimit: 1500,
  },
});
