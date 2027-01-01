import { unzipSync } from 'fflate';

import type { MasterRoot } from 'src/hooks/saltTrees/useMasterFiles.ts';
import type { TreeKind, TreeInput } from 'src/hooks/saltTrees/useSaltTrees.ts';

import { runPath } from '../run/form.ts';
import { decodeText } from '../playbooks/projectFiles.ts';

/** New contents by path: text, other data, or null for deleted files. */
export type Edits = Record<string, string | Uint8Array<ArrayBuffer> | null>;

/** The only file of pillar. */
export const PILLAR_FILE = 'init.sls';

/** The server takes no larger files. */
export const MAX_FILE = 2 * 1024 * 1024;

export const LABELS: Record<TreeKind, { title: string; one: string; roots: string }> = {
  states: { title: 'States', one: 'states', roots: 'file_roots' },
  pillar: { title: 'Pillar', one: 'pillar', roots: 'pillar_roots' },
};

/** Explains why a name can't be used, or returns an empty string. */
export const nameProblem = (name: string) =>
  /^[a-z0-9][a-z0-9_-]{0,63}$/.test(name)
    ? ''
    : 'Use up to 64 lowercase letters, digits, - and _, starting with a letter or digit.';

/** Explains why an environment can't be used, or returns an empty string. */
export const saltenvProblem = (saltenv: string) =>
  /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(saltenv)
    ? ''
    : 'Use up to 64 letters, digits, - and _, starting with a letter or digit.';

/** Returns the name for state.apply of a file in the states with the given name. */
export function stateName(name: string, path: string): string | null {
  if (!path.endsWith('.sls')) return null;
  const parts = path.slice(0, -4).split('/');
  if (parts.at(-1) === 'init') parts.pop();
  // Salt would take a dot for a folder.
  if (parts.some((part) => part.includes('.'))) return null;
  return ['agartha_states', name, ...parts].join('.');
}

/** Opens the Run page with the states filled in, as a test first. */
export const applyPath = (state: string, saltenv: string) =>
  runPath({
    client: 'local',
    async: true,
    batch: '',
    timeout: '',
    tgt: '',
    tgtType: 'glob',
    fun: 'state.apply',
    args: [state],
    kwargs: { ...(saltenv === 'base' ? {} : { saltenv }), test: true },
  });

export function toBase64(data: Uint8Array): string {
  let text = '';
  // More arguments at once would overflow the stack.
  for (let i = 0; i < data.length; i += 8192) {
    text += String.fromCharCode(...data.subarray(i, i + 8192));
  }
  return btoa(text);
}

/** Splits the edits into what the API takes. */
export function toRequest(edits: Edits): Pick<TreeInput, 'changes' | 'uploads'> {
  const changes: TreeInput['changes'] = {};
  const uploads: TreeInput['uploads'] = {};
  for (const [path, content] of Object.entries(edits)) {
    if (content instanceof Uint8Array) uploads[path] = toBase64(content);
    else changes[path] = content;
  }
  return { changes, uploads };
}

/** Keeps text as text, so that it can be edited. */
export const toContent = (data: Uint8Array<ArrayBuffer>) => decodeText(data) ?? data;

const IGNORED = /^(\.git|\.github|\.gitlab|__MACOSX)\/|(^|\/)\.DS_Store$/;

/** Returns stored files as if they were new, for a copy. */
export const copyFiles = (archive: Uint8Array): Edits =>
  Object.fromEntries(
    Object.entries(unzipSync(archive)).map(([path, data]) => [
      path,
      toContent(data as Uint8Array<ArrayBuffer>),
    ])
  );

/** Unpacks a zip file. If all states in it are in one folder, that folder is left out. */
export function unpack(archive: Uint8Array): Record<string, Uint8Array<ArrayBuffer>> {
  const files = Object.entries(
    unzipSync(archive, {
      filter: ({ name, originalSize }) => {
        if (name.endsWith('/') || IGNORED.test(name)) return false;
        if (originalSize > MAX_FILE) throw new Error(`${name} is larger than 2 MB.`);
        return true;
      },
    })
  );
  if (files.length === 0) throw new Error('The zip file is empty.');
  let skip = 0;
  if (files.some(([path]) => path.endsWith('.sls'))) {
    const folders = files.map(([path]) => path.split('/').slice(0, -1));
    while (folders[0][skip] && folders.every((folder) => folder[skip] === folders[0][skip])) {
      skip += 1;
    }
  }
  return Object.fromEntries(
    files.map(([path, data]) => [
      path.split('/').slice(skip).join('/'),
      data as Uint8Array<ArrayBuffer>,
    ])
  );
}

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} bytes`;
  if (bytes < 1024 * 1024) return `${Math.ceil(bytes / 1024)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

/** Puts the files of all folders of an environment together, as minions see them. */
export const filesOf = (roots: MasterRoot[], saltenv: string) =>
  [
    ...new Set(roots.filter((root) => root.saltenv === saltenv).flatMap(({ files }) => files)),
  ].sort();

/** Lists what is directly in a folder, which is '' or ends with a slash. */
export function folderContents(files: string[], folder: string) {
  const inside = files.filter((file) => file.startsWith(folder));
  const names = inside.map((file) => file.slice(folder.length));
  return {
    folders: [
      ...new Set(
        names.filter((name) => name.includes('/')).map((name) => name.slice(0, name.indexOf('/')))
      ),
    ],
    files: names.filter((name) => !name.includes('/')),
  };
}
