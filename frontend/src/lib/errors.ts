// The shape of errors from Go (internal/app.Error via the Wails
// ErrorFormatter): i18n keys, never raw secrets.
export interface AppError {
  kind: string;
  message: string;
  next: string;
  technical?: string;
  params?: Record<string, unknown>;
}

function isAppError(x: unknown): x is AppError {
  return typeof x === 'object' && x !== null && typeof (x as AppError).kind === 'string' &&
    typeof (x as AppError).message === 'string';
}

function fromJSON(s: string): AppError | undefined {
  try {
    const parsed: unknown = JSON.parse(s);
    if (isAppError(parsed)) return parsed;
  } catch {
    /* not JSON */
  }
  return undefined;
}

/**
 * toAppError normalises whatever a rejected backend promise carried. The
 * Wails runtime rejects with `new Error(<JSON of app.Error>)` (see
 * FormatError in internal/app/errors.go).
 */
export function toAppError(e: unknown): AppError {
  if (isAppError(e)) return e;
  if (typeof e === 'string') return fromJSON(e) ?? unknown(e);
  if (e instanceof Error) return fromJSON(e.message) ?? unknown(e.message);
  return unknown(String(e));
}

function unknown(technical: string): AppError {
  return { kind: 'unknown', message: 'errors.unknown.message', next: 'errors.unknown.next', technical };
}

/** errorParams turns params into t() placeholders (strings/numbers only). */
export function errorParams(e: AppError): Record<string, string | number> {
  const out: Record<string, string | number> = {};
  for (const [k, v] of Object.entries(e.params ?? {})) {
    if (typeof v === 'string' || typeof v === 'number') out[k] = v;
  }
  return out;
}
