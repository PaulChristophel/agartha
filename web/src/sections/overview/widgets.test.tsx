import { it, vi, expect } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import { render, screen } from '@testing-library/react';

import KeysWidget from './KeysWidget.tsx';
import ConformityWidget from './ConformityWidget.tsx';

vi.mock('src/hooks/netapi/wheel/useKeys.ts', () => ({
  default: () => ({
    minions: ['web1'],
    minionsDenied: [],
    minionsPre: ['new1', 'new2'],
    minionsRejected: [],
    isLoading: false,
    error: null,
  }),
}));
vi.mock('src/hooks/conformity/useConformitySummary.ts', () => ({
  useConformitySummary: () => ({
    data: { total: 3, conforming: 1, non_conforming: 0, failed_to_run: 2, no_highstate: 0 },
    isPending: false,
    error: null,
  }),
}));

it('links the counts to the minions and keys behind them', () => {
  render(
    <MemoryRouter>
      <KeysWidget />
      <ConformityWidget />
    </MemoryRouter>
  );
  expect(screen.getByRole('link', { name: 'Unaccepted' })).toHaveAttribute(
    'href',
    '/keys?state=pending'
  );
  expect(screen.getByRole('row', { name: 'Unaccepted 2' })).toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'Failed to run' })).toHaveAttribute(
    'href',
    '/conformity?status=failed_to_run'
  );
});
