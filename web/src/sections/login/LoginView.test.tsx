import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { AxiosError, type AxiosResponse } from 'axios';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { ApiError } from 'src/api/client.ts';
import { sessionStore } from 'src/api/session.ts';

import LoginView from './LoginView.tsx';
import { rememberPage } from './returnPath.ts';

const mocks = vi.hoisted(() => ({
  getAuthMethods: vi.fn(),
  getSession: vi.fn(),
  login: vi.fn(),
  push: vi.fn(),
  postSaltAuth: vi.fn(),
}));

vi.mock('src/api/auth.ts', () => ({
  getAuthMethods: mocks.getAuthMethods,
  getSession: mocks.getSession,
  login: mocks.login,
}));
vi.mock('src/routes/hooks', () => ({ useRouter: () => ({ push: mocks.push }) }));
vi.mock('src/hooks/auth/useFetchAndStoreSaltAuth.ts', () => ({
  default: () => ({ postSaltAuth: mocks.postSaltAuth }),
}));

describe('LoginView', () => {
  let queryClient: QueryClient;

  beforeEach(() => {
    vi.clearAllMocks();
    sessionStorage.clear();
    sessionStore.clear();
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    mocks.getAuthMethods.mockResolvedValue({ auth_methods: ['local', 'ldap'] });
    mocks.login.mockResolvedValue(undefined);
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
    mocks.postSaltAuth.mockResolvedValue(undefined);
  });

  const renderLogin = (path = '/login') =>
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[path]}>
          <LoginView />
        </MemoryRouter>
      </QueryClientProvider>
    );

  it('explains that there were too many failed sign-ins', async () => {
    const message = 'Too many failed sign-ins. Wait a minute, then try again.';
    mocks.login.mockRejectedValue(
      new ApiError(
        new AxiosError('failed', undefined, undefined, undefined, {
          status: 429,
          data: { message },
        } as AxiosResponse)
      )
    );
    const user = userEvent.setup();
    renderLogin();
    await user.type(screen.getByLabelText('Username'), 'alice');
    await user.type(screen.getByLabelText('Password'), 'wrong');
    await user.click(screen.getByRole('button', { name: 'Login' }));
    expect(await screen.findByText(message)).toBeVisible();
  });

  it('creates the session and redirects after a successful login', async () => {
    const user = userEvent.setup();
    renderLogin();

    await user.type(screen.getByLabelText('Username'), 'alice');
    await user.type(screen.getByLabelText('Password'), 'secret');
    await user.click(screen.getByRole('button', { name: 'Login' }));

    await waitFor(() => expect(mocks.push).toHaveBeenCalledWith('/'));
    expect(mocks.login).toHaveBeenCalledWith({
      username: 'alice',
      password: 'secret',
      method: 'ldap',
    });
    expect(sessionStore.getSnapshot().status).toBe('authenticated');
    expect(mocks.postSaltAuth).toHaveBeenCalledOnce();
  });

  it('signs in when Enter is pressed', async () => {
    const user = userEvent.setup();
    renderLogin();

    await user.type(screen.getByLabelText('Username'), 'alice');
    await user.type(screen.getByLabelText('Password'), 'secret{Enter}');

    await waitFor(() => expect(mocks.push).toHaveBeenCalledWith('/'));
    expect(mocks.login).toHaveBeenCalledOnce();
  });

  it('offers single sign-on without a password form when nothing else is enabled', async () => {
    mocks.getAuthMethods.mockResolvedValue({ auth_methods: ['cas', 'oidc'], oidc_name: 'Example' });
    renderLogin('/login?sso_error=local_account');
    expect(await screen.findByRole('link', { name: 'Sign in with CAS' })).toHaveAttribute(
      'href',
      '/auth/cas/login'
    );
    expect(screen.getByRole('link', { name: 'Sign in with Example' })).toHaveAttribute(
      'href',
      '/auth/oidc/login'
    );
    expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('belongs to a local account');
  });

  it('gets a Salt token once after single sign-on', async () => {
    renderLogin('/login?sso=done');
    await waitFor(() => expect(mocks.push).toHaveBeenCalledWith('/'));
    expect(mocks.login).not.toHaveBeenCalled();
    expect(mocks.postSaltAuth).toHaveBeenCalledOnce();
    expect(sessionStore.getSnapshot().status).toBe('authenticated');
  });

  it.each([
    ['/job/2026?tab=1', '/job/2026?tab=1'],
    ['//example.com', '/'],
    ['/\\example.com', '/'],
    ['/login?sso=done', '/'],
  ])('opens the remembered page %s after signing in', async (remembered, opened) => {
    rememberPage(remembered);
    renderLogin('/login?sso=done');
    await waitFor(() => expect(mocks.push).toHaveBeenCalledWith(opened));
  });

  it('explains when Salt refuses the user after single sign-on', async () => {
    mocks.postSaltAuth.mockRejectedValue(new Error('Unauthorized'));
    renderLogin('/login?sso=done');
    expect(await screen.findByRole('alert')).toHaveTextContent('Salt did not let you in');
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it('shows a consistent error when authentication fails', async () => {
    const user = userEvent.setup();
    mocks.login.mockRejectedValue(new Error('Unauthorized'));
    renderLogin();

    await user.type(screen.getByLabelText('Username'), 'alice');
    await user.type(screen.getByLabelText('Password'), 'wrong');
    await user.click(screen.getByRole('button', { name: 'Login' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Unable to sign in');
    expect(mocks.push).not.toHaveBeenCalled();
  });
});
