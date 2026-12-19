import { unzipSync } from 'fflate';

/** New contents by path, or null for deleted files. */
export type FileChanges = Record<string, string | null>;

export const fromBase64 = (text: string) =>
  Uint8Array.from(atob(text), (char) => char.charCodeAt(0));

/** Reads a file from a project's archive. Returns null unless it's text. */
export function readText(archive: Uint8Array, path: string): string | null {
  const { [path]: data } = unzipSync(archive, { filter: ({ name }) => name === path });
  if (!data || data.includes(0)) return null;
  try {
    return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(data);
  } catch {
    return null;
  }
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
export function pathProblem(path: string, files: string[]): string {
  if (path.split('/').some((part) => part === '' || part === '.' || part === '..')) {
    return 'Enter a path inside the project, such as roles/web/tasks/main.yml.';
  }
  if (path.includes('\\')) return 'Separate folders with /.';
  if (files.includes(path)) return 'This file already exists.';
  if (files.some((file) => file.startsWith(`${path}/`))) return 'This is already a folder.';
  if (files.some((file) => path.startsWith(`${file}/`))) return 'One of these folders is a file.';
  return '';
}
