import { randomUUID } from 'node:crypto';
import { expect, type Page } from '@playwright/test';

/** The ID of the minion, as in docker-compose/e2e/minion. */
export const MINION = 'e2e-minion';

function setting(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is not set; start the tests with: make test-e2e`);
  return value;
}

/** A text that no earlier test has used. */
export const unique = (name: string) => `${name}-${randomUUID().slice(0, 8)}`;

/** Fills in the form of the sign-in page and sends it. */
export async function submitLogin(page: Page, password = setting('AGARTHA_E2E_PASSWORD')) {
  await page.getByLabel('Username').fill(setting('AGARTHA_E2E_USER'));
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Login' }).click();
}

/** Opens a page as someone who isn't signed in yet, signs in, and waits until the page is back. */
export async function openSignedIn(page: Page, path: string) {
  await page.goto(path);
  await expect(page).toHaveURL('/login');
  await submitLogin(page);
  await expect(page).toHaveURL(path);
}
