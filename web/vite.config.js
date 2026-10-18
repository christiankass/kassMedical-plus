import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Les écrans compilés vont dans internal/web/dist/app, d'où le serveur Go
// les intègre à son exécutable.
export default defineConfig({
  plugins: [svelte()],
  build: {
    outDir: '../internal/web/dist/app',
    emptyOutDir: true,
  },
  server: {
    // En développement (npm run dev), l'API est servie par le serveur Go.
    proxy: { '/api': 'http://localhost:8080' },
  },
});
