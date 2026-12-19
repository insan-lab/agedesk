// Where dropped files go (Home drop zone): ".age" files → Decrypt, anything
// else → Encrypt (D-012: Go decides "is age" by content). Pure, unit-tested.
export interface DroppedInfo {
  path: string;
  isAge: boolean;
  error?: string;
}

export type DropTarget = { route: 'encrypt' | 'decrypt'; paths: string[]; ignored: number } | null;

/** dropTarget picks the route and the paths it takes; a mixed drop goes to Encrypt with the age files left out. */
export function dropTarget(infos: DroppedInfo[]): DropTarget {
  const ok = infos.filter((i) => !i.error);
  if (ok.length === 0) return null;
  const plain = ok.filter((i) => !i.isAge);
  if (plain.length === 0) return { route: 'decrypt', paths: ok.map((i) => i.path), ignored: infos.length - ok.length };
  return { route: 'encrypt', paths: plain.map((i) => i.path), ignored: infos.length - plain.length };
}
