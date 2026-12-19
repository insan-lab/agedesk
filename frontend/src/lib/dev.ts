// Dev/mock-only URL switches for screenshots (e.g. ?open=newkey&step=backup).
// Always null in production builds.
const devTools = import.meta.env.DEV || import.meta.env.VITE_MOCK === '1';

export function devParam(name: string): string | null {
  if (!devTools || typeof location === 'undefined') return null;
  return new URLSearchParams(location.search).get(name);
}
