<script lang="ts">
  // "Who can open it?" (Encrypt.dc.html, EncryptText.dc.html): People or
  // Passphrase. People: a search box over contacts and groups that also takes
  // a pasted key, chips, the mixing warning with its two ways out (Ask for a
  // new key / Remove for now), and the count of unique keys (E-05). The
  // mixing rule itself is enforced in Go (CheckRecipients); this shows it.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { shortKey } from '../lib/format';
  import { chipsFor, looksLikeKey, pickerOptions, removeRef, selectionClass, toRequestSel, type Book, type Chip, type Sel } from '../lib/encrypt';
  import type { KeyClass } from '../lib/mixing';
  import { toast, toastError } from '../lib/toasts.svelte';
  import { openFile } from '../lib/files';
  import type { AppError } from '../lib/errors';
  import Alert from './Alert.svelte';
  import Button from './Button.svelte';
  import Checkbox from './Checkbox.svelte';
  import Icon from './Icon.svelte';
  import PassphraseInput from './PassphraseInput.svelte';
  import DlgTrustPlugin from '../dialogs/DlgTrustPlugin.svelte';

  interface Props {
    mode: 'people' | 'pass';
    sel: Sel;
    book: Book;
    meClass: KeyClass;
    passphrase: string;
    passOk: boolean;
    workFactor: number;
    classicAccepted: boolean;
    check: app.RecipientsCheck | null;
    checking: boolean;
    advanced: boolean;
    /** "files" or "text": wording of the count line and the passphrase warning */
    noun: 'files' | 'text';
  }
  let {
    mode,
    sel = $bindable(),
    book,
    meClass,
    passphrase = $bindable(''),
    passOk = $bindable(false),
    workFactor = $bindable(0),
    classicAccepted = $bindable(false),
    check = $bindable(null),
    checking = $bindable(false),
    advanced,
    noun,
  }: Props = $props();
  const uid = $props.id();

  let keyClass = $state<Record<string, KeyClass>>({});
  let query = $state('');
  let listOpen = $state(false);
  let active = $state(0);
  let pasted = $state<app.RecipientCheck | null>(null);
  let pastedError = $state<AppError | null>(null);
  let trustOpen = $state(false);

  const chips = $derived(chipsFor(sel, book, keyClass, meClass));
  const current = $derived(selectionClass(chips));
  const isKey = $derived(looksLikeKey(query));
  const options = $derived(isKey ? [] : pickerOptions(query, book, sel, current));
  const offenders = $derived(chips.filter((c) => check?.offenders?.includes(c.ref)));
  const showMix = $derived(check?.error?.kind === 'mixed-pq-classic' && offenders.length > 0);
  const otherError = $derived(
    check?.error && check.error.kind !== 'mixed-pq-classic' && check.error.kind !== 'no-recipients' ? check.error : null,
  );

  // ---- live check of the selection (Go applies the mixing rule) ----
  let seq = 0;
  $effect(() => {
    const req = toRequestSel(sel);
    if (mode !== 'people') return;
    const n = ++seq;
    checking = true;
    call(api.Crypto.CheckRecipients(req as app.RecipientSel))
      .then((r) => {
        if (n === seq) check = r;
      })
      .catch((e) => {
        if (n === seq) check = { keys: 0, class: '', items: [], offenders: [], tags: 0, plugins: [], needsClassicConfirm: false, error: e as AppError } as unknown as app.RecipientsCheck;
      })
      .finally(() => {
        if (n === seq) checking = false;
      });
  });
  $effect(() => {
    if (!check?.needsClassicConfirm) classicAccepted = false;
  });

  // ---- pasted keys ----
  let vseq = 0;
  $effect(() => {
    const q = query.trim();
    pasted = null;
    pastedError = null;
    if (!looksLikeKey(q)) return;
    const n = ++vseq;
    const h = setTimeout(() => {
      call(api.Contacts.Validate(q))
        .then((r) => {
          if (n !== vseq) return;
          if (r.valid) pasted = r;
          else pastedError = (r.error as AppError) ?? null;
        })
        .catch((e) => n === vseq && (pastedError = e as AppError));
    }, 120);
    return () => clearTimeout(h);
  });

  function reset() {
    query = '';
    listOpen = false;
    active = 0;
  }
  function addOption(i: number) {
    const o = options[i];
    if (!o) return;
    if (o.kind === 'group') sel = { ...sel, groups: [...sel.groups, o.id] };
    else sel = { ...sel, contacts: [...sel.contacts, o.id] };
    reset();
  }
  function addPasted() {
    const r = pasted;
    if (!r?.recipient) return;
    const text = r.recipient.text;
    if (r.mine) sel = { ...sel, me: true };
    else {
      const c = book.contacts.find((x) => x.recipient.text === text);
      if (c) {
        if (!sel.contacts.includes(c.id)) sel = { ...sel, contacts: [...sel.contacts, c.id] };
      } else if (!sel.keys.includes(text)) {
        keyClass[text] = (r.recipient.class as KeyClass) ?? '';
        sel = { ...sel, keys: [...sel.keys, text] };
      }
    }
    reset();
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      listOpen = true;
      active = Math.min(active + 1, Math.max(0, options.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      active = Math.max(active - 1, 0);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (isKey) addPasted();
      else if (listOpen) addOption(active);
    } else if (e.key === 'Escape' && listOpen) {
      e.stopPropagation();
      listOpen = false;
    }
  }

  async function addFile() {
    try {
      const p = await openFile(t('encrypt.addFileTitle'));
      if (!p) return;
      const r = await call(api.Crypto.ReadRecipientsFile(p));
      const keys = [...sel.keys];
      for (const k of r.keys) {
        if (!keys.includes(k)) keys.push(k);
        const v = await call(api.Contacts.Validate(k)).catch(() => null);
        keyClass[k] = (v?.recipient?.class as KeyClass) ?? '';
      }
      sel = { ...sel, keys };
      toast('info', 'encrypt.fileAdded', { count: r.keys.length, skipped: r.skipped });
    } catch (e) {
      toastError(e as AppError);
    }
  }

  function chipLabel(c: Chip): string {
    if (c.kind === 'me') return t('encrypt.me');
    if (c.kind === 'group') return t('encrypt.groupChip', { name: c.name, count: c.keys });
    if (c.kind === 'key') {
      const s = shortKey(c.name, 12, 6);
      return s.hidden ? `${s.head}…${s.tail}` : s.head;
    }
    return c.name;
  }
  function typeTag(c: Chip): string {
    if (c.kind === 'key') return c.name.split(/[\s1]/)[0] === 'age' ? 'age1' : c.name.split(' ')[0].slice(0, 12);
    return c.cls === 'pq' ? 'PQ' : c.cls === 'classic' ? t('encrypt.classicTag') : '';
  }
  async function askForNewKey(c: Chip) {
    try {
      await call(api.Clipboard.CopyPublic(t('encrypt.mix.askText', { name: c.name })));
      toast('success', 'encrypt.mix.copied', { name: c.name });
    } catch (e) {
      toastError(e as AppError);
    }
  }
  function removeAll(cs: Chip[]) {
    let s = sel;
    for (const c of cs) s = removeRef(s, c);
    sel = s;
  }
  function removeChip(c: Chip) {
    sel = removeRef(sel, c);
  }
  async function recheck() {
    sel = { ...sel }; // triggers the live check again
  }
</script>

{#if mode === 'people'}
  <div class="people" id="{uid}-people">
    <div class="combo">
      <label for="{uid}-q" class="lbl">{t('encrypt.add')}</label>
      <input
        id="{uid}-q"
        class="field-input"
        type="text"
        role="combobox"
        autocomplete="off"
        spellcheck="false"
        aria-expanded={listOpen && options.length > 0}
        aria-controls="{uid}-list"
        aria-activedescendant={listOpen && options.length ? `${uid}-o${active}` : undefined}
        aria-describedby="{uid}-hint"
        placeholder={t('encrypt.addPlaceholder')}
        bind:value={query}
        onfocus={() => (listOpen = true)}
        onblur={() => setTimeout(() => (listOpen = false), 120)}
        oninput={() => {
          listOpen = true;
          active = 0;
        }}
        onkeydown={onkey}
      />
      <span id="{uid}-hint" class="visually-hidden">{t('encrypt.addHint')}</span>
      {#if listOpen && options.length > 0}
        <ul id="{uid}-list" class="list" role="listbox" aria-label={t('encrypt.add')}>
          {#each options as o, i (o.kind + o.id)}
            <li
              id="{uid}-o{i}"
              role="option"
              aria-selected={i === active}
              class:on={i === active}
              onmousedown={(e) => {
                e.preventDefault();
                addOption(i);
              }}
            >
              <span class="oname">{o.name}</span>
              <span class="ometa">
                {#if o.kind === 'group'}{t('encrypt.groupMeta', { count: o.keys })}{/if}
                {#if o.cls === 'pq'}<span class="tag good">PQ</span>{:else if o.cls === 'classic'}<span class="tag warn">{t('encrypt.classicTag')}</span>{/if}
                {#if o.mixes && chips.length}<span class="tag warn">{t('encrypt.cantMix')}</span>{/if}
              </span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if isKey}
        <div class="pasted" aria-live="polite">
          {#if pasted?.recipient}
            <span class="tag {pasted.recipient.class === 'pq' ? 'good' : 'warn'}">{pasted.recipient.class === 'pq' ? 'PQ' : t('encrypt.classicTag')}</span>
            <span class="grow">{pasted.existingName ? t('encrypt.pastedKnown', { name: pasted.existingName }) : pasted.mine ? t('encrypt.pastedMine') : t('encrypt.pastedValid')}</span>
            <Button size="sm" variant="primary" onclick={addPasted}>{t('encrypt.useKey')}</Button>
          {:else if pastedError}
            <Alert error={pastedError} />
          {:else}
            <span class="muted">{t('encrypt.checkingKey')}</span>
          {/if}
        </div>
      {/if}
    </div>

    {#if advanced}
      <div class="advbar">
        <Button size="sm" onclick={addFile}>{t('encrypt.addFile')}</Button>
      </div>
    {/if}

    {#if chips.length}
      <ul class="chips" aria-label={t('encrypt.chosen')}>
        {#each chips as c (c.ref)}
          {@const bad = check?.offenders?.includes(c.ref)}
          <li class="chip" class:good={c.cls === 'pq' && !bad} class:warn={c.cls !== 'pq' || bad}>
            {#if advanced && typeTag(c)}<span class="ctag">{typeTag(c)}</span>{/if}
            <span class="clabel">{chipLabel(c)}{#if c.cls === 'classic' && !advanced}{` · ${t('encrypt.classicKey')}`}{/if}</span>
            <button type="button" class="x" onclick={() => removeChip(c)} aria-label={t('encrypt.remove', { name: chipLabel(c) })}>
              <Icon name="close" size={12} stroke={2.4} />
            </button>
          </li>
        {/each}
      </ul>
    {/if}

    {#if showMix}
      <div class="mix" role="alert">
        <span class="mic"><Icon name="alert" size={18} stroke={2.2} /></span>
        <div class="mbody">
          <strong>
            {#if offenders.length === 1}{t('encrypt.mix.title', { name: chipLabel(offenders[0]) })}{:else}{t('encrypt.mix.titleMany', { count: offenders.length })}{/if}
          </strong>
          <p>{t('encrypt.mix.text')}</p>
          <div class="macts">
            {#if offenders.length === 1 && offenders[0].kind === 'contact'}
              <Button size="sm" onclick={() => askForNewKey(offenders[0])}>{t('encrypt.mix.ask', { name: offenders[0].name })}</Button>
            {/if}
            <button type="button" class="link" onclick={() => removeAll(offenders)}>{t('encrypt.mix.remove')}</button>
          </div>
        </div>
      </div>
    {/if}

    {#if otherError}<Alert error={otherError as AppError} />{/if}

    {#if check?.tags}<Alert tone="info" icon>{t('encrypt.tagNote')}</Alert>{/if}

    {#if check?.plugins?.length}
      <Alert tone="warn" icon title={t('encrypt.pluginTitle')}>
        {t('encrypt.pluginText')}
        <div class="macts"><Button size="sm" onclick={() => (trustOpen = true)} aria-haspopup="dialog">{t('encrypt.pluginReview')}</Button></div>
      </Alert>
    {/if}

    {#if check?.needsClassicConfirm}
      <Alert tone="warn" icon title={t('encrypt.classicTitle')}>
        {t('encrypt.classicText')}
        <Checkbox bind:checked={classicAccepted}>{t('encrypt.classicOk')}</Checkbox>
      </Alert>
    {/if}

    {#if check && check.keys > 0 && !showMix}
      <p class="count" aria-live="polite">{t(noun === 'text' ? 'encrypt.countText' : 'encrypt.count', { count: check.keys })}</p>
    {/if}
  </div>
{:else}
  <div class="pass" id="{uid}-pass">
    <PassphraseInput
      bind:value={passphrase}
      label={noun === 'text' ? t('encrypt.passLabelText') : t('encrypt.passLabel')}
      words={10}
      strength
      inlineGenerator
      generateOnMount
      autocomplete="new-password"
      onstrength={(ok) => (passOk = ok)}
    />
    <Alert tone="warn">{noun === 'text' ? t('encrypt.passWarnText') : t('encrypt.passWarn')}</Alert>
    {#if advanced}
      <label class="wf">
        <span>{t('encrypt.workFactor')}</span>
        <select class="field-input" bind:value={workFactor}>
          <option value={0}>{t('encrypt.workFactorDefault')}</option>
          {#each [15, 16, 17, 18, 19, 20, 21, 22] as n (n)}<option value={n}>{n}</option>{/each}
        </select>
      </label>
    {/if}
  </div>
{/if}

<DlgTrustPlugin
  open={trustOpen}
  plugins={check?.plugins ?? []}
  onclose={(ok) => {
    trustOpen = false;
    if (ok) recheck();
  }}
/>

<style>
  .people,
  .pass {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .lbl {
    display: block;
    margin-bottom: 8px;
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--text-muted);
  }
  .combo {
    position: relative;
  }
  .list {
    position: absolute;
    z-index: 5;
    left: 0;
    right: 0;
    margin: 4px 0 0;
    padding: 4px;
    list-style: none;
    background: var(--surface);
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-toast);
    max-height: 280px;
    overflow-y: auto;
  }
  .list li {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding: 9px 10px;
    border-radius: var(--radius);
    cursor: pointer;
    font-size: var(--fs-md);
  }
  .list li.on,
  .list li:hover {
    background: var(--accent-softer);
  }
  .oname {
    font-weight: 600;
  }
  .ometa {
    display: flex;
    gap: 6px;
    align-items: center;
    color: var(--text-muted);
    font-size: var(--fs-sm);
  }
  .tag {
    padding: 1px 7px;
    border-radius: var(--radius-pill);
    font-size: var(--fs-xs);
    font-weight: 700;
  }
  .tag.good {
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .tag.warn {
    background: var(--warn-bg);
    color: var(--warn-text);
  }
  .pasted {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 8px;
    font-size: var(--fs-13);
  }
  .grow {
    flex: 1;
  }
  .muted {
    color: var(--text-muted);
  }
  .advbar {
    display: flex;
    gap: 8px;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 7px 8px 7px 14px;
    border-radius: var(--radius-pill);
    font-size: var(--fs-13);
    font-weight: 600;
    border: 1px solid transparent;
  }
  .chip.good {
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .chip.warn {
    background: var(--warn-bg);
    color: var(--warn-text);
    border-color: #f0c36d;
  }
  .ctag {
    font-family: var(--font-mono);
    font-size: var(--fs-xs);
    padding: 1px 6px;
    border-radius: var(--radius-sm);
    background: rgba(0, 0, 0, 0.08);
  }
  .clabel {
    overflow-wrap: anywhere;
  }
  .x {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: inherit;
    cursor: pointer;
  }
  .x:hover {
    background: rgba(0, 0, 0, 0.1);
  }
  .mix {
    display: flex;
    gap: 12px;
    padding: 16px;
    border-radius: var(--radius-lg);
    border: 1px solid #f0c36d;
    background: var(--warn-bg);
    color: var(--warn-text);
  }
  .mbody {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--fs-13);
    line-height: 1.5;
  }
  .mbody strong {
    font-size: var(--fs-md);
    color: var(--warn-strong);
  }
  .macts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
    margin-top: 6px;
  }
  .link {
    border: 0;
    background: transparent;
    color: inherit;
    font-weight: 700;
    font-size: var(--fs-13);
    text-decoration: underline;
    cursor: pointer;
    padding: 4px 0;
  }
  .count {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  .wf {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--fs-md);
  }
  .wf select {
    width: auto;
    min-width: 140px;
  }
</style>
