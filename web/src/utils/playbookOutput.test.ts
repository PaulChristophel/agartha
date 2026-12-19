import { it, expect, describe } from 'vitest';

import { parseAnsi, formatMinion } from './saltOutput.ts';

const plain = (value: unknown) =>
  parseAnsi(formatMinion('web1', value, false))
    .map(({ text }) => text)
    .join('');

const playbook = (hosts: Record<string, unknown>, stats = {}) => ({
  plays: [{ play: { name: 'Demo' }, tasks: [{ task: { name: 'Do it' }, hosts }] }],
  stats,
  retcode: 0,
});

describe('playbook output', () => {
  it('shows tasks, results and the recap', () => {
    const output = plain(
      playbook(
        { localhost: { changed: true, diff: [{ before: 'a\nb\n', after: 'a\nc\n' }] } },
        { localhost: { ok: 1, changed: 1, failures: 0 } }
      )
    );
    expect(output).toMatch(/^web1:\n\nPLAY \[Demo\] \*+\n\nTASK \[Do it\] \*+\n-b\n\+c\nchanged: /);
    expect(output).toContain('localhost : ok=1  changed=1  unreachable=0  failed=0');
  });

  it.each([
    [
      'failures',
      { failed: true, msg: 'broke', stderr: 'why\n' },
      'failed: [localhost]\n    broke\n    why',
    ],
    ['skipped tasks', { skipped: true, changed: false }, 'skipping: [localhost]'],
    ['debug messages', { _ansible_verbose_always: true, msg: 'hi' }, 'ok: [localhost]\n    hi'],
    [
      'debug variables',
      { _ansible_verbose_always: true, action: 'debug', changed: false, port: 80 },
      'ok: [localhost]\n    port: 80',
    ],
    [
      'loops',
      { results: [{ item: 'a', changed: true }, { item: 'b' }] },
      'changed: [localhost] => (item=a)\nok: [localhost] => (item=b)',
    ],
  ])('shows %s', (_name, result, expected) => {
    expect(plain(playbook({ localhost: result }))).toContain(expected);
  });

  it('explains plays that ran nothing', () => {
    expect(plain({ plays: [{ play: { name: 'Web' }, tasks: [] }], stats: {} })).toContain(
      'Nothing ran.'
    );
  });

  it('drops terminal control sequences', () => {
    expect(plain(playbook({ localhost: { failed: true, msg: '\x1b[2Jtext' } }))).toContain(
      '    text'
    );
  });
});
