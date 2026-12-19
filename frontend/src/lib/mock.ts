// In-memory stand-in for the Go backend, used only by `vite dev` without
// Wails (UI development and screenshots). Loaded via a dynamic import behind
// import.meta.env.DEV, so production builds never contain it.
//
// URL parameters: ?mock=full|new|locked|setup  &theme=light|dark  &lang=en|bn
/* eslint-disable @typescript-eslint/no-explicit-any */

type Handler = (...args: any[]) => any;

const CHARS = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l';
function fakeKey(prefix: string, len: number, seed: number): string {
  let s = prefix;
  let x = seed;
  while (s.length < len) {
    x = (x * 1103515245 + 12345) & 0x7fffffff;
    s += CHARS[x % 32];
  }
  return s;
}

export function installMock(params: URLSearchParams) {
  const scenario = params.get('mock') ?? 'full';
  const now = Date.now();
  const listeners = new Map<string, Set<(...d: any[]) => void>>();
  const emit = (ev: string, ...d: any[]) => listeners.get(ev)?.forEach((cb) => cb(...d));

  const settings: any = {
    theme: params.get('theme') ?? 'system',
    language: params.get('lang') ?? 'en',
    mode: params.get('advanced') ? 'advanced' : 'simple',
    autoLockMinutes: 10,
    clipboardClearSeconds: 45,
    privateOutput: true,
    pqPolicy: 'allow-insecure',
    armorFiles: false,
    setup: { publicShared: scenario === 'full', dismissed: false },
  };
  const pq = fakeKey('age1pq1', 1959, 7);
  const keys: any[] =
    scenario === 'new'
      ? [
          {
            id: 'K7QX-2M4P-HV9C-3TRA', label: 'Work key', createdMs: now - 3_600_000, type: 'pq', public: pq,
            badge: { short: 'PQ', detail: 'Post-quantum', pq: 'yes' }, backedUp: true, sshEncrypted: false,
          },
        ]
      : [
          {
            id: 'K7QX-2M4P-HV9C-3TRA', label: 'Work key', createdMs: now - 86_400_000 * 30, type: 'pq', public: pq,
            badge: { short: 'PQ', detail: 'Post-quantum', pq: 'yes' }, backedUp: true, sshEncrypted: false,
          },
          {
            id: 'B2DN-8WQL-5ZKE-MV3Y', label: 'Old key', createdMs: now - 86_400_000 * 400, type: 'x25519',
            public: fakeKey('age1', 62, 3), badge: { short: 'X25519', detail: 'Classic X25519', pq: 'no' },
            backedUp: true, sshEncrypted: false,
          },
        ];
  const history: any[] =
    scenario === 'new'
      ? []
      : [
          { timeMs: now - 2 * 60_000, action: 'encrypt', name: 'Q4-budget.xlsx.age', protection: 'pq' },
          { timeMs: new Date().setHours(11, 20, 0, 0), action: 'decrypt', name: 'contracts.tar.age', protection: 'pq' },
          { timeMs: now - 86_400_000, action: 'encrypt', name: 'wifi-passwords.txt.age', protection: 'passphrase' },
          { timeMs: now - 86_400_000 * 7, action: 'decrypt', name: 'old-backup.tar.gz.age', protection: 'classic' },
        ];
  const groups: any[] = scenario === 'new' ? [] : [{ id: 'g1', name: 'IT team', members: [], keys: 8, class: 'pq' }];
  const vault: any = {
    exists: scenario !== 'setup',
    unlocked: scenario === 'full' || scenario === 'new',
    keyCount: keys.length,
    autoLockMinutes: 10,
    countdown: { deadlineMs: 0, secondsLeft: 0 },
    historyEnabled: true,
  };
  const touch = () => {
    vault.countdown = vault.unlocked && settings.autoLockMinutes
      ? { deadlineMs: Date.now() + settings.autoLockMinutes * 60_000 - 30_000, secondsLeft: settings.autoLockMinutes * 60 - 30 }
      : { deadlineMs: 0, secondsLeft: 0 };
    return vault.countdown;
  };
  touch();
  const err = (kind: string) =>
    Promise.reject({ kind, message: `errors.${kind}.message`, next: `errors.${kind}.next`, technical: 'mock' });
  const locked = () => !vault.unlocked && err('vault-locked');

  const services: Record<string, Record<string, Handler>> = {
    SystemService: {
      Info: () => ({ version: '0.1.0-dev', ageVersion: 'v1.4.0', os: 'linux', dataDir: '/mock', network: 'none' }),
      TakeOpenPaths: () => [],
      ClassifyPaths: (ps: string[]) => ps.map((p) => ({ path: p, name: p, isDir: false, isAge: p.endsWith('.age') })),
    },
    SettingsService: {
      Get: () => ({ ...settings }),
      SetMode: (m: string) => ((settings.mode = m), { ...settings }),
      SetTheme: (v: string) => ((settings.theme = v), { ...settings }),
      SetLanguage: (v: string) => ((settings.language = v), { ...settings }),
      SetAutoLock: (m: number) => ((settings.autoLockMinutes = m), (vault.autoLockMinutes = m), touch(), { ...settings }),
      DismissSetup: () => ((settings.setup.dismissed = true), { ...settings }),
      MarkPublicShared: () => ((settings.setup.publicShared = true), { ...settings }),
    },
    VaultService: {
      Status: () => ({ ...vault }),
      Unlock: (p: string) => {
        if (p === 'wrong') return err('wrong-vault-passphrase');
        vault.unlocked = true;
        touch();
        setTimeout(() => emit('vault:unlocked'), 0);
        return new Promise((r) => setTimeout(() => r({ ...vault }), 400));
      },
      Lock: () => {
        vault.unlocked = false;
        touch();
        setTimeout(() => emit('vault:locked'), 0);
      },
      Touch: () => touch(),
      History: () => (vault.unlocked ? history : []),
    },
    KeysService: { List: () => locked() || keys },
    ContactsService: { List: () => ({ contacts: [], groups }) },
    PassService: {
      Policy: () => ({ vaultWords: 8, backupWords: 10, fileWords: 10, minScore: 3 }),
      Generate: (n: number) => Array.from({ length: n }, (_, i) => ['orbit', 'maple', 'ferry', 'abandon', 'cable', 'tunnel', 'river', 'zone', 'acid', 'quiz'][i % 10]).join('-'),
      Estimate: (p: string) => {
        const score = Math.min(4, Math.floor(p.length / 6));
        return { bits: p.length * 4, score, feedback: score < 3 ? ['use-generator'] : [], ok: score >= 3 };
      },
    },
    ClipboardService: { CopySecret: () => ({ clearsInSeconds: 45 }), CopyPublic: () => ({ clearsInSeconds: 0 }) },
  };

  const app: any = {};
  for (const [svc, methods] of Object.entries(services)) {
    app[svc] = new Proxy(methods, {
      get: (target, name: string) => {
        const h = target[name];
        return (...args: any[]) => {
          if (!h) return err('not-implemented');
          try {
            return Promise.resolve(h(...args));
          } catch (e) {
            return Promise.reject(e);
          }
        };
      },
    });
  }
  for (const svc of ['PluginsService', 'CryptoService']) {
    app[svc] = new Proxy({}, { get: () => () => err('not-implemented') });
  }
  (window as any).go = { app };
  (window as any).runtime = {
    EventsOnMultiple: (ev: string, cb: (...d: any[]) => void) => {
      if (!listeners.has(ev)) listeners.set(ev, new Set());
      listeners.get(ev)!.add(cb);
      return () => listeners.get(ev)?.delete(cb);
    },
    EventsOff: (ev: string) => listeners.delete(ev),
    EventsOffAll: () => listeners.clear(),
    EventsEmit: (ev: string, ...d: any[]) => emit(ev, ...d),
  };
}
