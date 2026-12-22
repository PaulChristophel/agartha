import { useSyncExternalStore } from 'react';

import { apiClient } from './client.ts';

export type ThemeChoice = 'light' | 'dark' | 'system';

/** Arranges the dashboard. Cards that it doesn't name follow in their usual order. */
export interface DashboardLayout {
  order: string[];
  hidden: string[];
}

export interface Preferences {
  theme: ThemeChoice;
  /** Fills in new commands and playbook runs. */
  target: string;
  target_type: string;
  /** Fills in new commands, in seconds. 0 leaves it to Salt. */
  timeout: number;
  /** The size of tables at first. 0 leaves it to each page. */
  rows_per_page: number;
  dashboard: DashboardLayout;
}

const URL = '/api/v1/preferences';
// index.html reads this too, so that a dark page doesn't start with a white flash.
const THEME_KEY = 'agartha-theme';

function rememberedTheme(): ThemeChoice {
  try {
    const theme = window.localStorage.getItem(THEME_KEY);
    return theme === 'dark' || theme === 'system' ? theme : 'light';
  } catch {
    return 'light';
  }
}

/** The theme stays after signing out, for the sign-in page. */
const defaults = (): Preferences => ({
  theme: rememberedTheme(),
  target: '',
  target_type: 'glob',
  timeout: 0,
  rows_per_page: 0,
  dashboard: { order: [], hidden: [] },
});

const listeners = new Set<() => void>();
let snapshot = defaults();

export const preferencesStore = {
  getSnapshot: () => snapshot,
  subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
  set(preferences: Preferences) {
    try {
      window.localStorage.setItem(THEME_KEY, preferences.theme);
    } catch {
      // Without storage, the theme applies once the preferences are loaded.
    }
    snapshot = preferences;
    listeners.forEach((listener) => listener());
  },
  clear() {
    snapshot = defaults();
    listeners.forEach((listener) => listener());
  },
};

/** Returns the preferences, which AuthWrapper loads before it shows a page. */
export const usePreferences = (): Preferences =>
  useSyncExternalStore(preferencesStore.subscribe, preferencesStore.getSnapshot);

export async function loadPreferences(signal?: AbortSignal): Promise<Preferences> {
  const { data } = await apiClient.get<Preferences>(URL, { signal });
  preferencesStore.set(data);
  return data;
}

export async function savePreferences(preferences: Preferences): Promise<Preferences> {
  const { data } = await apiClient.put<Preferences>(URL, preferences);
  preferencesStore.set(data);
  return data;
}
