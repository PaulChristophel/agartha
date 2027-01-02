import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import source from './runnerCheck.py?raw';
import RunnerCheck from './RunnerCheck.tsx';
import { SCRIPT, readCheck } from './runnerCheck.ts';

const mocks = vi.hoisted(() => ({ ask: vi.fn() }));
vi.mock('../playbooks/salt.ts', () => ({ ask: mocks.ask, command: (value: object) => value }));

const good = {
  python: '3.12.4',
  user: 'root',
  locale: 'C.UTF-8',
  ansible: '/usr/bin/ansible-playbook',
  version: 'ansible-playbook [core 2.16.3]\n  python version = 3.11.2 (main) [GCC]\n',
  works: true,
  error: '',
  ssh: true,
  ssh_keyscan: true,
  sshpass: true,
};
const read = (change: object) => readCheck(JSON.stringify({ ...good, ...change }));
const item = (change: object, name: string) => read(change).find((entry) => entry.name === name);

describe('readCheck', () => {
  it('finds nothing wrong with a complete runner', () => {
    expect(read({}).every(({ state }) => state === 'ok')).toBe(true);
    expect(item({}, 'Ansible')?.found).toBe('2.16.3 with Python 3.11.2, /usr/bin/ansible-playbook');
  });

  it('reads the version of old releases', () => {
    const version = 'ansible-playbook 2.9.27\n  python version = 3.6.8 (default)\n';
    expect(item({ version }, 'Ansible')?.found).toContain('2.9.27 with Python 3.6.8');
  });

  it('lists the other versions of Ansible', () => {
    const entry = { name: '2.16', version: good.version, works: true, error: '' };
    const environment = (change: object) =>
      item({ environments: [{ ...entry, ...change }] }, 'Ansible environment 2.16');
    expect(environment({})).toMatchObject({ state: 'ok', found: '2.16.3 with Python 3.11.2' });
    expect(environment({ version: '', works: false, error: 'bad interpreter' })).toMatchObject({
      state: 'error',
      output: 'bad interpreter',
    });
    expect(environment({ works: false })?.advice).toContain('ansible.posix');
  });

  it('says which versions are too old', () => {
    const old = { version: 'ansible-playbook [core 2.13.13]' };
    expect(item(old, 'Ansible')?.state).toBe('warning');
    const ancient = { version: 'ansible-playbook 2.9.27', works: false };
    expect(item(ancient, 'Results that Agartha can read')?.advice).toContain('2.16 or later');
  });

  it('asks for sshpass only where Ansible needs it', () => {
    expect(item({ sshpass: false }, 'sshpass')?.state).toBe('warning');
    const version = 'ansible-playbook [core 2.19.0]';
    expect(item({ sshpass: false, version }, 'sshpass')).toBeUndefined();
  });

  it('tells what is missing', () => {
    expect(item({ ansible: '', version: '' }, 'Ansible')?.found).toBe('Missing');
    expect(item({ version: '', error: 'bad interpreter' }, 'Ansible')).toMatchObject({
      state: 'error',
      output: 'bad interpreter',
    });
    expect(item({ works: false }, 'Results that Agartha can read')?.advice).toContain(
      'ansible.posix'
    );
    expect(item({ ssh_keyscan: false }, 'OpenSSH client')?.found).toBe('Missing: ssh-keyscan');
    expect(item({ locale: '' }, 'UTF-8 locale')?.state).toBe('error');
    expect(item({ python: '3.5.2' }, 'Python for Agartha')?.state).toBe('error');
  });
});

describe('RunnerCheck', () => {
  beforeEach(() => {
    mocks.ask.mockReset();
  });
  const press = async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RunnerCheck runner="runner1" />
      </QueryClientProvider>
    );
    await userEvent.click(screen.getByRole('button', { name: 'Check runner' }));
  };

  it('has no quotes that would end the program early', () => {
    expect(source).not.toContain("'");
    expect(SCRIPT.startsWith('# Agartha runner check\n')).toBe(true);
  });

  it('shows what the runner has', async () => {
    mocks.ask
      .mockResolvedValueOnce({ runner1: true })
      .mockResolvedValueOnce({ runner1: { retcode: 0, stdout: JSON.stringify(good) } });
    await press();
    expect(await screen.findByText('The runner is ready for playbooks')).toBeVisible();
    expect(mocks.ask.mock.lastCall?.[0]).toMatchObject({ tgt: 'runner1', fun: 'cmd.run_all' });
  });

  it('doesn’t wait for a runner that is down', async () => {
    mocks.ask.mockResolvedValueOnce({ runner1: false });
    await press();
    expect(await screen.findByText('The runner runner1 didn’t answer.')).toBeVisible();
    expect(mocks.ask).toHaveBeenCalledTimes(1);
  });

  it('explains a runner without Python', async () => {
    mocks.ask
      .mockResolvedValueOnce({ runner1: true })
      .mockResolvedValueOnce({ runner1: { retcode: 127, stderr: 'not found' } });
    await press();
    expect(await screen.findByText(/no python3 on its path/)).toBeVisible();
  });
});
