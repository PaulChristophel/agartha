import { zipSync, strToU8 } from 'fflate';
import { it, expect, describe } from 'vitest';

import {
  unpack,
  filesOf,
  MAX_FILE,
  toBase64,
  applyPath,
  stateName,
  toContent,
  toRequest,
  nameProblem,
  folderContents,
} from './trees.ts';

const binary = new Uint8Array([0x89, 0, 0xff]);

describe('states and pillar', () => {
  it.each([
    ['init.sls', 'agartha_states.web'],
    ['nginx.sls', 'agartha_states.web.nginx'],
    ['a/init.sls', 'agartha_states.web.a'],
    ['a/b.sls', 'agartha_states.web.a.b'],
    ['a.b.sls', null],
    ['files/logo.png', null],
  ])('names the state in %s', (path, state) => expect(stateName('web', path)).toBe(state));

  it('checks names', () => {
    for (const name of ['web', '0-a_b']) expect(nameProblem(name)).toBe('');
    for (const name of ['', 'Web', 'a.b', '-a', 'a'.repeat(65)]) {
      expect(nameProblem(name)).not.toBe('');
    }
  });

  it('applies states in their environment, as a test first', () => {
    expect(applyPath('agartha_states.web', 'base')).not.toContain('saltenv');
    expect(applyPath('agartha_states.web', 'dev')).toContain('kwargs=saltenv%3Ddev');
  });

  it('sends text as text and other files in base64', () => {
    expect(toContent(strToU8('ü') as Uint8Array<ArrayBuffer>)).toBe('ü');
    expect(toContent(binary)).toBe(binary);
    expect(toRequest({ 'init.sls': 'a', old: null, 'logo.png': binary })).toEqual({
      changes: { 'init.sls': 'a', old: null },
      uploads: { 'logo.png': 'iQD/' },
    });
    expect(atob(toBase64(new Uint8Array(100_000)))).toHaveLength(100_000);
  });

  it('leaves out the folder that has all states', () => {
    const unpacked = unpack(
      zipSync({
        'repo/web/init.sls': strToU8('a'),
        'repo/web/files/a.png': binary,
        'repo/web/.DS_Store': binary,
        '__MACOSX/x': binary,
      })
    );
    expect(Object.keys(unpacked).sort()).toEqual(['files/a.png', 'init.sls']);
    expect([...unpacked['files/a.png']]).toEqual([...binary]);
    expect(Object.keys(unpack(zipSync({ 'images/a.png': binary })))).toEqual(['images/a.png']);
    expect(() => unpack(zipSync({}))).toThrow('empty');
    expect(() => unpack(zipSync({ big: new Uint8Array(MAX_FILE + 1) }))).toThrow(
      'larger than 2 MB'
    );
  });

  it('lists folders as minions see them', () => {
    const roots = [
      { saltenv: 'base', path: '/srv/a', files: ['top.sls', 'web/init.sls'] },
      { saltenv: 'base', path: '/srv/b', files: ['web/files/a', 'web/init.sls'] },
      { saltenv: 'dev', path: '/srv/dev', files: ['dev.sls'] },
    ];
    const files = filesOf(roots, 'base');
    expect(files).toEqual(['top.sls', 'web/files/a', 'web/init.sls']);
    expect(folderContents(files, '')).toEqual({ folders: ['web'], files: ['top.sls'] });
    expect(folderContents(files, 'web/')).toEqual({ folders: ['files'], files: ['init.sls'] });
  });
});
