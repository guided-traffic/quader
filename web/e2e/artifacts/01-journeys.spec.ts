import { breakGlassPassword, expect, signInLocal, signOut, test } from '../support';

// Journeys on the fixture server of renders/journey-artifacts.spec.ts: they fail where a credential is near.

const NEVER = 'a heading that no page has';

test('refused: the sign-in is refused with the password in its field', async ({ page }) => {
  await page.route('**/auth/local/login', (route) => route.fulfill({ status: 401, contentType: 'application/problem+json', body: '{"code":"refused"}' }));
  await signInLocal(page);
});

test('typed: the page is asked for the field that holds the password', async ({ page }) => {
  await page.goto('/ui/en/login?auto_sign_in=false');
  await page.getByLabel('Password').fill(breakGlassPassword);
  await expect(page.getByLabel('Password')).toHaveValue('');
});

test('signed-in: a screen after the sign-in lacks what is asked for', async ({ page }) => {
  await signInLocal(page);
  await page.getByRole('button', { name: 'Load the list' }).click();
  await expect(page.getByRole('heading', { name: NEVER })).toBeVisible();
});

test('api: the management API gives no answer', async ({ page, admin }) => {
  await signInLocal(page);
  await admin.get(process.env['QUADER_ARTIFACTS_NO_ANSWER']!);
});

test('signed-out: the page after the sign-out lacks what is asked for', async ({ page }) => {
  await signInLocal(page);
  await signOut(page);
  await expect(page.getByRole('heading', { name: NEVER })).toBeVisible();
});

test('two-people: one has left when the page of the other lacks what is asked for', async ({ browser, baseURL }) => {
  const open = async () => (await browser.newContext({ baseURL })).newPage();
  const [first, second] = [await open(), await open()];
  await signInLocal(first);
  await signInLocal(second);
  await first.context().close();
  await expect(second.getByRole('heading', { name: NEVER })).toBeVisible();
});
