// Typed access to the Go services (generated Wails bindings). Every call
// rejects with an AppError (see errors.ts). Secrets are never returned:
// passphrases only go *in* and the caller drops them right after the call.
import * as System from './wailsjs/go/app/SystemService';
import * as Vault from './wailsjs/go/app/VaultService';
import * as Keys from './wailsjs/go/app/KeysService';
import * as Contacts from './wailsjs/go/app/ContactsService';
import * as Settings from './wailsjs/go/app/SettingsService';
import * as Plugins from './wailsjs/go/app/PluginsService';
import * as Pass from './wailsjs/go/app/PassService';
import * as Clipboard from './wailsjs/go/app/ClipboardService';
import * as Crypto from './wailsjs/go/app/CryptoService';
import { EventsOn } from './wailsjs/runtime/runtime';
import { toAppError } from './errors';

export type { app } from './wailsjs/go/models';

export const api = { System, Vault, Keys, Contacts, Settings, Plugins, Pass, Clipboard, Crypto };

/** Backend event names (internal/app/runtime.go). */
export const events = {
  vaultLocked: 'vault:locked',
  vaultUnlocked: 'vault:unlocked',
  vaultCountdown: 'vault:countdown',
  pluginPrompt: 'plugin:prompt',
  openPaths: 'app:open-paths',
  clipboardCleared: 'clipboard:cleared',
  jobProgress: 'job:progress',
  jobDone: 'job:done',
  jobError: 'job:error',
} as const;

/** on subscribes to a backend event; returns the unsubscribe function. */
export function on<T = unknown>(event: string, cb: (data: T) => void): () => void {
  return EventsOn(event, (...data: unknown[]) => cb(data[0] as T));
}

/** call runs a backend call and normalises the rejection to AppError. */
export async function call<T>(p: Promise<T>): Promise<T> {
  try {
    return await p;
  } catch (e) {
    throw toAppError(e);
  }
}

/** hasBackend reports whether the Wails bindings are present. */
export function hasBackend(): boolean {
  return typeof window !== 'undefined' && 'go' in window;
}
