import { defineConfig } from 'vite';

export default defineConfig({
  base: './',
  server: { host: '127.0.0.1', strictPort: true, port: 34115 },
  build: { target: 'es2020', sourcemap: false, outDir: 'dist' }
});
