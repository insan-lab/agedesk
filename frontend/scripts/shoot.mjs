// Headless Firefox screenshots via WebDriver BiDi (Node's built-in
// WebSocket, no extra dependencies). Waits until the page reports it's
// rendered and fonts are loaded, which `firefox --screenshot` doesn't.
// Usage: node scripts/shoot.mjs <out.png> <url> [width] [height] [waitMs]
//        node scripts/shoot.mjs --batch jobs.json
// SHOOT_TITLE=1 prints document.title after the "before" script (used to
// report results of scripted checks, e.g. the dialog focus trap).
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const jobs = [];
const args = process.argv.slice(2);
if (args[0] === '--batch') {
  // --batch <file.json>: [{out, url, width, height, wait, before}]
  const { readFileSync } = await import('node:fs');
  jobs.push(...JSON.parse(readFileSync(args[1], 'utf8')));
} else {
  const [out, url, w = '1280', h = '820', wait = '800'] = args;
  jobs.push({ out, url, width: +w, height: +h, wait: +wait });
}

const port = 9300 + Math.floor(Math.random() * 500);
const profile = mkdtempSync(join(tmpdir(), 'ffbidi-'));
const ff = spawn('firefox', ['--headless', '--no-remote', '--profile', profile, `--remote-debugging-port=${port}`, 'about:blank'], {
  stdio: ['ignore', 'ignore', 'pipe'],
});
await new Promise((resolve, reject) => {
  const to = setTimeout(() => reject(new Error('firefox did not start')), 30000);
  ff.stderr.on('data', (d) => {
    if (String(d).includes('WebDriver BiDi listening')) {
      clearTimeout(to);
      resolve();
    }
  });
});

const ws = new WebSocket(`ws://127.0.0.1:${port}/session`);
await new Promise((r, j) => ((ws.onopen = r), (ws.onerror = j)));
let id = 0;
const pending = new Map();
ws.onmessage = (m) => {
  const msg = JSON.parse(m.data);
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    msg.type === 'error' ? reject(new Error(msg.error + ': ' + msg.message)) : resolve(msg.result);
  }
};
const send = (method, params = {}) =>
  new Promise((resolve, reject) => {
    const i = ++id;
    pending.set(i, { resolve, reject });
    ws.send(JSON.stringify({ id: i, method, params }));
  });

try {
  await send('session.new', { capabilities: {} });
  const { contexts } = await send('browsingContext.getTree', {});
  const context = contexts[0].context;
  // Record CSP violations (printed after each shot; the run fails if any).
  await send('script.addPreloadScript', {
    functionDeclaration:
      "() => { window.__csp = []; document.addEventListener('securitypolicyviolation', e => window.__csp.push(e.violatedDirective + ' ' + e.blockedURI)); }",
  });
  let violations = 0;
  for (const j of jobs) {
    await send('browsingContext.setViewport', { context, viewport: { width: j.width ?? 1280, height: j.height ?? 820 } });
    await send('browsingContext.navigate', { context, url: j.url, wait: 'complete' });
    // Wait for fonts and the app's first render, then a little more.
    await send('script.evaluate', {
      target: { context },
      awaitPromise: true,
      expression: `new Promise(r => { const t0 = Date.now(); (function poll(){ if ((document.querySelector('main') || Date.now()-t0 > 5000)) document.fonts.ready.then(() => setTimeout(r, ${j.wait ?? 800})); else setTimeout(poll, 50); })(); })`,
    });
    if (j.before) {
      // Optional page script (e.g. fill a form) awaited before the shot.
      await send('script.evaluate', { target: { context }, awaitPromise: true, expression: j.before });
    }
    if (process.env.SHOOT_TITLE) {
      const r = await send('script.evaluate', { target: { context }, awaitPromise: false, expression: 'document.title' });
      console.log(r.result.value);
    }
    const { data } = await send('browsingContext.captureScreenshot', { context, origin: 'viewport' });
    writeFileSync(j.out, Buffer.from(data, 'base64'));
    const csp = await send('script.evaluate', { target: { context }, awaitPromise: false, expression: 'JSON.stringify(window.__csp || [])' });
    const list = JSON.parse(csp.result.value);
    violations += list.length;
    console.log(j.out + (list.length ? '  CSP VIOLATIONS: ' + list.join(', ') : ''));
  }
  if (violations) process.exitCode = 1;
} finally {
  try {
    await send('session.end', {});
  } catch {}
  ws.close();
  ff.kill();
  setTimeout(() => rmSync(profile, { recursive: true, force: true }), 500);
}
