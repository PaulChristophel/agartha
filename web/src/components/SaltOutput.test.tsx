import { it, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';

import { parseAnsi, formatState, formatPayload } from 'src/utils/saltOutput.ts';

import SaltOutput from './SaltOutput.tsx';

const plain = (output: string) =>
  parseAnsi(output)
    .map((segment) => segment.text)
    .join('');

it('shows the job details of a stored return before the return itself', () => {
  expect(plain(formatPayload({ id: 'web1', fun: 'test.ping', return: true }))).toBe(
    'fun:\n    test.ping\nid:\n    web1\n\nweb1:\n    True'
  );
  expect(plain(formatPayload({ minions: ['web1'] }))).toBe('minions:\n    - web1');
});

it('formats a single state, including one with an unusual key', () => {
  expect(plain(formatState('cmd_|-Update CA_|-update-ca_|-run', { result: null }))).toContain(
    '          ID: Update CA\n    Function: cmd.run\n        Name: update-ca\n      Result: None'
  );
  expect(plain(formatState('odd', { result: true }))).toContain('ID: odd');
});

it('switches between Salt output and YAML', async () => {
  const user = userEvent.setup();
  const data = { __sls__: 'nginx', result: true };
  render(<SaltOutput output="formatted" data={data} />);
  expect(screen.getByText('formatted')).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'YAML' }));
  expect(screen.getByText(/__sls__: nginx/)).toBeInTheDocument();
  expect(screen.queryByText('formatted')).not.toBeInTheDocument();
});
