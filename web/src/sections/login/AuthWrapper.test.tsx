import { act, render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { Route, Routes, MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { useSession, sessionStore } from 'src/api/session.ts';

import { takePage } from './returnPath.ts';
import AuthWrapper from './AuthWrapper.tsx';

const mocks = vi.hoisted(() => ({ getSession: vi.fn(), loadPreferences: vi.fn() }));

vi.mock('src/api/auth.ts', () => ({ getSession: mocks.getSession }));
vi.mock('src/api/preferences.ts', () => ({ loadPreferences: mocks.loadPreferences }));

describe('AuthWrapper', () => {
  let queryClient: QueryClient;

  beforeEach(() => {
    sessionStore.reset();
    sessionStorage.clear();
    mocks.loadPreferences.mockResolvedValue({});
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  });

  const renderRoute = () =>
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/protected?minion=web1#top']}>
          <Routes>
            <Route path="/login" element={<div>login page</div>} />
            <Route
              path="/protected"
              element={
                <AuthWrapper>
                  <div>protected page</div>
                </AuthWrapper>
              }
            />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );

  it('renders protected content after the cookie session is validated', async () => {
    mocks.getSession.mockResolvedValue({
      id: 1,
      username: 'alice',
      date_joined: '',
      first_name: 'Alice',
      last_name: 'Example',
      email: 'alice@example.com',
      is_active: true,
      is_staff: false,
      is_superuser: false,
      last_login: '',
    });

    renderRoute();

    expect(await screen.findByText('protected page')).toBeInTheDocument();
    expect(sessionStore.getSnapshot().status).toBe('authenticated');
  });

  it('shows pages only once the session is marked as signed in', async () => {
    mocks.getSession.mockResolvedValue({ id: 1, username: 'alice' });
    const seen: string[] = [];
    const Page = () => {
      const { status } = useSession();
      seen.push(status);
      return <div>page {status}</div>;
    };
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter>
          <AuthWrapper>
            <Page />
          </AuthWrapper>
        </MemoryRouter>
      </QueryClientProvider>
    );
    expect(await screen.findByText('page authenticated')).toBeInTheDocument();
    expect(seen.every((status) => status === 'authenticated')).toBe(true);
  });

  it('shows the page when the preferences can’t be loaded', async () => {
    mocks.getSession.mockResolvedValue({ id: 1, username: 'alice' });
    mocks.loadPreferences.mockRejectedValue(new Error('Server error'));
    renderRoute();
    expect(await screen.findByText('protected page')).toBeInTheDocument();
  });

  it('redirects to login when the cookie session has expired', async () => {
    mocks.getSession.mockRejectedValue(new Error('Unauthorized'));

    renderRoute();

    expect(await screen.findByText('login page')).toBeInTheDocument();
    expect(takePage()).toBe('/protected?minion=web1#top');
    expect(takePage()).toBe('/');
  });

  it('remembers the page when the session ends, but not when the user signs out', async () => {
    mocks.getSession.mockResolvedValue({ id: 1, username: 'alice' });
    const view = renderRoute();
    await screen.findByText('protected page');
    act(() => sessionStore.clear());
    expect(await screen.findByText('login page')).toBeInTheDocument();
    expect(takePage()).toBe('/protected?minion=web1#top');
    view.unmount();

    sessionStore.reset();
    renderRoute();
    await screen.findByText('protected page');
    act(() => sessionStore.signOut());
    expect(await screen.findByText('login page')).toBeInTheDocument();
    expect(takePage()).toBe('/');
  });

  it('cancels session validation when the protected view unmounts', () => {
    let requestSignal: AbortSignal | undefined;
    mocks.getSession.mockImplementation((signal: AbortSignal) => {
      requestSignal = signal;
      return new Promise(() => undefined);
    });

    const view = renderRoute();
    view.unmount();

    expect(requestSignal?.aborted).toBe(true);
  });
});
