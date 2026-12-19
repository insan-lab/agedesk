// Pure formatting helpers (unit-tested).

/** shortKey splits a long key for display: head, hidden count, tail (D-026, E-01). */
export function shortKey(key: string, head = 16, tail = 8): { head: string; hidden: number; tail: string } {
  const chars = Array.from(key);
  if (chars.length <= head + tail + 4) return { head: key, hidden: 0, tail: '' };
  return {
    head: chars.slice(0, head).join(''),
    hidden: chars.length - head - tail,
    tail: chars.slice(chars.length - tail).join(''),
  };
}

export type When =
  | { kind: 'justNow' }
  | { kind: 'minutesAgo'; count: number }
  | { kind: 'today'; time: string }
  | { kind: 'yesterday' }
  | { kind: 'date'; date: string };

/** relativeTime classifies a timestamp like the Home mockup ("2 min ago", "Today, 11:20", "Yesterday", "12 Dec"). */
export function relativeTime(ms: number, now: number, locale = 'en-GB'): When {
  const diff = now - ms;
  if (diff < 60_000) return { kind: 'justNow' };
  if (diff < 60 * 60_000) return { kind: 'minutesAgo', count: Math.floor(diff / 60_000) };
  const d = new Date(ms);
  const n = new Date(now);
  const sameDay = (a: Date, b: Date) =>
    a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  if (sameDay(d, n)) {
    return { kind: 'today', time: d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit', hour12: false }) };
  }
  const y = new Date(now);
  y.setDate(y.getDate() - 1);
  if (sameDay(d, y)) return { kind: 'yesterday' };
  const opts: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short' };
  if (d.getFullYear() !== n.getFullYear()) opts.year = 'numeric';
  return { kind: 'date', date: d.toLocaleDateString(locale, opts) };
}

/** formatDate is the short date used for "Backed up 12 Dec". */
export function formatDate(ms: number, locale = 'en-GB'): string {
  return new Date(ms).toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' });
}

/** lockCountdown turns seconds left into the sidebar unit. */
export function lockCountdown(secondsLeft: number): { unit: 'minutes' | 'seconds'; count: number } {
  if (secondsLeft >= 60) return { unit: 'minutes', count: Math.ceil(secondsLeft / 60) };
  return { unit: 'seconds', count: Math.max(0, Math.ceil(secondsLeft)) };
}

/** formatBytes: 1536 → "1.5 KB" (decimal units like the mockups: "2.4 MB"). */
export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return '–';
  if (n < 1000) return `${Math.round(n)} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = n / 1000;
  let i = 0;
  while (v >= 1000 && i < units.length - 1) {
    v /= 1000;
    i++;
  }
  return `${v >= 100 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** etaParts turns seconds left into a unit for "About 4 seconds left"; null = unknown. */
export function etaParts(seconds: number): { unit: 'seconds' | 'minutes' | 'hours'; count: number } | null {
  if (!(seconds >= 0)) return null;
  if (seconds < 60) return { unit: 'seconds', count: Math.max(1, Math.round(seconds)) };
  if (seconds < 3600) return { unit: 'minutes', count: Math.round(seconds / 60) };
  return { unit: 'hours', count: Math.round(seconds / 3600) };
}
