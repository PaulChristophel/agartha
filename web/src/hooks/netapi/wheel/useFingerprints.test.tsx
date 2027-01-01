import { it, vi, expect, beforeEach } from 'vitest';
import { waitFor, renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import useFingerprints from './useFingerprints.ts';

const mocks = vi.hoisted(() => ({ post: vi.fn(), executeWheel: vi.fn() }));
vi.mock('src/api/client.ts', () => ({
  apiClient: { post: mocks.post },
  isApiError: (error: object) => 'status' in error,
}));
vi.mock('src/api/salt.ts', () => ({ executeWheel: mocks.executeWheel }));

const load = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderHook(() => useFingerprints(['web1']), {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
};

beforeEach(() => {
  mocks.post.mockReset();
  mocks.executeWheel.mockReset().mockResolvedValue({ minions: { web1: 'from Salt' } });
});

it('reads the database without asking Salt', async () => {
  mocks.post.mockResolvedValue({ data: { minions: { web1: 'aa:bb' } } });
  const { result } = load();
  await waitFor(() => expect(result.current.data).toEqual({ minions: { web1: 'aa:bb' } }));
  expect(mocks.post.mock.calls[0].slice(0, 2)).toEqual([
    '/api/v1/salt_keys/minion_keys/fingerprints',
    { minions: ['web1'] },
  ]);
  expect(mocks.executeWheel).not.toHaveBeenCalled();
});

it('asks Salt only if the keys are not in the database', async () => {
  mocks.post.mockRejectedValue(Object.assign(new Error('no table'), { status: 404 }));
  const { result } = load();
  await waitFor(() => expect(result.current.data).toEqual({ minions: { web1: 'from Salt' } }));
});

it('shows other failures', async () => {
  mocks.post.mockRejectedValue(Object.assign(new Error('Permission denied'), { status: 403 }));
  const { result } = load();
  await waitFor(() => expect(result.current.error?.message).toBe('Permission denied'));
  expect(mocks.executeWheel).not.toHaveBeenCalled();
});
