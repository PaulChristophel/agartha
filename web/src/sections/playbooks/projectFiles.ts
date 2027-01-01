import { unzipSync } from 'fflate';

/** New contents by path, or null for deleted files. */
export type FileChanges = Record<string, string | null>;

export const fromBase64 = (text: string) =>
  Uint8Array.from(atob(text), (char) => char.charCodeAt(0));

/** Returns the contents of a file as text, or null if it isn't text. */
export function decodeText(data: Uint8Array): string | null {
  if (data.includes(0)) return null;
  try {
    return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(data);
  } catch {
    return null;
  }
}

export const readFile = (archive: Uint8Array, path: string): Uint8Array | undefined =>
  unzipSync(archive, { filter: ({ name }) => name === path })[path];

/** Reads a file from a project's archive. Returns null unless it's text. */
export function readText(archive: Uint8Array, path: string): string | null {
  const data = readFile(archive, path);
  return data ? decodeText(data) : null;
}

/** Lists the project's files as they will be once the changes are saved. */
export function changedFiles(files: string[], changes: FileChanges): string[] {
  const added = Object.keys(changes).filter((path) => !files.includes(path));
  return [...files, ...added].filter((path) => changes[path] !== null).sort();
}

export function withoutChange(changes: FileChanges, path: string): FileChanges {
  return Object.fromEntries(Object.entries(changes).filter(([name]) => name !== path));
}

/** Explains why a file can't be added, or returns an empty string. */
export function pathProblem(
  path: string,
  files: string[],
  example = 'roles/web/tasks/main.yml'
): string {
  if (path.split('/').some((part) => part === '' || part === '.' || part === '..')) {
    return `Enter a path inside the project, such as ${example}.`;
  }
  if (path.includes('\\')) return 'Separate folders with /.';
  if (files.includes(path)) return 'This file already exists.';
  if (files.some((file) => file.startsWith(`${path}/`))) return 'This is already a folder.';
  if (files.some((file) => path.startsWith(`${file}/`))) return 'One of these folders is a file.';
  return '';
}
