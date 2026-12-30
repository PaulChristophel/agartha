import { MemoryRouter } from 'react-router-dom';
import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { useTheme } from '@mui/material/styles';

import ThemeProvider from 'src/theme';
import { preferencesStore, type Preferences } from 'src/api/preferences.ts';

import PreferencesView from './PreferencesView.tsx';

const mocks = vi.hoisted(() => ({ put: vi.fn() }));

vi.mock('src/api/client.ts', () => ({ apiClient: { put: mocks.put }, isApiError: () => false }));

const Mode = () => <output>{useTheme().palette.mode}</output>;

const renderView = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ThemeProvider>
        <Mode />
        <MemoryRouter>
          <PreferencesView />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>
  );

const unset: Preferences = {
  theme: 'light',
  target: '',
  target_type: 'glob',
  timeout: 0,
  rows_per_page: 0,
  dashboard: { order: [], hidden: [] },
};

describe('PreferencesView', () => {
  beforeEach(() => {
    preferencesStore.set(unset);
    mocks.put.mockReset().mockImplementation((_url, data) => Promise.resolve({ data }));
  });

  it('applies the theme right away and keeps it for the sign-in page', async () => {
    renderView();
    await userEvent.type(screen.getByLabelText('Target'), 'web*');
    await userEvent.click(screen.getByRole('button', { name: 'Dark' }));
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('dark'));
    expect(mocks.put).toHaveBeenCalledWith('/api/v1/preferences', { ...unset, theme: 'dark' });
    expect(screen.getByLabelText('Target')).toHaveValue('web*');

    preferencesStore.set({ ...unset, theme: 'dark', target: 'secret*' });
    preferencesStore.clear();
    expect(preferencesStore.getSnapshot()).toEqual({ ...unset, theme: 'dark' });
  });

  it('saves the defaults', async () => {
    renderView();
    const button = screen.getByRole('button', { name: 'Save defaults' });
    expect(button).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Target'), 'web*');
    await userEvent.type(screen.getByLabelText('Timeout in seconds'), '3x0');
    await userEvent.click(button);
    expect(await screen.findByText('Saved.')).toBeVisible();
    expect(preferencesStore.getSnapshot()).toEqual({ ...unset, target: 'web*', timeout: 30 });
  });

  it('keeps the old theme when saving fails', async () => {
    mocks.put.mockRejectedValue(new Error('Failed to save your preferences.'));
    renderView();
    await userEvent.click(screen.getByRole('button', { name: 'Dark' }));
    expect(await screen.findByText('Failed to save your preferences.')).toBeVisible();
    expect(screen.getByText('light')).toBeVisible();
  });
});
