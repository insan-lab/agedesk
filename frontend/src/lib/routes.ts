// Route table (pure, unit-tested). Hash URLs: #/home, #/keys, …
export type RouteId =
  | 'home' | 'encrypt' | 'decrypt' | 'inspect' | 'keys' | 'contacts' | 'tools' | 'settings'
  | 'unlock' | 'setup';

export interface RouteDef {
  id: RouteId;
  /** shown in the sidebar (unlock/setup are full-screen) */
  nav: boolean;
  /** needs the unlocked vault; otherwise the Unlock screen is shown */
  needsVault: boolean;
  advancedOnly?: boolean;
}

export const routes: RouteDef[] = [
  { id: 'home', nav: true, needsVault: true },
  { id: 'encrypt', nav: true, needsVault: false },
  { id: 'decrypt', nav: true, needsVault: false },
  { id: 'inspect', nav: true, needsVault: false },
  { id: 'keys', nav: true, needsVault: true },
  { id: 'contacts', nav: true, needsVault: false },
  { id: 'tools', nav: true, needsVault: false, advancedOnly: true },
  { id: 'settings', nav: true, needsVault: false },
  { id: 'unlock', nav: false, needsVault: false },
  { id: 'setup', nav: false, needsVault: false },
];

const byId = new Map(routes.map((r) => [r.id, r]));

export function parseHash(hash: string): RouteId {
  const id = hash.replace(/^#\/?/, '').split(/[/?]/)[0] as RouteId;
  return byId.has(id) ? id : 'home';
}

export interface VaultState {
  exists: boolean;
  unlocked: boolean;
}

/**
 * resolve applies the guards: no vault → setup; a route that needs the
 * vault while it's locked → unlock; Advanced-only routes in Simple → home;
 * setup/unlock when they make no sense → home. While the first-run wizard
 * is running (wizard = true) it keeps the setup route after the vault has
 * been created at step 2.
 */
export function resolve(id: RouteId, v: VaultState, advanced: boolean, wizard = false): RouteId {
  if (!v.exists) return 'setup';
  if (wizard && v.unlocked) return 'setup';
  if (id === 'setup') return v.unlocked ? 'home' : 'unlock';
  if (id === 'unlock' && v.unlocked) return 'home';
  const r = byId.get(id)!;
  if (r.advancedOnly && !advanced) return 'home';
  if (r.needsVault && !v.unlocked) return 'unlock';
  return id;
}

export function navRoutes(advanced: boolean): RouteDef[] {
  return routes.filter((r) => r.nav && (!r.advancedOnly || advanced));
}
