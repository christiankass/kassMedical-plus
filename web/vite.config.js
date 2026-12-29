import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';

// Les écrans compilés vont dans internal/web/dist/app, d'où le serveur Go
// les intègre à son exécutable.
export default defineConfig({
  // Tailwind est compilé ici, dans l'application : aucun CDN, ça marche sans internet.
  plugins: [tailwindcss(), svelte()],
  build: {
    outDir: '../internal/web/dist/app',
    emptyOutDir: true,
  },
  server: {
    // En développement (npm run dev), l'API est servie par le serveur Go.
    proxy: { '/api': 'http://localhost:8080' },
  },
});
