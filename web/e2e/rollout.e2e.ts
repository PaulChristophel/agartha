import type { Page } from '@playwright/test';

import { test, expect } from './test.ts';
import { MINION, unique, openSignedIn } from './session.ts';

/** Saves a job with the session of the page. The dialogs for that aren't what is tested here. */
async function saveJob(page: Page, job: object): Promise<number> {
  const response = await page.request.post('/api/v1/saved_jobs', { data: job });
  expect(response.ok(), `saving a job answered with status ${response.status()}`).toBe(true);
  return (await response.json()).id;
}

// Without kwargs, as scripts may save a job. The page of the rollout once crashed then.
const echo = (text: string) => ({
  name: text,
  command: {
    client: 'local',
    async: true,
    tgt: MINION,
    tgtType: 'glob',
    fun: 'test.echo',
    args: [text],
  },
});

test('a rollout waits for an approval and goes on after it', async ({ page }) => {
  await openSignedIn(page, '/saved-jobs');
  const [first, second, rollout] = [unique('first'), unique('second'), unique('rollout')];
  const step = { answers: {}, tgt: '', tgtType: 'glob', wait: 0, time_limit: 2 };
  await saveJob(page, {
    name: rollout,
    steps: [
      { ...step, job_id: await saveJob(page, echo(first)) },
      { ...step, job_id: await saveJob(page, echo(second)), approval: true },
    ],
  });
  await page.reload();

  await page
    .getByRole('row')
    .filter({ has: page.getByRole('cell', { name: rollout, exact: true }) })
    .getByRole('button', { name: 'Run', exact: true })
    .click();
  const dialog = page.getByRole('dialog', { name: `Run ${rollout}?` });
  await dialog.getByRole('button', { name: 'Run', exact: true }).click();
  await expect(page).toHaveURL(/\/rollout\/\d+$/);

  const steps = page.getByRole('main').locator('ol > li');
  await expect(steps).toHaveCount(2);
  await expect(steps.nth(0)).toContainText('Successful');
  await expect(steps.nth(1)).toContainText('Needs approval');
  // The link to its job would show that the step has started.
  await expect(steps.nth(1).getByRole('link', { name: /^Job \d+$/ })).toHaveCount(0);

  // Whoever has to approve it finds it on the list of saved jobs. A new visit, because the page keeps
  // its data for half a minute.
  await page.goto('/saved-jobs');
  await expect(page.getByText(`${rollout} waits for an approval.`)).toBeVisible();
  await page.getByRole('link', { name: rollout, exact: true }).click();

  await page.getByRole('button', { name: 'Approve step 2' }).click();
  await expect(steps.nth(1)).toContainText('Approved by');
  await expect(steps.nth(1)).toContainText('Successful');
  await expect(steps.nth(1).getByRole('link', { name: /^Job \d+$/ })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Stop', exact: true })).toHaveCount(0);
});
