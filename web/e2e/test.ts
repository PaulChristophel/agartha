import { expect, test as base } from '@playwright/test';

/**
 * Collects the crashes of pages and fails the test if there are any, and says why. Otherwise only an
 * element would be missing. A test that expects one empties the list.
 */
export const test = base.extend<{ crashes: string[] }>({
  crashes: [
    async ({ page }, use) => {
      const crashes: string[] = [];
      page.on('pageerror', (error) => crashes.push(error.stack ?? error.message));
      // Those that the page shows to the user; see src/main.tsx.
      page.on('console', (message) => {
        if (message.text().startsWith('A page crashed:')) crashes.push(message.text());
      });
      await use(crashes);
      expect(crashes, 'crashes of the page').toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };
