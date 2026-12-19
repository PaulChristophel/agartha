import { MemoryRouter } from 'react-router-dom';
import { it, vi, expect, describe } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen, render, waitFor, fireEvent } from '@testing-library/react';

import { logout } from 'src/api/auth.ts';

import AccountPopover from './account-popover';

vi.mock('src/api/auth.ts', () => ({ logout: vi.fn().mockResolvedValue(undefined) }));

describe('AccountPopover', () => {
  it('opens the account menu and logs out', async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <AccountPopover />
        </MemoryRouter>
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button'));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Logout' }));

    await waitFor(() => expect(logout).toHaveBeenCalledOnce());
  });
});
