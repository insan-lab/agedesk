// In-memory stand-in for the Go backend, used only by `vite dev` without
// Wails (UI development and screenshots). Loaded via a dynamic import behind
// import.meta.env.DEV, so production builds never contain it.
//
// URL parameters: ?mock=full|new|locked|setup  &theme=light|dark  &lang=en|bn
//                 &advanced=1  &open=<dialog>  &step=<wizard step>
/* eslint-disable @typescript-eslint/no-explicit-any */

type Handler = (...args: any[]) => any;

const CHARS = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l';
function fakeKey(prefix: string, len: number, seed: number): string {
  let s = prefix;
  let x = seed;
  while (s.length < len) {
    x = (x * 1103515245 + 12345) & 0x7fffffff;
    s += CHARS[(x >> 16) % 32];
  }
  return s;
}

/** A QR-looking SVG (not a real code) for screenshots. */
function fakeQR(modules: number, seed: number): string {
  let x = seed;
  let rects = '';
  const finder = (cx: number, cy: number) =>
    `<rect x="${cx}" y="${cy}" width="7" height="7"/><rect x="${cx + 1}" y="${cy + 1}" width="5" height="5" fill="#fff"/><rect x="${cx + 2}" y="${cy + 2}" width="3" height="3"/>`;
  for (let r = 0; r < modules; r++) {
    for (let c = 0; c < modules; c++) {
      x = (x * 1103515245 + 12345) & 0x7fffffff;
      const inFinder = (r < 8 && c < 8) || (r < 8 && c >= modules - 8) || (r >= modules - 8 && c < 8);
      if (!inFinder && (x >> 16) % 2) rects += `<rect x="${c}" y="${r}" width="1" height="1"/>`;
    }
  }
  const n = modules + 8;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-4 -4 ${n} ${n}" shape-rendering="crispEdges"><rect x="-4" y="-4" width="${n}" height="${n}" fill="#fff"/>${finder(0, 0)}${finder(modules - 7, 0)}${finder(0, modules - 7)}${rects}</svg>`;
  return 'data:image/svg+xml;base64,' + btoa(svg);
}

function textImage(lines: string[]): string {
  const w = Math.max(...lines.map((l) => l.length)) * 8 + 20;
  const h = lines.length * 20 + 16;
  const t = lines
    .map((l, i) => `<text x="10" y="${22 + i * 20}" font-family="monospace" font-size="13">${l}</text>`)
    .join('');
  return 'data:image/svg+xml;base64,' + btoa(`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><rect width="100%" height="100%" fill="#fff"/>${t}</svg>`);
}

export function installMock(params: URLSearchParams) {
  const scenario = params.get('mock') ?? 'full';
  const now = Date.now();
  const listeners = new Map<string, Set<(...d: any[]) => void>>();
  const emit = (ev: string, ...d: any[]) => listeners.get(ev)?.forEach((cb) => cb(...d));
  const day = 86_400_000;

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
  const badgePQ = { short: 'PQ', detail: 'Post-quantum', pq: 'yes' };
  let keys: any[] =
    scenario === 'setup'
      ? []
      : scenario === 'new'
        ? [
            {
              id: 'K7QX-2M4P-HV9C-3TRA', label: 'Work key', createdMs: now - 3_600_000, type: 'pq', public: pq,
              badge: badgePQ, backedUp: true, backup: { timeMs: now - 3_000_000, kind: 'file', testedMs: now - 3_000_000 },
              sshEncrypted: false,
            },
          ]
        : [
            {
              id: 'K7QX-2M4P-HV9C-3TRA', label: 'Work key', createdMs: now - day * 30, type: 'pq', public: pq,
              badge: badgePQ, backedUp: true, backup: { timeMs: now - day * 7, kind: 'file', testedMs: now - day * 7 },
              sshEncrypted: false,
            },
            {
              id: 'B2DN-8WQL-5ZKE-MV3Y', label: 'Old key', createdMs: now - day * 400, type: 'x25519',
              public: fakeKey('age1', 62, 3), badge: { short: 'X25519', detail: 'Classic X25519', pq: 'no' },
              backedUp: true, backup: { timeMs: now - day * 380, kind: 'paper', testedMs: 0 }, sshEncrypted: false,
            },
            {
              id: 'Y5CK-ZR2M-QW8D-4LAE', label: 'YubiKey 5C', createdMs: now - day * 40, type: 'plugin', plugin: 'yubikey',
              public: fakeKey('age1yubikey1q', 62, 9), badge: { short: 'Plugin', detail: 'Hardware · classic', pq: 'no' },
              backedUp: false, sshEncrypted: false,
            },
            {
              id: 'S3HN-6TQP-9XWB-2KDM', label: 'Laptop SSH', createdMs: now - day * 3, type: 'ssh-ed25519',
              public: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOq3fN8mKx2hQ', badge: { short: 'SSH', detail: 'SSH ed25519', pq: 'no' },
              backedUp: false, sshEncrypted: true, sshFingerprint: 'SHA256:3fq9Zp1wQm4rK0e2vXyL8hT6sNcB7uJdA5gHiOoPlE',
            },
          ];
  const history: any[] =
    scenario === 'new' || scenario === 'setup'
      ? []
      : [
          { timeMs: now - 2 * 60_000, action: 'encrypt', name: 'Q4-budget.xlsx.age', protection: 'pq' },
          { timeMs: new Date().setHours(11, 20, 0, 0), action: 'decrypt', name: 'contracts.tar.age', protection: 'pq' },
          { timeMs: now - day, action: 'encrypt', name: 'wifi-passwords.txt.age', protection: 'passphrase' },
          { timeMs: now - day * 7, action: 'decrypt', name: 'old-backup.tar.gz.age', protection: 'classic' },
        ];
  const rec = (text: string, cls: string, kind: string, extra: any = {}) => ({
    text, kind, class: cls, pq: cls === 'pq', length: text.length, ...extra,
  });
  let contacts: any[] = [];
  let groups: any[] = [];
  let nextId = 100;
  if (scenario === 'full') {
    const names = ['Me (Work key)', 'IT recovery key', 'Tanvir', 'Mariam', 'Imran', 'Farhana', 'Nusrat', 'Rafiq'];
    contacts = names.map((n, i) => ({
      id: `c${i}`, name: n, addedMs: now - day * (i < 3 ? 1 : 2 + i), mine: i === 0,
      recipient: rec(i === 0 ? pq : fakeKey('age1pq1', 1959, 20 + i), 'pq', 'pq'),
    }));
    contacts.push(
      { id: 'c8', name: 'Nadia', addedMs: now - day * 9, mine: false, recipient: rec(fakeKey('age1', 62, 41), 'classic', 'x25519') },
      { id: 'c9', name: 'Board chair', addedMs: now - day * 9, mine: false, recipient: rec(fakeKey('age1', 62, 42), 'classic', 'x25519') },
      {
        id: 'c10', name: 'Server deploy', addedMs: now - day * 12, mine: false,
        recipient: rec('ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIK2mN7qZ', 'classic', 'ssh-ed25519', { fingerprint: 'SHA256:Qm4rK0e2vXyL8h' }),
      },
    );
    groups = [
      { id: 'g1', name: 'IT team', members: ['c0', 'c1', 'c2', 'c3', 'c4', 'c5', 'c6', 'c7'] },
      { id: 'g2', name: 'Board', members: ['c8', 'c9', 'c10'] },
      { id: 'g3', name: 'IT recovery', members: ['c1'] },
    ];
  }
  const groupDTO = (g: any) => {
    const ms = g.members.map((m: string) => contacts.find((c) => c.id === m)).filter(Boolean);
    const cls = ms.length ? (ms.some((c: any) => c.recipient.class === 'pq') ? 'pq' : 'classic') : '';
    return { ...g, members: [...g.members], keys: ms.length, class: cls };
  };
  const plugins: any[] = [
    { name: 'yubikey', path: '/usr/local/bin/age-plugin-yubikey', sha256: 'b3f1c2a9d0e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0', shadowed: [], trust: 'approved', approvedMs: now - day * 40 },
    { name: 'tpm', path: '/usr/bin/age-plugin-tpm', sha256: '0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b2a1f0e9d8c7b6a5f4e3d2c1b0a9f', shadowed: [], trust: 'unknown' },
  ];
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
  const err = (kind: string, params?: any) =>
    Promise.reject({ kind, message: `errors.${kind}.message`, next: `errors.${kind}.next`, technical: 'mock', params });
  const locked = () => !vault.unlocked && err('vault-locked');
  const status = () => ({ ...vault, keyCount: keys.length });
  const key = (id: string) => keys.find((k) => k.id === id);
  const strong = (p: string) => p.length >= 20;
  const newKey = (label: string, type = 'pq', extra: any = {}) => {
    const k = {
      id: `N${nextId++}-AAAA-BBBB-CCCC`, label, createdMs: Date.now(), type,
      public: type === 'pq' ? fakeKey('age1pq1', 1959, nextId) : fakeKey('age1', 62, nextId),
      badge: type === 'pq' ? badgePQ : { short: 'X25519', detail: 'Classic X25519', pq: 'no' },
      backedUp: false, sshEncrypted: false, ...extra,
    };
    keys.push(k);
    return k;
  };
  const record = (id: string, kind: string, tested = false) => {
    const k = key(id);
    if (!k) return;
    k.backedUp = true;
    k.backup = { timeMs: Date.now(), kind, testedMs: tested ? Date.now() : (k.backup?.testedMs ?? 0) };
  };
  const delay = <T>(v: T, ms = 300) => new Promise<T>((r) => setTimeout(() => r(v), ms));


  // ---- Encrypt (M4-A) ----
  const jobs = new Map<string, { timer: any; cancel: () => void }>();
  let jobSeq = 0;
  const klass = (cs: string[]) => (cs.includes('pq') && cs.includes('classic') ? 'mixed' : cs.includes('pq') ? 'pq' : cs.includes('classic') ? 'classic' : '');
  const crypto: Record<string, Handler> = {
    CheckRecipients: (sel: any) => {
      const items: any[] = [];
      const texts = new Set<string>();
      (sel.contacts ?? []).forEach((id: string) => {
        const c = contacts.find((x) => x.id === id);
        if (c) (items.push({ ref: `c:${id}`, kind: 'contact', name: c.name, class: c.recipient.class, keys: 1 }), texts.add(c.recipient.text));
      });
      (sel.groups ?? []).forEach((id: string) => {
        const g = groups.find((x) => x.id === id);
        if (!g) return;
        const d = groupDTO(g);
        g.members.forEach((m: string) => texts.add(contacts.find((c) => c.id === m)?.recipient.text ?? m));
        items.push({ ref: `g:${id}`, kind: 'group', name: g.name, class: d.class, keys: d.keys });
      });
      (sel.keys ?? []).forEach((k: string, i: number) => {
        texts.add(k);
        items.push({ ref: `k:${i}`, kind: 'key', text: k, class: k.startsWith('age1pq1') ? 'pq' : 'classic', keys: 1 });
      });
      const k = klass(items.map((i) => i.class));
      if (sel.includeMyself && k !== 'mixed') {
        texts.add(pq);
        items.push({ ref: 'me', kind: 'me', class: 'pq', keys: 1 });
      }
      const cls = klass(items.map((i) => i.class));
      const out: any = { keys: texts.size, class: cls === 'mixed' ? '' : cls, items, offenders: [], tags: 0, plugins: [], needsClassicConfirm: cls === 'classic' && settings.mode === 'simple' };
      if (cls === 'mixed') {
        out.offenders = items.filter((i) => i.class === 'classic').map((i) => i.ref);
        out.error = { kind: 'mixed-pq-classic', message: 'errors.mixed-pq-classic.message', next: 'errors.mixed-pq-classic.next', technical: 'mock' };
      } else if (!items.length) {
        out.error = { kind: 'no-recipients', message: 'errors.no-recipients.message', next: 'errors.no-recipients.next', technical: 'mock' };
      }
      return out;
    },
    Plan: (paths: string[], outDir: string, pack: string) =>
      paths.map((p) => {
        const isDir = p.endsWith('/');
        const name = p.replace(/\/$/, '').split('/').pop() ?? p;
        const outName = isDir ? `${name}.${pack || 'tar'}.age` : `${name}.age`;
        return { path: p, name, isDir, size: isDir ? 41_600_000 : name.includes('big') ? 4_100_000_000 : 2_400_000, files: isDir ? 38 : 0, output: `${outDir || '/home/you/Documents'}/${outName}`, outName, renamed: false, replaces: false };
      }),
    StartEncrypt: (req: any) => {
      const id = `job-${++jobSeq}`;
      const total = (req.paths as string[]).reduce((a, p) => a + (p.endsWith('/') ? 41_600_000 : p.includes('big') ? 4_100_000_000 : 2_400_000), 0);
      let bytes = 0;
      const stop = () => clearInterval(timer);
      const timer = setInterval(() => {
        bytes = Math.min(total, bytes + total / 40);
        const item = Math.min(req.paths.length, Math.floor((bytes / total) * req.paths.length) + 1);
        emit('job:progress', { id, bytes, total, speed: 412_000_000, eta: Math.round(((total - bytes) / 412_000_000) * 10), item, items: req.paths.length, name: (req.paths[item - 1] ?? '').replace(/\/$/, '').split('/').pop() + '.age' });
        if (bytes >= total) {
          stop();
          emit('job:done', { id, ok: req.paths.length, failed: 0, results: req.paths.map((p: string) => ({ input: p, output: p.replace(/\/$/, '') + (p.endsWith('/') ? '.tar.age' : '.age'), bytes: 1000, deleted: req.deleteOriginal })) });
        }
      }, params.get('freeze') ? 1_000_000 : 120);
      jobs.set(id, { timer, cancel: stop });
      if (params.get('freeze')) {
        // Screenshots: show the dialog mid-way.
        setTimeout(() => emit('job:progress', { id, bytes: total * 0.68, total, speed: 412_000_000, eta: 4, item: req.paths.length, items: req.paths.length, name: 'contracts.tar.age' }), 50);
      }
      return id;
    },
    Cancel: (id: string) => {
      jobs.get(id)?.cancel();
      emit('job:error', { id, error: { kind: 'canceled', message: 'errors.canceled.message', next: 'errors.canceled.next' }, results: [] });
    },
    EncryptText: (req: any) => {
      const armored = '-----BEGIN AGE ENCRYPTED FILE-----\n' + 'YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNjcnlwdCBQa3JhRh'.repeat(3).match(/.{1,64}/g)!.join('\n') + '\n-----END AGE ENCRYPTED FILE-----\n';
      return { armored, chars: armored.length, keys: 1 };
    },
    SaveText: () => undefined,
    ReadRecipientsFile: () => ({ keys: [fakeKey('age1pq1', 1959, 61)], skipped: 0 }),

    // ---- Decrypt / Inspect (M4-B). Names steer the mock: "wifi" = passphrase file, "board" = locked for
    // someone else, "broken" = damaged, "*.tar.age" = packed folder, "png" = image. ----
    PlanDecrypt: (paths: string[], outDir: string, extract: boolean) =>
      paths.map((p) => {
        const name = p.split('/').pop() ?? p;
        const packed = /\.(tar|zip)\.age$/.test(name);
        const stem = name.replace(/\.age$/, '');
        const it: any = {
          path: p, name, size: packed ? 41_800_000 : name.includes('png') ? 180_000 : 2_410_000, armor: false,
          passphrase: name.includes('wifi'), workFactor: name.includes('wifi') ? 18 : 0, canExtract: packed, extract: extract && packed,
          output: `${outDir || '/home/you/Documents'}/${packed && extract ? stem.replace(/\.(tar|zip)$/, '') : stem}`, renamed: false, replaces: false,
        };
        it.outName = it.output.split('/').pop();
        if (!name.endsWith('.age')) it.error = { kind: 'not-age-file', message: 'errors.not-age-file.message', next: 'errors.not-age-file.next', technical: 'parsing age header: unexpected intro' };
        if (name.includes('huge')) it.error = { kind: 'work-factor-too-high', message: 'errors.work-factor-too-high.message', next: 'errors.work-factor-too-high.next', technical: 'scrypt work factor too large: 25', params: { workFactor: 25 } };
        return it;
      }),
    StartDecrypt: (req: any) => {
      const id = `job-${++jobSeq}`;
      const paths: string[] = req.paths;
      const total = 41_800_000;
      let bytes = 0;
      const resultFor = (p: string) => {
        const name = p.split('/').pop() ?? p;
        const packed = /\.(tar|zip)\.age$/.test(name);
        if (name.includes('board')) return { input: p, error: { kind: 'no-match', message: 'errors.no-match.message', next: 'errors.no-match.next', technical: 'age error: no identity matched any of the recipients', params: { keys: 3, recipients: 3, pq: 'yes', stanzaTypes: ['mlkem768x25519'] } } };
        if (name.includes('broken')) return { input: p, error: { kind: 'corrupted', message: 'errors.corrupted.message', next: 'errors.corrupted.next', technical: 'failed to decrypt and authenticate payload chunk' } };
        if (name.includes('wifi') && req.passphrase !== 'correct horse') return { input: p, error: { kind: 'wrong-passphrase', message: 'errors.wrong-passphrase.message', next: 'errors.wrong-passphrase.next', technical: 'incorrect passphrase' } };
        const stem = name.replace(/\.age$/, '');
        if (packed && req.extract) return { input: p, kind: 'folder', output: `/home/you/Documents/${stem.replace(/\.(tar|zip)$/, '')}`, files: 38, bytes: 38_000_000, openedWith: 'Work key', openedClass: 'yes' };
        return { input: p, kind: 'file', output: `/home/you/Documents/${stem}`, bytes: 2_410_000, openedWith: name.includes('wifi') ? '' : 'Work key', openedClass: name.includes('wifi') ? 'passphrase' : 'yes' };
      };
      const timer = setInterval(() => {
        bytes = Math.min(total, bytes + total / 10);
        emit('job:progress', { id, bytes, total, speed: 38_000_000, eta: 1, item: 1, items: paths.length, name: (paths[0] ?? '').split('/').pop() });
        if (bytes >= total) {
          clearInterval(timer);
          const results = paths.map(resultFor);
          const failed = results.filter((r: any) => r.error).length;
          if (failed === results.length) emit('job:error', { id, error: (results[0] as any).error, results });
          else emit('job:done', { id, ok: results.length - failed, failed, results });
        }
      }, params.get('freeze') ? 1_000_000 : 90);
      jobs.set(id, { timer, cancel: () => clearInterval(timer) });
      if (params.get('freeze')) setTimeout(() => emit('job:progress', { id, bytes: total * 0.5, total, speed: 38_000_000, eta: 1, item: 1, items: paths.length, name: (paths[0] ?? '').split('/').pop() }), 50);
      return id;
    },
    Preview: (path: string, pass: string) => {
      const name = (path.split('/').pop() ?? path).replace(/\.age$/, '');
      if (path.includes('wifi') && pass !== 'correct horse') return err('wrong-passphrase');
      if (name.includes('huge')) return err('too-large');
      if (/\.png$/.test(name)) {
        const png = 'iVBORw0KGgoAAAANSUhEUgAAAGQAAABkCAIAAAD/gAIDAAAAcklEQVR4nO3PQQ0AIBDAsAP/nuGNCkJoFSzbOzP7PlI3QAFRCYoSVBAUoKigBFUFJSgBEQAAAABJRU5ErkJggg==';
        return { kind: 'image', name, size: 180_000, mime: 'image/png', dataUrl: `data:image/png;base64,${png}` };
      }
      return { kind: 'text', name, size: 420, text: 'Wi-Fi\nnetwork: Office-Guest\npassword: tulip-maple-quartz-nine\n\nChanges every first Monday.' };
    },
    DecryptText: (req: any) => {
      const pass = req.text.includes('Pkt');
      if (req.text.includes('board')) return err('no-match', { keys: 3, recipients: 3, pq: 'yes', stanzaTypes: ['mlkem768x25519'] });
      if (pass && !req.passphrase) return err('passphrase-required');
      if (pass && req.passphrase !== 'correct horse') return err('wrong-passphrase');
      return delay({ text: 'Server room door code changes on Monday. New code: [CODE]\nPlease don\'t write it down.', chars: 82, openedWith: pass ? '' : 'Work key', openedClass: pass ? 'passphrase' : 'yes', passphrase: pass }, 250);
    },
    SavePlainText: () => undefined,
    Inspect: (path: string) => {
      const name = path.split('/').pop() ?? path;
      const wifi = name.includes('wifi');
      const ssh = name.includes('ssh');
      const types = wifi ? [{ type: 'scrypt', count: 1, postquantum: 'no', algorithm: '', linkable: false }]
        : ssh ? [{ type: 'ssh-ed25519', count: 1, postquantum: 'no', algorithm: 'ECC', linkable: true }, { type: 'X25519', count: 2, postquantum: 'no', algorithm: 'ECC', linkable: false }]
        : [{ type: 'mlkem768x25519', count: 3, postquantum: 'yes', algorithm: '', linkable: false }];
      return {
        path, name, dir: '/home/you/Downloads', size: 2_410_000, version: 'age-encryption.org/v1', postquantum: wifi || ssh ? 'no' : 'yes', armor: false, stanza_types: [],
        sizes: { header: wifi ? 220 : ssh ? 480 : 4_900, armor: 0, overhead: 18_700, minPayload: 2_386_000, maxPayload: 2_386_000, minPadding: 0, maxPadding: 0 },
        types, passphrase: wifi, workFactor: wifi ? 18 : 0, recipients: wifi ? 1 : 3,
        matches: ssh ? [{ index: 1, label: 'Laptop SSH', confidence: 'probably', stanza: 0 }] : wifi ? [] : [{ index: 0, label: 'Work key', confidence: 'can-open', stanza: -1 }],
        checked: vault.unlocked,
        json: '{\n    "version": "age-encryption.org/v1",\n    "postquantum": "yes",\n    "armor": false,\n    "stanza_types": [\n        "mlkem768x25519"\n    ],\n    "sizes": {\n        "header": 4900,\n        "armor": 0,\n        "overhead": 18700,\n        "min_payload": 2386000,\n        "max_payload": 2386000,\n        "min_padding": 0,\n        "max_padding": 0\n    }\n}\n',
      };
    },
    ConvertArmor: () => true,
    CheckRecipientsFile: () => ({
      keys: 2, class: 'pq',
      lines: [
        { line: 2, text: fakeKey('age1pq1', 1959, 71), kind: 'pq', class: 'pq', label: 'Farhana' },
        { line: 4, text: fakeKey('age1pq1', 1959, 72), kind: 'pq', class: 'pq', label: 'Nadia' },
        { line: 5, error: { kind: 'malformed-recipient', message: 'errors.malformed-recipient.message', next: 'errors.malformed-recipient.next' } },
      ],
    }),
  };
  // Plugin prompt presets for screenshots: ?prompt=secret|confirm|waiting
  const presetPrompt = params.get('prompt');
  if (presetPrompt) {
    const base: any = { id: 1, plugin: 'yubikey', kind: presetPrompt, text: presetPrompt === 'confirm' ? 'Use the key in slot 2 to unlock contracts.tar.age?' : 'Enter the YubiKey PIN', yes: 'Use key', no: 'Not now' };
    setTimeout(() => emit('plugin:prompt', base), 700);
  }

  const services: Record<string, Record<string, Handler>> = {
    CryptoService: crypto,
    SystemService: {
      Info: () => ({ version: '0.1.0-dev', ageVersion: 'v1.4.0', os: 'linux', dataDir: '/home/you/.config/AgeDesk', network: 'none' }),
      TakeOpenMode: () => '',
      TakeOpenPaths: () => {
        const d = (params.get('drop') ?? '').split(',').filter(Boolean);
        params.delete('drop');
        return d;
      },
      ClassifyPaths: (ps: string[]) => ps.map((p) => ({ path: p, name: p, isDir: false, isAge: p.endsWith('.age') })),
      OpenFileDialog: (d: any) => `/home/you/Desktop/${d?.title?.includes('QR') ? 'paper-key.png' : 'file.txt'}`,
      SaveFileDialog: (d: any) => `/home/you/Desktop/${d?.defaultName ?? 'file'}`,
      OpenFilesDialog: () => ['/home/you/Documents/Q4-budget.xlsx'],
      OpenDirDialog: () => '/home/you/Desktop',
    },
    SettingsService: {
      Get: () => ({ ...settings }),
      Save: (n: any) => (Object.assign(settings, n), (vault.autoLockMinutes = settings.autoLockMinutes), { ...settings }),
      SetMode: (m: string) => ((settings.mode = m), { ...settings }),
      SetTheme: (v: string) => ((settings.theme = v), { ...settings }),
      SetLanguage: (v: string) => ((settings.language = v), { ...settings }),
      SetAutoLock: (m: number) => ((settings.autoLockMinutes = m), (vault.autoLockMinutes = m), touch(), { ...settings }),
      DismissSetup: () => ((settings.setup.dismissed = true), { ...settings }),
      MarkPublicShared: () => ((settings.setup.publicShared = true), { ...settings }),
    },
    VaultService: {
      Status: () => status(),
      Create: (p: string, c: string) => {
        if (p !== c) return err('confirm-mismatch');
        if (!strong(p)) return err('weak-passphrase');
        vault.exists = true;
        vault.unlocked = true;
        touch();
        setTimeout(() => emit('vault:unlocked'), 0);
        return delay(status(), 600);
      },
      Unlock: (p: string) => {
        if (p === 'wrong') return err('wrong-vault-passphrase');
        vault.unlocked = true;
        touch();
        setTimeout(() => emit('vault:unlocked'), 0);
        return delay(status(), 400);
      },
      Lock: () => {
        vault.unlocked = false;
        touch();
        setTimeout(() => emit('vault:locked'), 0);
      },
      Touch: () => touch(),
      History: () => (vault.unlocked ? history : []),
      ClearHistory: () => void history.splice(0),
      SetHistoryEnabled: (on: boolean) => void (vault.historyEnabled = on),
      ChangePassphrase: (o: string, n: string, c: string) =>
        o === 'wrong' ? err('wrong-vault-passphrase') : n !== c ? err('confirm-mismatch') : !strong(n) ? err('weak-passphrase') : delay(undefined, 600),
      StartOver: () => {
        vault.exists = false;
        vault.unlocked = false;
        keys = [];
        setTimeout(() => emit('vault:locked'), 0);
        return '/home/you/.config/AgeDesk/old-vault-20260519-101500';
      },
    },
    KeysService: {
      List: () => locked() || keys.map((k) => ({ ...k })),
      Generate: (label: string, kind: string) => (label.trim() ? delay(newKey(label.trim(), kind || 'pq')) : err('invalid-label')),
      Rename: (id: string, label: string) => void (key(id).label = label.trim()),
      Delete: (id: string, typed: string) => {
        if (typed.trim() !== key(id)?.label) return err('confirm-mismatch');
        keys = keys.filter((k) => k.id !== id);
      },
      SetBackedUp: (id: string, b: boolean) => void (b ? record(id, 'confirmed') : ((key(id).backedUp = false), (key(id).backup = undefined))),
      CopyPublic: () => void (settings.setup.publicShared = true),
      SavePublic: () => void (settings.setup.publicShared = true),
      SavePublicQR: () => undefined,
      PublicQR: (id: string) => ({ dataUrl: fakeQR(key(id)?.type === 'pq' ? 165 : 29, 5), modules: 165, version: 37, level: 'M', dense: key(id)?.type === 'pq' }),
      ExportBackup: (ids: string[], p: string, c: string) => {
        if (p !== c) return err('confirm-mismatch');
        if (!strong(p)) return err('weak-passphrase');
        ids.forEach((id) => record(id, 'file'));
        return delay(undefined, 500);
      },
      CheckBackup: (id: string, _path: string, p: string) => (p === 'wrong' ? err('wrong-passphrase') : (record(id, key(id)?.backup?.kind ?? 'file', true), delay(undefined, 500))),
      ConfirmPaperBackup: (id: string) => void record(id, 'paper'),
      PaperBackup: (id: string, vp: string) => {
        if (vp === 'wrong') return err('wrong-vault-passphrase');
        const k = key(id);
        const line = 'AGE-SECRET-KEY-PQ-1' + fakeKey('', 58, 77).toUpperCase();
        return delay({
          label: k.label, type: k.type, badge: k.badge, createdMs: k.createdMs, public: k.public,
          qr: { dataUrl: fakeQR(37, 11), modules: 37, version: 5, level: 'M', dense: false },
          keyImage: textImage([line, '', 'AGE-SECRET-KEY-PQ-1 ' + line.slice(19, 47).match(/.{1,4}/g)!.join(' '), line.slice(47).match(/.{1,4}/g)!.join(' ')]),
        });
      },
      Reveal: (_id: string, vp: string) =>
        vp === 'wrong' ? err('wrong-vault-passphrase') : delay({ keyImage: textImage(['AGE-SECRET-KEY-PQ-1' + fakeKey('', 58, 78).toUpperCase()]), seconds: 30, length: 77, captureBlocked: false }),
      ExportPlain: (_ids: string[], vp: string) => (vp === 'wrong' ? err('wrong-vault-passphrase') : delay(undefined)),
      SOPSPath: () => ({ path: '/home/you/.config/sops/age/keys.txt', fromEnv: false, exists: true }),
      AddToSOPS: (ids: string[], vp: string) =>
        vp === 'wrong' ? err('wrong-vault-passphrase') : delay({ path: '/home/you/.config/sops/age/keys.txt', added: ids, skipped: [] }),
      ImportText: (text: string, opt: any) => {
        if (!text.trim()) return err('no-keys-found');
        if (text.startsWith('age1')) return err('public-not-secret');
        if (/AGE-PLUGIN-/i.test(text)) {
          const k = newKey(opt.defaultLabel || 'Hardware key', 'plugin', {
            plugin: 'tpm', public: fakeKey('age1tpm1q', 62, 4), badge: { short: 'Plugin', detail: 'Plugin', pq: 'unknown' },
          });
          return delay({ added: [k], duplicates: 0, plugins: [plugins[1]] });
        }
        const k = newKey(opt.defaultLabel || 'Imported key');
        if (opt.fromBackup) record(k.id, 'restored');
        return delay({ added: [k], duplicates: 0, plugins: [] });
      },
      ImportFile: (_p: string, opt: any) => {
        if (opt.filePassphrase === 'wrong') return err('wrong-passphrase');
        const k = newKey('Work key');
        if (opt.fromBackup) record(k.id, 'restored');
        return delay({ added: [k], duplicates: 0, plugins: [] });
      },
      ImportQRImage: (_p: string, opt: any) => {
        const k = newKey(opt.defaultLabel || 'Paper key');
        if (opt.fromBackup) record(k.id, 'restored');
        return delay({ added: [k], duplicates: 0, plugins: [] });
      },
    },
    ContactsService: {
      List: () => ({ contacts: contacts.map((c) => ({ ...c })), groups: groups.map(groupDTO) }),
      Validate: (text: string) => {
        const s = text.trim();
        if (!s) return { valid: false, mine: false, error: { kind: 'empty-recipient', message: 'errors.empty-recipient.message', next: 'errors.empty-recipient.next' } };
        if (/^AGE-SECRET/i.test(s)) return { valid: false, mine: false, error: { kind: 'secret-not-public', message: 'errors.secret-not-public.message', next: 'errors.secret-not-public.next' } };
        if (!/^(age1|ssh-)/.test(s)) return { valid: false, mine: false, error: { kind: 'unknown-recipient', message: 'errors.unknown-recipient.message', next: 'errors.unknown-recipient.next' } };
        const isPQ = s.startsWith('age1pq1');
        const existing = contacts.find((c) => c.recipient.text === s);
        return {
          valid: true, mine: s === pq, existingName: existing?.name,
          recipient: rec(s, isPQ ? 'pq' : 'classic', isPQ ? 'pq' : s.startsWith('ssh-') ? 'ssh-ed25519' : 'x25519'),
        };
      },
      ValidateFile: () => services.ContactsService.Validate(fakeKey('age1pq1', 1959, 99)),
      Add: (name: string, k: string) => {
        if (contacts.some((c) => c.recipient.text === k.trim())) return err('duplicate-contact');
        const isPQ = k.startsWith('age1pq1');
        const c = { id: `c${nextId++}`, name: name.trim(), addedMs: Date.now(), mine: false, recipient: rec(k.trim(), isPQ ? 'pq' : 'classic', isPQ ? 'pq' : 'x25519') };
        contacts.push(c);
        return c;
      },
      EnsureMe: (pub: string, name: string) => {
        const ex = contacts.find((c) => c.recipient.text === pub);
        if (ex) return ex;
        const c = { id: `c${nextId++}`, name, addedMs: Date.now(), mine: true, recipient: rec(pub, 'pq', 'pq') };
        contacts.push(c);
        return c;
      },
      Update: (id: string, name: string) => void (contacts.find((c) => c.id === id).name = name.trim()),
      Remove: (id: string) => {
        contacts = contacts.filter((c) => c.id !== id);
        groups.forEach((g) => (g.members = g.members.filter((m: string) => m !== id)));
      },
      ImportFile: (_p: string, _prefix: string, groupName: string) => {
        const added = ['Tanvir', 'Mariam', 'Imran'].map((n, i) => {
          const c = { id: `c${nextId++}`, name: `${n} ${i + 2}`, addedMs: Date.now(), mine: false, recipient: rec(fakeKey('age1pq1', 1959, 300 + i), 'pq', 'pq') };
          contacts.push(c);
          return c;
        });
        let group;
        if (groupName) {
          const g = { id: `g${nextId++}`, name: groupName, members: added.map((c) => c.id) };
          groups.push(g);
          group = groupDTO(g);
        }
        return delay({ added, duplicates: ['Farhana'], skipped: [{ line: 7, kind: 'ssh-unsupported', type: 'ecdsa-sha2-nistp256' }], group });
      },
      AddGroup: (name: string, members: string[]) => {
        if (groups.some((g) => g.name === name.trim())) return err('duplicate-group');
        const g = { id: `g${nextId++}`, name: name.trim(), members };
        groups.push(g);
        return groupDTO(g);
      },
      UpdateGroup: (id: string, name: string, members: string[]) => {
        const g = groups.find((x) => x.id === id);
        g.name = name.trim();
        g.members = members;
      },
      RemoveGroup: (id: string) => void (groups = groups.filter((g) => g.id !== id)),
      CanAddToGroup: () => undefined,
      ExportGroup: () => undefined,
      GroupCommaList: () => 'age1pq1…,age1pq1…',
      Me: () => keys.filter((k) => k.public).map((k) => rec(k.public, k.badge.pq === 'yes' ? 'pq' : 'classic', k.type)),
      CheckMix: () => ({ class: 'pq', pq: [], classic: [], unknown: [] }),
    },
    PluginsService: {
      List: () => plugins.map((p) => ({ ...p })),
      Approve: (name: string) => void Object.assign(plugins.find((p) => p.name === name), { trust: 'approved', approvedMs: Date.now() }),
      Revoke: (name: string) => void Object.assign(plugins.find((p) => p.name === name), { trust: 'unknown', approvedMs: 0 }),
      Respond: () => undefined,
      Cancel: () => undefined,
      CancelAll: () => undefined,
    },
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
