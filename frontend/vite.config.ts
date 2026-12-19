import { mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Keep in sync with internal/app/csp.go (ContentSecurityPolicy). The meta
// tag is added to production builds only: Vite's dev server injects <style>
// tags and uses an HMR websocket.
const CSP =
  "default-src 'self'; script-src 'self'; style-src 'self'; " +
  "img-src 'self' data:; font-src 'self'; connect-src 'self'; media-src 'none'; " +
  "object-src 'none'; frame-src 'none'; worker-src 'none'; base-uri 'none'; " +
  "form-action 'none'";

function cspMeta(): Plugin {
  return {
    name: 'agedesk-csp-meta',
    apply: 'build',
    transformIndexHtml(html) {
      return html.replace(
        '<meta charset="UTF-8" />',
        `<meta charset="UTF-8" />\n    <meta http-equiv="Content-Security-Policy" content="${CSP}" />`,
      );
    },
  };
}

// main.go embeds frontend/dist; a committed placeholder keeps `go vet` and
// `go test ./...` working on a fresh checkout (Vite empties dist/).
function keepDist(): Plugin {
  return {
    name: 'agedesk-keep-dist',
    apply: 'build',
    closeBundle() {
      mkdirSync(resolve(import.meta.dirname, 'dist'), { recursive: true });
      writeFileSync(resolve(import.meta.dirname, 'dist/.gitkeep'), '');
    },
  };
}

export default defineConfig({
  plugins: [svelte(), cspMeta(), keepDist()],
  build: {
    // No data: URLs for fonts/images from the bundle (CSP font-src 'self').
    assetsInlineLimit: 0,
    // No inline <script>/modulepreload polyfill.
    modulePreload: { polyfill: false },
    target: 'es2022',
    sourcemap: false,
  },
  test: {
    include: ['src/**/*.test.ts'],
    environment: 'node',
  },
});
