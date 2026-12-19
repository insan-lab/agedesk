// Plugin prompts (plugin:prompt events, internal/plugins.Prompt): which ones
// the dialog shows and in what order. Pure, unit-tested.
export type PromptKind = 'message' | 'secret' | 'public' | 'confirm' | 'waiting' | 'error';

export interface Prompt {
  id: number;
  kind: PromptKind;
  plugin: string;
  text: string;
  yes?: string;
  no?: string;
  ref?: number;
}

/** asks: kinds that wait for an answer (Plugins.Respond / Cancel). */
export const asks = (k: PromptKind) => k === 'secret' || k === 'public' || k === 'confirm';

/**
 * applyPrompt returns the new queue after prompt p arrived:
 * - message: not queued (the caller shows a toast);
 * - ask kinds: queued, one dialog at a time;
 * - waiting ("touch your key"): queued once per plugin, behind any question;
 * - error: closes the prompt it refers to (ref) and any waiting notice, because the plugin step ended.
 */
export function applyPrompt(list: Prompt[], p: Prompt): Prompt[] {
  switch (p.kind) {
    case 'message':
      return list;
    case 'error':
      return list.filter((x) => x.id !== p.ref && x.kind !== 'waiting');
    case 'waiting':
      return list.some((x) => x.kind === 'waiting' && x.plugin === p.plugin) ? list : [...list, p];
    default:
      // a question replaces the "touch your key" notice that came before it
      return [...list.filter((x) => x.kind !== 'waiting'), p];
  }
}

/** current is the prompt to show now: questions first, then a waiting notice. */
export function current(list: Prompt[]): Prompt | null {
  return list.find((p) => asks(p.kind)) ?? list.find((p) => p.kind === 'waiting') ?? null;
}

/** answered removes prompt id from the queue. */
export const answered = (list: Prompt[], id: number) => list.filter((p) => p.id !== id);

/** nothingWaiting drops the waiting notices (the job ended). */
export const dropWaiting = (list: Prompt[]) => list.filter((p) => p.kind !== 'waiting');
