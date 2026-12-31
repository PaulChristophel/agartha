import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { sessionStore } from 'src/api/session.ts';

import TwoFactor from './TwoFactor.tsx';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), isAxiosError: () => false }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks, isApiError: () => false }));

const codes = ['aaaa-bbbb-cccc-dddd', 'eeee-ffff-gggg-hhhh'];

const show = (status: object) => {
  mocks.get.mockResolvedValue({
    data: {
      available: true,
      enabled: false,
      required: false,
      recovery_codes: 0,
      methods: ['ldap'],
      ...status,
    },
  });
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <TwoFactor />
      </MemoryRouter>
    </QueryClientProvider>
  );
};

describe('TwoFactor', () => {
  beforeEach(() => {
    mocks.post.mockReset().mockImplementation((url: string) =>
      Promise.resolve(
        url.endsWith('/setup')
          ? {
              data: {
                secret: 'ABCDEFGH',
                address: 'otpauth://totp/Agartha:alice?secret=ABCDEFGH',
              },
            }
          : { status: 200, data: { recovery_codes: codes, return: [{}] } }
      )
    );
    sessionStore.setAuthenticated({ username: 'alice' } as never);
  });

  it('sets up an app and shows the recovery codes', async () => {
    show({});
    await userEvent.click(await screen.findByRole('button', { name: 'Set up' }));
    await userEvent.type(screen.getByLabelText('Your password'), 'secret{Enter}');
    expect(await screen.findByText('ABCD EFGH')).toBeVisible();
    await userEvent.type(screen.getByLabelText('Code'), '123456{Enter}');
    expect(await screen.findByText(codes[0])).toBeVisible();
    expect(mocks.post).toHaveBeenCalledWith('/auth/two_factor/enable', {
      username: 'alice',
      password: 'secret',
      method: 'ldap',
      code: '123456',
    });
    // Escape must not lose them.
    await userEvent.keyboard('{Escape}');
    expect(screen.getByText(codes[1])).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'I have saved them' }));
    await waitFor(() => expect(screen.queryByText(codes[0])).toBeNull());
    expect(mocks.post).toHaveBeenCalledWith('/api/v1/netapi/login', {});
  });

  it('signs out whoever needs a second factor and removes it', async () => {
    mocks.post.mockResolvedValue({ status: 204, data: '' });
    show({ enabled: true, required: true, recovery_codes: 1 });
    expect(await screen.findByText(/1 recovery code is left/)).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Change app' }));
    await userEvent.type(screen.getByLabelText('Code'), '123456{Enter}');
    await waitFor(() => expect(sessionStore.getSnapshot().status).toBe('anonymous'));
  });

  it('stays away from accounts without a password here', async () => {
    const { container } = show({ methods: [] });
    await waitFor(() => expect(mocks.get).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});
