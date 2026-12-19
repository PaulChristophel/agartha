import { zipSync, strToU8 } from 'fflate';
import { it, expect, describe } from 'vitest';

import { readText, fromBase64, pathProblem, changedFiles, withoutChange } from './projectFiles.ts';

describe('project files', () => {
  it('reads only text from an archive', () => {
    const archive = zipSync({
      'a/é.yml': strToU8('name: ü\r\n'),
      empty: new Uint8Array(),
      nul: new Uint8Array([65, 0]),
      latin1: new Uint8Array([0xe9]),
    });
    expect(readText(archive, 'a/é.yml')).toBe('name: ü\r\n');
    expect(readText(archive, 'empty')).toBe('');
    expect(readText(archive, 'nul')).toBeNull();
    expect(readText(archive, 'latin1')).toBeNull();
    expect(readText(archive, 'gone')).toBeNull();
    expect([...fromBase64('AP8=')]).toEqual([0, 255]);
  });

  it('lists files with their changes', () => {
    const changes = { b: null, a: 'changed', c: '' };
    expect(changedFiles(['b', 'a'], changes)).toEqual(['a', 'c']);
    expect(withoutChange(changes, 'b')).toEqual({ a: 'changed', c: '' });
  });

  it.each([
    ['', 'inside the project'],
    ['/etc/x', 'inside the project'],
    ['../x', 'inside the project'],
    ['a\\b', 'Separate folders'],
    ['site.yml', 'already exists'],
    ['roles', 'already a folder'],
    ['site.yml/x', 'is a file'],
  ])('refuses to add %s', (path, problem) => {
    expect(pathProblem(path, ['site.yml', 'roles/x'])).toContain(problem);
  });

  it('accepts new paths', () => {
    expect(pathProblem('roles/y/main.yml', ['site.yml', 'roles/x'])).toBe('');
  });
});
