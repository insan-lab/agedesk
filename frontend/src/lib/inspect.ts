// Pure helpers for the Inspect screen (unit-tested).

export interface Sizes {
  header: number;
  armor: number;
  overhead: number;
  minPayload: number;
  maxPayload: number;
}

export interface Segment {
  id: 'data' | 'overhead' | 'armor' | 'header';
  bytes: number;
  /** width in percent: proportional, but never so thin it disappears (the bar isn't to scale for small parts) */
  pct: number;
}

const MIN_PCT = 3;

/** barSegments turns the size breakdown into bar segments that always add up to 100 %. */
export function barSegments(s: Sizes): Segment[] {
  const parts: Segment[] = ([
    { id: 'data', bytes: s.minPayload, pct: 0 },
    { id: 'overhead', bytes: s.overhead, pct: 0 },
    ...(s.armor > 0 ? [{ id: 'armor' as const, bytes: s.armor, pct: 0 }] : []),
    { id: 'header', bytes: s.header, pct: 0 },
  ] as Segment[]).filter((p) => p.bytes > 0);
  const total = parts.reduce((a, p) => a + p.bytes, 0);
  if (!total) return [];
  // Give the small parts their minimum, take it from the biggest.
  let rest = 100;
  for (const p of parts) {
    p.pct = Math.max(MIN_PCT, (p.bytes / total) * 100);
    rest -= p.pct;
  }
  const big = parts.reduce((a, p) => (p.bytes > a.bytes ? p : a), parts[0]);
  big.pct += rest;
  return parts;
}

/** tagMatch: the match says "probably" (a 4-byte tag), not "can open". */
export const isProbably = (confidence: string) => confidence === 'probably';

/** PQ_STANZA_BYTES / CLASSIC_STANZA_BYTES are the typical header cost per recipient (corrected copy, E-xx). */
export const PQ_STANZA_BYTES = 1600;
export const CLASSIC_STANZA_BYTES = 100;

export interface TypeRow {
  type: string;
  count: number;
  postquantum: string;
  linkable: boolean;
}

/** anonymous: no recipient stanza carries a tag, so the file doesn't say who it's for. */
export const anonymous = (types: TypeRow[]) => types.every((t) => !t.linkable);

/** hasPQ / hasClassic say which kinds of recipient the header holds (grease and unknown ignored). */
export const hasPQ = (types: TypeRow[]) => types.some((t) => t.postquantum === 'yes');
export const hasClassic = (types: TypeRow[]) => types.some((t) => t.postquantum === 'no');
