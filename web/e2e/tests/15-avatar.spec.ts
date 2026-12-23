import { expect, expectAccessible, signInLocal, signOut, test } from '../support';

// R-UI-051 journey "avatar" (R-UI-301, R-API-055, R-UI-002, R-UI-044): the signed-in user has the generated robot; a chosen PNG opens
// the crop dialog, and its zoomed section replaces the robot in the top bar without a reload; a reload keeps it, the section is changed
// from the stored picture, and the removal brings the robot back. No request leaves the origin while it happens.

// A 64 by 64 pixel PNG of one colour: above the 32 pixel minimum and far under 1 MiB.
const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAT0lEQVR42u3PQQkAAAgEsEtiS1Naygi+hcEKLNXzWgQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQELgtNcOE8DKrYzgAAAABJRU5ErkJggg==',
  'base64',
);

const STORED = /^\/api\/v1\/avatars\/[a-f0-9]{64}$/;

test('R-UI-051 R-UI-301 R-API-055 a user cuts an avatar, sees it in the top bar, changes the cut, and removes it again', async ({ page }) => {
  await signInLocal(page);
  const origin = new URL(page.url()).origin;
  const foreign: string[] = [];
  page.on('request', (r) => {
    if (/^https?:/.test(r.url()) && new URL(r.url()).origin !== origin) foreign.push(r.url());
  });
  const topBar = page.locator('header .user-button .avatar img');
  const chooser = page.locator('quader-picture-card input[type="file"]');
  const dialog = page.getByRole('dialog');
  const writes: string[] = [];
  page.on('request', (r) => {
    if (r.method() !== 'GET' && r.url().includes('/users/me/avatar')) writes.push(r.method());
  });

  await page.goto('/ui/en/user-settings/profile');
  await expect(page.getByRole('heading', { name: 'Public avatar', level: 2 })).toBeVisible();
  await expect(topBar).toHaveAttribute('src', /^data:image\/svg\+xml/);
  await expect(page.getByRole('button', { name: 'Remove avatar' })).toHaveCount(0);
  await expectAccessible(page, 'profile with the generated avatar');

  await test.step('a file of another type is refused in the browser, nothing is sent', async () => {
    await chooser.setInputFiles({ name: 'a.gif', mimeType: 'image/gif', buffer: Buffer.from('GIF89a') });
    await expect(page.getByRole('alert').filter({ hasText: 'Only PNG, JPEG and WebP' })).toBeVisible();
    await expect(dialog).toHaveCount(0);
    expect(writes).toEqual([]);
  });

  await test.step('a PNG opens the dialog and sends nothing; its section is stored and shown here and in the top bar', async () => {
    await chooser.setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: png });
    await expect(dialog.getByRole('heading', { name: 'Your avatar' })).toBeVisible();
    await expectAccessible(page, 'the crop dialog');
    await dialog.getByLabel('Picture section').press('+');
    expect(writes).toEqual([]);
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(dialog).toHaveCount(0);
    expect(writes).toEqual(['PUT']);
    await expect(topBar).toHaveAttribute('src', STORED);
    await expect(page.locator('quader-picture-card img')).toHaveAttribute('src', STORED);
    await expect(page.getByRole('button', { name: 'Remove avatar' })).toBeVisible();
    // The browser loaded the image from quader: it has a width.
    await expect.poll(() => topBar.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256);
    await expectAccessible(page, 'profile with the uploaded avatar');
  });

  await test.step('a reload keeps it', async () => {
    await page.reload();
    await expect(topBar).toHaveAttribute('src', STORED);
  });

  await test.step('the dialog opens the stored picture at its cut, and a new cut sends no image', async () => {
    await page.getByRole('button', { name: 'Change…' }).click();
    await expect(dialog.getByRole('slider', { name: 'Zoom' })).toHaveAttribute('aria-valuetext', '1.1');
    await expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled();
    await dialog.getByRole('button', { name: 'Fit' }).click();
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(dialog).toHaveCount(0);
    expect(writes).toEqual(['PUT', 'PATCH']);
    await expect(topBar).toHaveAttribute('src', STORED);
  });

  await test.step('removing it brings the robot back', async () => {
    await page.getByRole('button', { name: 'Remove avatar' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove avatar' }).click();
    await expect(topBar).toHaveAttribute('src', /^data:image\/svg\+xml/);
    await expect(page.getByRole('button', { name: 'Remove avatar' })).toHaveCount(0);
  });

  expect(foreign, 'requests to another origin').toEqual([]);
  await signOut(page);
});
