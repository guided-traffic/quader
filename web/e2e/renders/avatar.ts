import { Page, expect } from '@playwright/test';
import { amend } from './answer';

/** A portrait to cut an avatar from, drawn in the page: a head and shoulders left of the middle of a wide picture. */
async function portrait(p: Page): Promise<Buffer> {
  const url = await p.evaluate(() => {
    const [w, h] = [1200, 800];
    const canvas = Object.assign(document.createElement('canvas'), { width: w, height: h });
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('no canvas');
    const wall = ctx.createLinearGradient(0, 0, w, h);
    wall.addColorStop(0, '#f2d3a2');
    wall.addColorStop(1, '#c98a5b');
    ctx.fillStyle = wall;
    ctx.fillRect(0, 0, w, h);
    const oval = (colour: string, x: number, y: number, rx: number, ry: number): void => {
      ctx.fillStyle = colour;
      ctx.beginPath();
      ctx.ellipse(x, y, rx, ry, 0, 0, Math.PI * 2);
      ctx.fill();
    };
    oval('#7fa38a', 980, 760, 210, 330);
    oval('#5d8570', 1090, 800, 190, 260);
    oval('#3b2a22', 470, 330, 172, 200);
    oval('#2f5d7c', 470, 850, 330, 270);
    oval('#d9a07c', 470, 560, 62, 110);
    oval('#e9b592', 470, 370, 132, 168);
    oval('#3b2a22', 470, 222, 150, 78);
    oval('#2b211d', 420, 372, 11, 14);
    oval('#2b211d', 520, 372, 11, 14);
    oval('#b9614f', 470, 462, 34, 9);
    return canvas.toDataURL('image/png');
  });
  return Buffer.from(url.slice(url.indexOf(',') + 1), 'base64');
}

const isAccount = /\/api\/v1\/users\/me$/;

/**
 * The profile's avatar (R-UI-051, R-UI-301): the card with a picture, then the crop dialog with a chosen photo, its section zoomed and
 * moved to the face. Nothing is stored, so no other screen's avatar changes.
 */
export async function* avatarCrop(p: Page): AsyncGenerator<string> {
  const image = await portrait(p);
  await p.route(isAccount, (route) => amend<'User'>(route, { avatarUrl: `data:image/png;base64,${image.toString('base64')}` }));
  await p.reload();
  await expect(p.locator('quader-picture-card button')).toHaveCount(2);
  yield 'avatar';
  await p.unroute(isAccount);
  await p.reload();
  await expect(p.locator('quader-picture-card button')).toHaveCount(1);
  await p.locator('quader-picture-card input[type="file"]').setInputFiles({ name: 'portrait.png', mimeType: 'image/png', buffer: image });
  const editor = p.locator('quader-picture-dialog [role="application"]');
  await expect(editor.locator('canvas')).toBeVisible();
  for (let i = 0; i < 4; i++) await editor.press('+');
  for (let i = 0; i < 2; i++) await editor.press('Shift+ArrowRight');
  for (let i = 0; i < 2; i++) await editor.press('Shift+ArrowDown');
  yield 'crop';
  await p.keyboard.press('Escape');
}
