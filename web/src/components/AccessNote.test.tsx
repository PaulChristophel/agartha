import { MemoryRouter } from 'react-router-dom';
import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';

import type { SaltAccess } from 'src/api/saltAccess.ts';

import AccessNote from './AccessNote.tsx';

const mocks = vi.hoisted(() => ({ access: undefined as SaltAccess | undefined }));
vi.mock('src/api/saltAccess.ts', () => ({ useSaltAccess: () => mocks.access }));

describe('AccessNote', () => {
  beforeEach(() => {
    mocks.access = undefined;
  });

  it('stays away until access is known and for users who see everything', () => {
    const { rerender } = render(<AccessNote of="minions" />, { wrapper: MemoryRouter });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    mocks.access = {
      all_minions: true,
      all_jobs: true,
      targets: [],
      master_commands: false,
      cache_flush: true,
      all_pillar: true,
      pillar_targets: [],
    };
    rerender(<AccessNote of="jobs" />);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('names the minions and shortens long lists', () => {
    mocks.access = {
      all_minions: false,
      all_jobs: false,
      targets: ['web*', 'a', 'b', 'c', 'd', 'e', 'f'],
      master_commands: false,
      cache_flush: true,
      all_pillar: true,
      pillar_targets: [],
    };
    render(<AccessNote of="jobs" />, { wrapper: MemoryRouter });
    expect(screen.getByRole('alert')).toHaveTextContent('web*, a, b, c, d and 2 more.');
  });

  it('follows minions and jobs separately', () => {
    mocks.access = {
      all_minions: false,
      all_jobs: true,
      targets: [],
      master_commands: false,
      cache_flush: true,
      all_pillar: true,
      pillar_targets: [],
    };
    const { rerender } = render(<AccessNote of="jobs" />, { wrapper: MemoryRouter });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    rerender(<AccessNote of="minions" />);
    expect(screen.getByRole('alert')).toHaveTextContent('any minions');
  });
});
