// The mixing rule in the UI (D-008, D-033): post-quantum keys can't share a
// file (or a group) with classic/SSH keys. Unknown plugins never block, but
// get a warning. The backend enforces the same rule; this is for disabling
// choices up front with a plain explanation (unit-tested).

export type KeyClass = 'pq' | 'classic' | 'unknown-plugin' | '';

export type JoinVerdict = 'ok' | 'mixed' | 'unknown';

/** combine returns the class of a set after adding c ('' = empty set). */
export function combine(a: KeyClass, b: KeyClass): KeyClass {
  if (!a) return b;
  if (!b) return a;
  if (a === b) return a;
  if (a === 'unknown-plugin') return b;
  if (b === 'unknown-plugin') return a;
  return a; // mixed: caller checks canJoin first
}

/** canJoin says whether a key of class c may join a set of class group. */
export function canJoin(group: KeyClass, c: KeyClass): JoinVerdict {
  if (c === 'unknown-plugin' || group === 'unknown-plugin') return 'unknown';
  if (!group || !c || group === c) return 'ok';
  return 'mixed';
}

/** classOfSet folds a list of classes, returning 'mixed' if PQ and classic meet. */
export function classOfSet(cs: KeyClass[]): KeyClass | 'mixed' {
  let acc: KeyClass = '';
  for (const c of cs) {
    if (canJoin(acc, c) === 'mixed') return 'mixed';
    acc = combine(acc, c);
  }
  return acc;
}
