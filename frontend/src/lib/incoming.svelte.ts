// Paths handed from one screen to another (Home drop zone → Encrypt). Paths
// only; contents never reach JS.
export const incoming = $state({ paths: [] as string[] });

export function takeIncoming(): string[] {
  const p = incoming.paths;
  incoming.paths = [];
  return p;
}
