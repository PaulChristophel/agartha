import { it, vi, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';

import { parseAnsi, formatState, formatMinion, formatPayload } from 'src/utils/saltOutput.ts';

import SaltOutput from './SaltOutput.tsx';

const downloadBlob = vi.hoisted(() => vi.fn());
vi.mock('src/utils/downloadBlob.ts', () => ({ downloadBlob }));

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

const states = {
  'cmd_|-fine_|-fine_|-run': { __run_num__: 0, result: true, changes: {} },
  'cmd_|-broken_|-broken_|-run': { __run_num__: 1, result: false, changes: {} },
};

it('copies and downloads what it shows', async () => {
  const user = userEvent.setup();
  render(<SaltOutput name="web 1/x" output={formatMinion('web1', states, true)} data={states} />);
  await user.click(screen.getByRole('button', { name: 'Failed and changed only' }));
  await user.click(screen.getByRole('button', { name: 'Copy' }));
  const text = await navigator.clipboard.readText();
  expect(text).toContain('ID: broken');
  expect(text).not.toContain('ID: fine');
  expect(text).not.toContain('\x1b');

  await user.click(screen.getByRole('button', { name: 'YAML' }));
  expect(screen.queryByRole('button', { name: 'Failed and changed only' })).toBeNull();
  await user.click(screen.getByRole('button', { name: 'Download' }));
  const [blob, name] = downloadBlob.mock.calls[0] as [Blob, string];
  expect(name).toBe('web_1_x.yaml');
  expect(blob.size).toBeGreaterThan(50);
});

it('finds text and steps through the matches', async () => {
  const user = userEvent.setup();
  render(<SaltOutput output={'one Two\ntwo three'} />);
  expect(screen.queryByRole('group', { name: 'Output format' })).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Search' }));
  await user.type(screen.getByRole('textbox', { name: 'Search the output' }), 'two');
  expect(await screen.findByText('1 of 2')).toBeInTheDocument();
  await user.keyboard('{Enter}');
  expect(screen.getByText('2 of 2')).toBeInTheDocument();
  await user.keyboard('{Enter}');
  expect(screen.getByText('1 of 2')).toBeInTheDocument();
  await user.keyboard('x');
  expect(await screen.findByText('No matches')).toBeInTheDocument();
  await user.keyboard('{Escape}');
  expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
});
