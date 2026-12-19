// Pending plugin prompts, fed by the plugin:prompt event (App.svelte mounts
// DlgPlugin, which shows the current one).
import { api, call, events, on } from './api';
import type { AppError } from './errors';
import { toast, toastError } from './toasts.svelte';
import { cancelJob, running } from './jobs.svelte';
import { answered, applyPrompt, current as pick, dropWaiting, type Prompt } from './prompts';

export const prompts = $state({ list: [] as Prompt[] });

export const currentPrompt = () => pick(prompts.list);

let wired = false;
/** listenPrompts subscribes once (called at app start). */
export function listenPrompts() {
  if (wired) return;
  wired = true;
  on<Prompt>(events.pluginPrompt, (p) => {
    if (p.kind === 'message') toast('info', 'plugin.message', { plugin: p.plugin, text: p.text });
    prompts.list = applyPrompt(prompts.list, p);
  });
  // The plugin step is over when the job is: no "touch your key" left behind.
  const clear = () => (prompts.list = dropWaiting(prompts.list));
  on(events.jobDone, clear);
  on(events.jobError, clear);
  on(events.vaultLocked, () => (prompts.list = []));
}

/** respond answers a question; the answer is forwarded to the plugin and not kept. */
export async function respond(id: number, ans: { value?: string; yes?: boolean }) {
  prompts.list = answered(prompts.list, id);
  try {
    await call(api.Plugins.Respond(id, { value: ans.value ?? '', yes: !!ans.yes, cancel: false } as never));
  } catch (e) {
    toastError(e as AppError);
  }
}

/** cancelPrompt cancels one question (Esc / Cancel). */
export async function cancelPrompt(id: number) {
  prompts.list = answered(prompts.list, id);
  try {
    await call(api.Plugins.Cancel(id));
  } catch {
    /* the prompt was already gone */
  }
}

/** cancelWaiting stops a "touch your key" wait: that cancels the job that is waiting. */
export async function cancelWaiting() {
  prompts.list = dropWaiting(prompts.list);
  if (running()) await cancelJob();
  else await api.Plugins.CancelAll();
}
