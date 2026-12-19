import './styles/base.css';
import { mount } from 'svelte';
import App from './App.svelte';
import { hasBackend } from './lib/api';
import { init } from './lib/session.svelte';

async function start() {
  // Development without Wails (vite dev server, `vite build --mode mock`
  // for screenshots): install the in-memory mock backend. Production builds
  // have neither flag, so the mock is dropped from the bundle.
  if ((import.meta.env.DEV || import.meta.env.VITE_MOCK === '1') && !hasBackend()) {
    const { installMock } = await import('./lib/mock');
    installMock(new URLSearchParams(location.search));
  }
  const app = mount(App, { target: document.getElementById('app')! });
  await init();
  return app;
}

void start();
