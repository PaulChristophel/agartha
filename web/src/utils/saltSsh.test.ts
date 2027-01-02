import { it, expect } from 'vitest';

import { parseAnsi, unwrapSsh, formatPayload } from './saltOutput.ts';

const plain = (text: string) =>
  parseAnsi(text)
    .map((segment) => segment.text)
    .join('');

it('finds what a host returned, or why it did not', () => {
  expect(unwrapSsh({ return: false, retcode: 0, jid: '1' })).toBe(false);
  expect(unwrapSsh({ return: 'Debian' })).toBe('Debian');
  expect(unwrapSsh({ _error: 'Failed', stdout: '', stderr: 'refused' })).toBe('refused');
  expect(unwrapSsh({ _error: 'Failed', stdout: '', stderr: '' })).toBe('Failed');
  expect(unwrapSsh(['Rendering SLS failed'])).toEqual(['Rendering SLS failed']);
});

it('shows the states of a return that salt-ssh stored', () => {
  const states = {
    'test_|-ok_|-ok_|-nop': { result: true, comment: 'Success!', changes: {}, name: 'ok' },
  };
  const stored = { id: 'pi1', jid: '1', fun: 'state.apply' };
  expect(plain(formatPayload({ ...stored, return: { return: states, retcode: 0 } }))).toContain(
    'Succeeded: 1'
  );
  // A minion can return such an object itself.
  const own = { ...stored, fun: 'cmd.run_all', retcode: 0, return: { return: 'x' } };
  expect(plain(formatPayload(own))).toContain('return:');
});
