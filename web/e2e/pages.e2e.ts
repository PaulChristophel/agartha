import type { Page } from '@playwright/test';

import { test, expect } from './test.ts';
import { MINION, openSignedIn } from './session.ts';

/** Opens a page and waits for its data. It may have no errors, neither crashes nor failed requests. */
async function visit(page: Page, path: string) {
  await test.step(path, async () => {
    await page.goto(path);
    const main = page.getByRole('main');
    await expect(main).not.toBeEmpty();
    // This one keeps its connection open.
    if (path !== '/events/live') await page.waitForLoadState('networkidle');
    await expect(page).toHaveURL(path);
    await expect(main.locator('.MuiAlert-colorError')).toHaveCount(0);
  });
}

test('every page of the menu opens without an error', async ({ page }) => {
  await openSignedIn(page, '/help');
  const links = page.getByRole('navigation').locator('a[href^="/"]:not([href="/docs"])');
  await expect(links.filter({ hasText: 'audit log' })).toBeVisible();
  const paths = await links.evaluateAll((found) => found.map((link) => link.getAttribute('href')!));
  expect(paths.length).toBeGreaterThan(15);
  for (const path of new Set([
    ...paths,
    '/preferences',
    '/events/live',
    '/compare-minions',
    '/changelog',
  ])) {
    await visit(page, path);
  }
});

// The API tests ran before, so there are jobs, returns, events and a playbook.
test('pages about a single item open without an error', async ({ page }) => {
  await openSignedIn(page, '/help');
  await visit(page, `/minion/${MINION}`);
  for (const [list, item] of [
    ['/jobs', '/job/'],
    ['/returns', '/return/'],
    ['/events', '/event/'],
    ['/playbooks', '/playbook/'],
    ['/states', '/states?saltenv=base&file='],
    ['/states?tab=agartha', '/states/'],
    ['/pillar?tab=agartha', '/pillar/'],
  ]) {
    await visit(page, list);
    const link = page.getByRole('main').locator(`a[href^="${item}"]:not([href$="/new"])`).first();
    await visit(page, (await link.getAttribute('href'))!);
  }
});

test('a tab from before an update asks to reload', async ({ page, crashes }) => {
  await openSignedIn(page, '/help');
  // As after an update, the files of the other pages are gone.
  await page.route('**/assets/*.js', (route) => route.fulfill({ status: 404 }));
  const menu = page.getByRole('navigation');
  await menu.getByRole('link', { name: 'teams' }).click();
  const notice = page.getByRole('alert').filter({ hasText: 'Agartha may have been updated' });
  await expect(notice).toBeVisible();
  await expect(menu).toBeVisible();
  expect(crashes.length).toBeGreaterThan(0);
  crashes.length = 0;

  await page.unroute('**/assets/*.js');
  await notice.getByRole('button', { name: 'Reload' }).click();
  await expect(page).toHaveURL('/teams');
  await expect(page.getByRole('heading', { name: 'Teams', exact: true })).toBeVisible();
});
