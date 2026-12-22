import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';

import AnsibleFactsView from './AnsibleFactsView.tsx';

const mocks = vi.hoisted(() => ({ useAnsibleFacts: vi.fn() }));

vi.mock('src/hooks/saltMinion/useAnsibleFacts.ts', () => ({ default: mocks.useAnsibleFacts }));

describe('AnsibleFactsView', () => {
  beforeEach(() => mocks.useAnsibleFacts.mockReset());

  it('says how to get facts when no playbook gathered any', () => {
    mocks.useAnsibleFacts.mockReturnValue({ data: null, isLoading: false, error: null });
    render(<AnsibleFactsView minion="web1" />);
    expect(
      screen.getByText(/No playbook has gathered facts on this minion yet/)
    ).toBeInTheDocument();
    expect(mocks.useAnsibleFacts).toHaveBeenCalledWith('web1');
  });

  it('shows the main facts and the run that gathered them', () => {
    mocks.useAnsibleFacts.mockReturnValue({
      data: {
        minion: 'web1',
        run_id: 7,
        run_name: 'Patch web servers',
        facts: { ansible_kernel: '6.12.0', ansible_architecture: 'x86_64' },
        facts_at: '2026-12-22T12:00:00Z',
      },
      isLoading: false,
      error: null,
    });
    render(<AnsibleFactsView minion="web1" />);
    expect(screen.getByText(/Facts from Patch web servers/)).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Facts' })).toHaveTextContent('6.12.0');
    expect(screen.getByText('All facts')).toBeInTheDocument();
  });

  it('shows a failure to read the facts', () => {
    mocks.useAnsibleFacts.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('boom'),
    });
    render(<AnsibleFactsView minion="web1" />);
    expect(screen.getByRole('alert')).toBeInTheDocument();
  });
});
