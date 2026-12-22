import { it, vi, expect, describe, beforeEach } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within, waitFor, fireEvent } from '@testing-library/react';

import type { Preferences } from 'src/api/preferences.ts';

import { arrange } from './cards.ts';
import ArrangeDialog from './ArrangeDialog.tsx';

const mocks = vi.hoisted(() => ({
  save: vi.fn(),
  preferences: {} as Preferences,
}));
vi.mock('src/api/preferences.ts', () => ({
  usePreferences: () => mocks.preferences,
  savePreferences: mocks.save,
}));

const cards = [
  { id: 'waiting', title: 'Waiting for you' },
  { id: 'failures', title: 'Recent failures' },
  { id: 'keys', title: 'Keys' },
];

beforeEach(() => {
  vi.clearAllMocks();
  mocks.preferences = {
    theme: 'light',
    target: '',
    target_type: 'glob',
    timeout: 0,
    rows_per_page: 0,
    // activity is a card for superusers; this user isn't one now.
    dashboard: { order: ['keys', 'activity', 'gone'], hidden: ['activity'] },
  };
  mocks.save.mockImplementation(async (preferences: Preferences) => preferences);
});

describe('arrange', () => {
  it('puts the named cards first and the others in their usual order', () => {
    expect(arrange(['a', 'b', 'c', 'd'], { order: ['c', 'x', 'a'], hidden: ['a', 'x'] })).toEqual([
      { id: 'c', shown: true },
      { id: 'a', shown: false },
      { id: 'b', shown: true },
      { id: 'd', shown: true },
    ]);
  });

  it('keeps the usual order without a choice', () => {
    expect(arrange(['a', 'b'], { order: [], hidden: [] }).map((row) => row.id)).toEqual(['a', 'b']);
  });
});

describe('ArrangeDialog', () => {
  const show = () =>
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ArrangeDialog open onClose={vi.fn()} cards={cards} />
      </QueryClientProvider>
    );
  const names = () =>
    within(screen.getByRole('list'))
      .getAllByRole('listitem')
      .map((item) => item.textContent);

  it('saves the order and the hidden cards, keeping those the user cannot see now', async () => {
    show();
    expect(names()).toEqual(['Keys', 'Waiting for you', 'Recent failures']);
    fireEvent.click(screen.getByRole('button', { name: 'Move Recent failures up' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Show Keys' }));
    expect(names()).toEqual(['Keys', 'Recent failures', 'Waiting for you']);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(mocks.save).toHaveBeenCalled());
    expect(mocks.save.mock.calls[0][0].dashboard).toEqual({
      order: ['keys', 'failures', 'waiting', 'activity', 'gone'],
      hidden: ['keys', 'activity'],
    });
  });

  it('goes back to the usual order', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Usual order' }));
    expect(names()).toEqual(['Waiting for you', 'Recent failures', 'Keys']);
    expect(screen.getByRole('button', { name: 'Move Waiting for you up' })).toBeDisabled();
  });
});
