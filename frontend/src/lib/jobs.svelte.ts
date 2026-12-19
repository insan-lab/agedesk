// The running (or just finished) encrypt job, shared by the Encrypt page,
// the progress dialog and the toasts, so it survives navigating away.
import { api, call, events, on } from './api';
import type { AppError } from './errors';
import { toast, toastError } from './toasts.svelte';
import { session } from './session.svelte';

// Event payloads (internal/app/crypto.go; events aren't in the generated models).
export interface JobProgress {
  id: string;
  bytes: number;
  total: number;
  speed: number;
  eta: number;
  item: number;
  items: number;
  name: string;
}
export interface JobResult {
  input: string;
  output?: string;
  bytes?: number;
  deleted?: boolean;
  /** decrypt: file | folder, files extracted, entries skipped, and which key opened it */
  kind?: 'file' | 'folder';
  files?: number;
  skipped?: number;
  openedWith?: string;
  openedClass?: 'yes' | 'no' | 'passphrase' | 'unknown';
  error?: AppError;
  deleteError?: AppError;
}
export interface JobDone {
  id: string;
  results: JobResult[];
  ok: number;
  failed: number;
}
export interface JobError {
  id: string;
  error: AppError;
  results: JobResult[];
}

export interface JobMeta {
  /** which dialog wording; decrypt results are shown on the Decrypt page itself */
  kind?: 'encrypt' | 'decrypt';
  /** i18n key of the subtitle and its params (e.g. "Post-quantum · for 8 keys") */
  subtitle: string;
  params: Record<string, string | number>;
  items: { path: string; name: string; outName: string }[];
  deleteOriginal: boolean;
}

export const job = $state({
  id: '',
  meta: null as JobMeta | null,
  progress: null as JobProgress | null,
  done: null as JobDone | null,
  error: null as JobError | null,
  /** dialog visible ("Run in background" hides it) */
  open: false,
  cancelling: false,
});

export const running = () => !!job.id && !job.done && !job.error;

export function startTracking(id: string, meta: JobMeta) {
  Object.assign(job, { id, meta, progress: null, done: null, error: null, open: true, cancelling: false });
}

export function closeJob() {
  Object.assign(job, { id: '', meta: null, progress: null, done: null, error: null, open: false, cancelling: false });
}

export async function cancelJob() {
  if (!running() || job.cancelling) return;
  job.cancelling = true;
  try {
    await call(api.Crypto.Cancel(job.id));
  } catch (e) {
    toastError(e as AppError);
  }
}

let wired = false;
/** listenJobs subscribes once to the job events (called at app start). */
export function listenJobs() {
  if (wired) return;
  wired = true;
  on<JobProgress>(events.jobProgress, (p) => {
    if (p.id === job.id) job.progress = p;
  });
  on<JobDone>(events.jobDone, (d) => {
    if (d.id !== job.id) return;
    job.done = d;
    // A decrypt shows its results on the Decrypt page; the dialog just goes away.
    if (job.meta?.kind === 'decrypt' && session.route === 'decrypt') job.open = false;
    else if (!job.open) toast(d.failed ? 'info' : 'success', d.failed ? 'job.toast.doneSome' : 'job.toast.done', { count: d.ok, failed: d.failed });
  });
  on<JobError>(events.jobError, (e) => {
    if (e.id !== job.id) return;
    job.error = e;
    if (e.error?.kind === 'canceled') {
      closeJob();
      toast('info', 'job.toast.canceled');
    } else if (job.meta?.kind === 'decrypt' && session.route === 'decrypt') job.open = false;
    else if (!job.open) toastError(e.error);
  });
}
