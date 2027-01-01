import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, beforeEach } from 'vitest';
import { render, screen, within } from '@testing-library/react';

import Nav from './nav';

const user = vi.hoisted(() => ({ superuser: false, fullAccess: false }));
vi.mock('src/api/session.ts', () => ({
  useSession: () => ({ authUser: { is_superuser: user.superuser } }),
}));
vi.mock('src/api/saltAccess.ts', () => ({
  useSaltAccess: () => ({}),
  isFullAccess: () => user.fullAccess,
}));

const show = () =>
  render(
    <MemoryRouter>
      <Nav openNav onCloseNav={() => {}} />
    </MemoryRouter>
  );
const linksIn = (name: string) =>
  within(screen.getByRole('group', { name }))
    .getAllByRole('link')
    .map((link) => link.textContent);

beforeEach(() => {
  user.superuser = false;
  user.fullAccess = false;
});

it('groups the menu and leaves out what the user can not open', () => {
  show();
  expect(linksIn('Salt')).toContain('minions');
  expect(linksIn('Salt')).not.toContain('events');
  expect(linksIn('Administration')).toEqual(['teams']);
});

it('shows everything to a superuser with full access', () => {
  user.superuser = true;
  user.fullAccess = true;
  show();
  expect(linksIn('Salt')).toContain('events');
  expect(linksIn('Administration')).toEqual(['teams', 'administration', 'audit log']);
  expect(screen.getAllByRole('link').length).toBeGreaterThanOrEqual(18);
});
