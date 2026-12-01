import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import { mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

const distDir = resolve(process.cwd(), '../internal/web/dist');

export default defineConfig({
  plugins: [
    react(),
    {
      name: 'restore-dist-placeholder',
      closeBundle() {
        mkdirSync(distDir, { recursive: true });
        writeFileSync(resolve(distDir, '.gitkeep'), '');
      },
    },
  ],
  build: {
    outDir: distDir,
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
      '/metrics': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: './src/test/setup.ts',
    server: {
      deps: {
        inline: ['@gravity-ui/uikit', '@gravity-ui/icons', '@gravity-ui/navigation'],
      },
    },
  },
});
