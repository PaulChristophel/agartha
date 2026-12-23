import type { PropsWithChildren } from 'react';
import { it, vi, expect, afterEach } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import useStatus from './useStatus.ts';

const api = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: api }));

afterEach(() => {
  vi.useRealTimers();
});

it('notices when Salt stops and starts answering', async () => {
  vi.useFakeTimers();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const advance = (time: number) => act(() => vi.advanceTimersByTimeAsync(time));
  api.get.mockResolvedValue({ data: { return: 'Welcome' } });
  const { result, unmount } = renderHook(() => useStatus(), {
    wrapper: ({ children }: PropsWithChildren) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
  expect(result.current.isStatusLoading).toBe(true);
  await advance(10);
  expect(result.current).toEqual({ status: 'OK', isStatusLoading: false });
  api.get.mockRejectedValue(new Error('offline'));
  await advance(60_000);
  expect(result.current.status).toBe('Error');
  api.get.mockResolvedValue({ data: { return: 'Welcome' } });
  await advance(60_000);
  expect(result.current.status).toBe('OK');
  unmount();
});
