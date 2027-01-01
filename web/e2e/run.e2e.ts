import { test, expect } from './test.ts';
import { MINION, unique, openSignedIn } from './session.ts';

test('a command from the Run page shows what the minion returned', async ({ page }) => {
  const text = unique('echo');
  await openSignedIn(page, '/run');
  await page.getByLabel('Target', { exact: true }).fill(MINION);
  await page.getByLabel('Function', { exact: true }).fill('test.echo');
  await page.getByLabel('Arguments', { exact: true }).fill(text);
  await page.getByRole('button', { name: 'Run', exact: true }).click();

  // The command above the output has the text too, so look only at the output.
  await expect(page.locator('pre').filter({ hasText: text })).toContainText(MINION);
});

test('a command in the background links to its job', async ({ page }) => {
  const text = unique('echo');
  await openSignedIn(page, '/run');
  await page.getByLabel('Target', { exact: true }).fill(MINION);
  await page.getByLabel('Function', { exact: true }).fill('test.echo');
  await page.getByLabel('Arguments', { exact: true }).fill(text);
  await page.getByRole('checkbox', { name: 'Async' }).check();
  await page.getByRole('button', { name: 'Run', exact: true }).click();

  // Salt stores the job in the database, where its page reads it.
  await page.getByRole('link', { name: /^View job \d+$/ }).click();
  await expect(page).toHaveURL(/\/job\/\d+$/);
  await page
    .getByRole('row')
    .filter({ hasText: MINION })
    .getByText('Return', { exact: true })
    .click();
  await expect(page.locator('pre').filter({ hasText: text })).toContainText(MINION);
});
