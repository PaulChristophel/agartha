import { expect, test as base } from '@playwright/test';

/** Fails a test if the page crashes, and says why. Otherwise only an element would be missing. */
export const test = base.extend<{ crashes: void }>({
  crashes: [
    async ({ page }, use) => {
      const errors: string[] = [];
      page.on('pageerror', (error) => errors.push(error.stack ?? error.message));
      await use();
      expect(errors, 'uncaught errors in the page').toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };
