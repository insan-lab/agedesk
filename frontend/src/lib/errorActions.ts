// What the user can do next for an error (Errors.dc.html): one primary
// action per kind. Pure, unit-tested; ErrorCard.svelte runs them.
import type { AppError } from './errors';

export type ErrorActionId =
  | 'copyKey' // copy my public key (to send it to the sender)
  | 'check' // open the file in Inspect
  | 'unlock' // unlock the vault
  | 'passphrase' // enter the passphrase
  | 'importKey' // My keys → import
  | 'plugins' // Settings → plugins
  | 'retry' // try again (I plugged it in)
  | 'folder' // choose another folder
  | 'askCopy' // copy a ready-made "please send it again" message
  | 'copyDetails'; // copy the technical details for IT

/** Actions the page must handle itself (they depend on what the page is doing). */
export const pageActions: ErrorActionId[] = ['unlock', 'passphrase', 'retry', 'folder'];

// 'plugins' on a not-approved plugin opens the approval dialog; a page that can retry does so afterwards.

/** errorActions lists the buttons for an error, best first. */
export function errorActions(e: AppError): ErrorActionId[] {
  const types = Array.isArray(e.params?.stanzaTypes) ? (e.params!.stanzaTypes as string[]) : [];
  switch (e.kind) {
    case 'no-match':
      return types.some((t) => t.startsWith('ssh-')) ? ['importKey', 'check'] : ['copyKey', 'check'];
    case 'vault-locked':
      return ['unlock'];
    case 'passphrase-required':
    case 'wrong-passphrase':
      return ['passphrase'];
    case 'plugin-not-trusted':
    case 'plugin-changed':
    case 'plugin-not-found':
      return ['plugins'];
    case 'needs-plugin':
      return ['retry', 'plugins'];
    case 'truncated':
    case 'corrupted':
    case 'invalid-armor':
      return ['askCopy', 'check'];
    case 'tampered-header':
      return ['copyDetails'];
    case 'disk-full':
    case 'permission':
    case 'output-not-folder':
    case 'exists':
      return ['folder'];
    case 'not-age-file':
    case 'powershell-mangled':
    case 'unsupported-version':
    case 'work-factor-too-high':
      return ['copyDetails'];
    default:
      return [];
  }
}
