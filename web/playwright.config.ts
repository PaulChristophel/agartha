import { devices, defineConfig } from '@playwright/test';

// docker-compose/script/e2e-test.sh starts Agartha and Salt, and then these tests.
export default defineConfig({
  testDir: './e2e',
  // Not .test.ts, which Vitest would run as well.
  testMatch: '*.e2e.ts',
  forbidOnly: Boolean(process.env.CI),
  // They share one Salt master, and a retry would hide that something only works sometimes.
  workers: 1,
  retries: 0,
  timeout: 120_000,
  expect: { timeout: 30_000 },
  reporter: 'list',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: process.env.AGARTHA_E2E_URL,
    actionTimeout: 30_000,
    screenshot: 'only-on-failure',
    // Traces hold the session cookie and the password.
    trace: 'off',
  },
});
