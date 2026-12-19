<script lang="ts">
  // Printable A4 paper backup (PaperBackup.dc.html) with errata fixes:
  // the key is printed on one line to type exactly, the grouped form is a
  // reading aid (E-11); "shred only after…" (E-12); restore wording (E-34).
  // The secret only exists inside the two images rendered by Go (OQ-48).
  import type { app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { formatDate } from '../lib/format';

  let { paper, version }: { paper: app.PaperBackup; version: string } = $props();
  const pq = $derived(paper.type === 'pq');
</script>

<article class="sheet" aria-label={t('paper.aria')}>
  <header class="top">
    <div class="titles">
      <span class="kicker">{t('paper.kicker')}</span>
      <h1>{t('paper.title')}</h1>
    </div>
    <div class="conf">{t('paper.confidential')}</div>
  </header>
  <div class="meta">
    <div><span>{t('paper.keyName')}</span><strong>{paper.label}</strong></div>
    <div><span>{t('paper.type')}</span><strong>{pq ? t('paper.typePq') : t('paper.typeClassic')}</strong></div>
    <div><span>{t('paper.created')}</span><strong>{formatDate(paper.createdMs)}</strong></div>
  </div>
  <div class="secret">
    <img class="qr" src={paper.qr.dataUrl} alt={t('paper.qrAlt')} />
    <div class="keycol">
      <span class="lbl">{t('paper.qrLabel')}</span>
      <span class="note">{t('paper.qrNote')}</span>
      <span class="note">{pq ? t('paper.shortPq') : t('paper.shortClassic')}</span>
    </div>
  </div>
  <div class="keyrow">
    <span class="lbl">{t('paper.secretLabel')}</span>
    <div class="keybox"><img src={paper.keyImage} alt={t('paper.keyAlt', { count: pq ? 77 : 74 })} /></div>
  </div>
  <section class="restore">
    <h2>{t('paper.howTo')}</h2>
    <ol>
      <li>{t('paper.step1')}</li>
      <li>{t('paper.step2a')} <code>key.txt</code> {t('paper.step2b')} <code>age -d -i key.txt file.age</code> {t('paper.step2c')}</li>
      <li>{t('paper.step3a')} <code>age-keygen -y key.txt</code> {t('paper.step3b')} <code>{pq ? 'age1pq1' : 'age1'}</code>.</li>
    </ol>
  </section>
  <section class="rules">
    <strong>{t('paper.rulesTitle')}</strong>
    <span>{t('paper.rules')}</span>
  </section>
  <div class="grow"></div>
  <div class="blanks">
    <div><span>{t('paper.storedAt')}</span><span class="line"></span></div>
    <div><span>{t('paper.checkedOn')}</span><span class="line"></span></div>
  </div>
  <footer class="foot"><span>{t('paper.printedBy', { version })}</span><span>{t('paper.page')}</span></footer>
</article>

<style>
  .sheet {
    width: 794px;
    min-height: 1123px;
    box-sizing: border-box;
    padding: 64px 72px;
    background: #fff;
    color: #111418;
    font-family: var(--font-sans);
    display: flex;
    flex-direction: column;
    gap: 26px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 20px;
    padding-bottom: 18px;
    border-bottom: 2px solid #111418;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .kicker {
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }
  h1 {
    font-size: 30px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .conf {
    padding: 8px 12px;
    border: 2px solid #111418;
    font-size: 13px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
  }
  .meta {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    font-size: 14px;
  }
  .meta div {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .meta span {
    font-size: 12px;
    color: #4d5560;
  }
  .secret {
    display: flex;
    gap: 28px;
    align-items: flex-start;
  }
  .qr {
    width: 200px;
    height: 200px;
    flex-shrink: 0;
    image-rendering: pixelated;
  }
  .keycol {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  .lbl {
    font-size: 13px;
    font-weight: 700;
  }
  .keybox {
    padding: 10px;
    border: 1px solid #111418;
  }
  .keyrow {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .keybox img {
    display: block;
    width: 100%;
  }
  .note {
    font-size: 13px;
    line-height: 1.5;
    color: #2e343c;
  }
  .restore {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  h2 {
    font-size: 18px;
    font-weight: 700;
  }
  ol {
    margin: 0;
    padding-left: 22px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: 15px;
    line-height: 1.5;
  }
  code {
    font-family: var(--font-mono);
    font-size: 14px;
  }
  .rules {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 18px;
    border: 2px solid #111418;
    font-size: 14px;
    line-height: 1.5;
  }
  .rules strong {
    font-size: 15px;
  }
  .grow {
    flex-grow: 1;
  }
  .blanks {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 28px;
    font-size: 14px;
  }
  .blanks div {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .line {
    height: 32px;
    border-bottom: 1px solid #111418;
  }
  .foot {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    color: #4d5560;
    padding-top: 12px;
    border-top: 1px solid #c9ced6;
  }
</style>
