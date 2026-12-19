// Screenshot jobs for scripts/screenshots.sh: name, query, route, optional
// page script run before the shot. Each is taken in light and dark.
const [out, port, filter = ''] = process.argv.slice(2);

// Fill the first password field and submit its form (vault passphrase prompts).
const fillPass = (pass = 'vault passphrase') => `(async () => {
  const i = document.querySelector('.overlay input[type=password]');
  if (i) { i.value = ${JSON.stringify(pass)}; i.dispatchEvent(new Event('input', { bubbles: true })); }
  await new Promise(r => setTimeout(r, 100));
  document.querySelector('.overlay button[type=submit]')?.click();
  await new Promise(r => setTimeout(r, 900));
})()`;
const click = (text) => `(async () => {
  const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === ${JSON.stringify(text)});
  b?.click();
  await new Promise(r => setTimeout(r, 700));
})()`;
const typeKey = `(async () => {
  const ta = document.querySelector('.overlay textarea');
  const n = document.querySelector('.overlay input[type=text]');
  n.value = 'Tanvir'; n.dispatchEvent(new Event('input', { bubbles: true }));
  ta.value = 'age1pq1' + 'x3kaj8w0p7v2qz7mrx4n0wd9k2hx6c8yv5lf3jt7'.repeat(60).slice(0, 1952);
  ta.dispatchEvent(new Event('input', { bubbles: true }));
  await new Promise(r => setTimeout(r, 700));
})()`;

const DROP = encodeURIComponent('/home/you/Documents/Q4-budget.xlsx,/home/you/Documents/contracts/');
const seq = (...xs) => `(async () => { ${xs.map((x) => `await ${x};`).join(' ')} })()`;
const wait = (ms) => `new Promise(r => setTimeout(r, ${ms}))`;
const specs = [
  ['home', 'mock=full', 'home'],
  ['home-new', 'mock=new', 'home'],
  ['unlock', 'mock=locked', 'unlock'],
  ['unlock-startover', 'mock=locked&open=startover', 'unlock'],
  ['locked-sidebar', 'mock=locked', 'contacts'],
  ['wizard-1-welcome', 'mock=setup', 'setup'],
  ['wizard-2-vault', 'mock=setup&step=vault', 'setup'],
  ['wizard-2b-restore', 'mock=new&step=restore', 'setup'],
  ['wizard-3-backup', 'mock=new&step=backup', 'setup'],
  ['wizard-3-backup-paper', 'mock=new&step=backup', 'setup', click('Paper backup')],
  ['wizard-4-share', 'mock=new&step=share', 'setup'],
  ['wizard-5-done', 'mock=new&step=done', 'setup'],
  ['keys', 'mock=full', 'keys'],
  ['keys-ssh', 'mock=full&key=Laptop SSH', 'keys'],
  ['keys-adv-details', 'mock=full&advanced=1&open=details', 'keys'],
  ['dlg-newkey', 'mock=full', 'keys', click('+ New key')],
  ['dlg-newkey-adv', 'mock=full&advanced=1&open=new', 'keys'],
  ['dlg-import', 'mock=full&open=import', 'keys'],
  ['dlg-import-paper', 'mock=full&open=import', 'keys', click('Paper / QR')],
  ['dlg-import-ssh', 'mock=full&open=import', 'keys', click('SSH key')],
  ['dlg-import-hw', 'mock=full&open=import', 'keys', click('Hardware')],
  ['dlg-qr', 'mock=full', 'keys', click('Show QR')],
  ['dlg-delete', 'mock=full&open=delete&key=Old key', 'keys'],
  ['dlg-export-plain', 'mock=full&open=plain', 'keys'],
  ['dlg-export-sops', 'mock=full&open=sops', 'keys'],
  ['dlg-backup', 'mock=full&open=backup', 'keys'],
  ['dlg-testbackup', 'mock=full&open=test', 'keys'],
  ['dlg-paper', 'mock=full&open=paper', 'keys'],
  ['paper-page', 'mock=full&open=paper', 'keys', fillPass()],
  ['dlg-reveal', 'mock=full&advanced=1&open=details', 'keys', click('Reveal for 30 s')],
  ['contacts', 'mock=full', 'contacts'],
  ['contacts-all', 'mock=full', 'contacts', click('All contacts')],
  ['contacts-board', 'mock=full&group=Board', 'contacts'],
  ['contacts-empty', 'mock=new', 'contacts'],
  ['dlg-addcontact', 'mock=full&open=add', 'contacts', typeKey],
  ['dlg-importrec', 'mock=full&open=import', 'contacts'],
  ['dlg-addmember', 'mock=full&group=IT recovery&open=member', 'contacts'],
  ['settings', 'mock=full', 'settings'],
  ['settings-adv', 'mock=full&advanced=1', 'settings'],
  ['dlg-changepass', 'mock=full&open=pass', 'settings'],
  ['encrypt-empty', 'mock=full', 'encrypt'],
  ['encrypt', `mock=full&pick=IT team&drop=${DROP}`, 'encrypt'],
  ['encrypt-mixed', `mock=full&pick=IT team,Nadia&drop=${DROP}`, 'encrypt'],
  ['encrypt-pass', `mock=full&mode=pass&drop=${DROP}`, 'encrypt'],
  ['encrypt-delete', `mock=full&pick=IT team&delete=1&drop=${DROP}`, 'encrypt', click('Lock 2 items')],
  ['dlg-progress', `mock=full&pick=IT team&freeze=1&drop=${DROP}`, 'encrypt', click('Lock 2 items')],
  ['dlg-progress-done', `mock=full&pick=IT team&drop=${DROP}`, 'encrypt', seq(click('Lock 2 items'), wait(6500))],
  ['encrypt-adv', `mock=full&advanced=1&pick=IT team&drop=${DROP}`, 'encrypt'],
  ['encrypt-text', 'mock=full&text=Server room door code changes on Monday.&pick=IT team', 'encrypt', click('Text')],
  ['encrypt-text-result', 'mock=full&text=Server room door code changes on Monday.', 'encrypt', seq(click('Text'), click('Lock text'))],
  ['encrypt-text-pass', 'mock=full&mode=pass&text=Server room door code changes on Monday.', 'encrypt', click('Text')],
  ['home-drop', 'mock=full&drop=/home/you/a.txt', 'home'],
];

const jobs = [];
for (const [name, q, route, before] of specs) {
  if (filter && !name.includes(filter)) continue;
  for (const theme of ['light', 'dark']) {
    jobs.push({
      out: `${out}/${name}-${theme}.png`,
      url: `http://localhost:${port}/?${q}&theme=${theme}#/${route}`,
      height: 900,
      ...(before ? { before } : {}),
    });
  }
}
console.log(JSON.stringify(jobs));
