import { expect, noPictures, signInLocal, test } from '../support';

test.use({ screenshot: 'off' });

test('token: a token stands on the screen', async ({ page }) => {
  await signInLocal(page);
  await noPictures();
  await page.getByRole('button', { name: 'Create token' }).click();
  const value = await page.locator('#secret-value').inputValue();
  await expect(page.getByText(`${value} again`)).toBeVisible();
});
