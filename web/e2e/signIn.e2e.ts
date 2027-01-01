import { test, expect } from './test.ts';
import { submitLogin, openSignedIn } from './session.ts';

test('a wrong password is refused, and the right one signs in', async ({ page }) => {
  await page.goto('/');
  await expect(page).toHaveURL('/login');

  await submitLogin(page, 'not the password');
  await expect(page.getByRole('alert')).toHaveText(
    'Unable to sign in. Check your credentials and try again.'
  );
  await expect(page).toHaveURL('/login');

  await submitLogin(page);
  await expect(page).toHaveURL('/');
  await page.getByRole('button', { name: 'Account' }).click();
  await expect(page.getByText('End-to-end Test', { exact: true })).toBeVisible();
});

test('the session outlasts a reload and ends with the sign-out', async ({ page }) => {
  await openSignedIn(page, '/saved-jobs');
  const heading = page.getByRole('heading', { name: 'Saved jobs', level: 4 });
  await expect(heading).toBeVisible();
  await page.reload();
  await expect(heading).toBeVisible();

  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('menuitem', { name: 'Logout' }).click();
  await expect(page).toHaveURL('/login');
  await page.goto('/saved-jobs');
  await expect(page).toHaveURL('/login');
});
