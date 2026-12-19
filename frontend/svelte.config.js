import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

export default {
  preprocess: vitePreprocess(),
  compilerOptions: {
    // Component CSS goes into the bundled stylesheet, never inline <style>
    // (CSP style-src 'self').
    css: 'external',
  },
};
