// Toast queue. The Toaster component renders them in aria-live regions
// (polite for info/success, assertive for errors).
import type { AppError } from './errors';

export type ToastKind = 'info' | 'success' | 'error';
export interface Toast {
  id: number;
  kind: ToastKind;
  /** i18n key + params, or an AppError to render message + next step */
  key?: string;
  params?: Record<string, string | number>;
  error?: AppError;
}

let next = 1;
export const toasts = $state<Toast[]>([]);

export function dismiss(id: number) {
  const i = toasts.findIndex((t) => t.id === id);
  if (i >= 0) toasts.splice(i, 1);
}

export function toast(kind: ToastKind, key: string, params?: Record<string, string | number>, ms = 6000): number {
  const id = next++;
  toasts.push({ id, kind, key, params });
  if (ms > 0) setTimeout(() => dismiss(id), ms);
  return id;
}

export function toastError(error: AppError, ms = 10000): number {
  const id = next++;
  toasts.push({ id, kind: 'error', error });
  if (ms > 0) setTimeout(() => dismiss(id), ms);
  return id;
}
