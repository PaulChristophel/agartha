import { render, screen } from '@testing-library/react';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import ConformityTrend from './ConformityTrend.tsx';

const get = vi.hoisted(() => vi.fn());
vi.mock('src/api/client.ts', () => ({ apiClient: { get } }));

const day = (date: string, conforming: number) => ({
  day: date,
  total: 200,
  conforming,
  non_conforming: 200 - conforming,
  failed_to_run: 0,
  no_highstate: 0,
});

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ConformityTrend />
    </QueryClientProvider>
  );

describe('ConformityTrend', () => {
  beforeEach(() => get.mockReset());

  it('compares the first day with the last', async () => {
    get.mockResolvedValue({ data: [day('2026-12-01', 150), day('2026-12-20', 181)] });
    show();
    expect(await screen.findByText(/^Conforming minions: 90.5%, from 75% on/)).toBeVisible();
  });

  it('shows nothing for a single day', async () => {
    get.mockResolvedValue({ data: [day('2026-12-01', 150)] });
    const { container } = show();
    await vi.waitFor(() => expect(get).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});
