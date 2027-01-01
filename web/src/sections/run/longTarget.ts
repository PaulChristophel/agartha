import { sessionStore } from 'src/api/session.ts';

const KEY = 'agartha.run-target.';
/** Stands in the address for a target that is too long for it. */
const PARAM = 'tgt_ref';
/** Proxies often refuse addresses of 4 to 8 kB, and commas take three characters there. */
const MAX_LENGTH = 1500;

const user = () => sessionStore.getSnapshot().authUser?.username ?? '';

/** Names a target by its content, so that the same one is stored once. */
const nameOf = (target: string) => {
  let hash = 0;
  for (let i = 0; i < target.length; i += 1)
    hash = (Math.imul(hash, 31) + target.charCodeAt(i)) | 0;
  return `${target.length.toString(36)}-${(hash >>> 0).toString(36)}`;
};

/** Moves a long target from the address into this browser tab, where a reload finds it. */
export function storeLongTarget(params: URLSearchParams) {
  const target = params.get('tgt') ?? '';
  params.delete(PARAM);
  if (target.length <= MAX_LENGTH) return;
  const name = nameOf(target);
  try {
    // Only the latest one matters, and storage is small.
    Object.keys(sessionStorage)
      .filter((key) => key.startsWith(KEY))
      .slice(0, -9)
      .forEach((key) => sessionStorage.removeItem(key));
    sessionStorage.setItem(KEY + name, JSON.stringify({ user: user(), target }));
  } catch {
    // The long address still works in most cases.
    return;
  }
  params.delete('tgt');
  params.set(PARAM, name);
}

/** Puts a long target back. Without it, the target stays empty, so that nothing else runs. */
export function restoreLongTarget(params: URLSearchParams) {
  const name = params.get(PARAM);
  if (!name) return;
  params.set('tgt', '');
  try {
    const stored = JSON.parse(sessionStorage.getItem(KEY + name) ?? '') as {
      user: string;
      target: string;
    };
    if (stored.user === user()) params.set('tgt', stored.target);
  } catch {
    // It was stored in another tab.
  }
}

/** Whether the address stands for a target that only another browser tab knows. */
export function isTargetLost() {
  const params = new URLSearchParams(window.location.search);
  restoreLongTarget(params);
  return params.has(PARAM) && !params.get('tgt');
}
