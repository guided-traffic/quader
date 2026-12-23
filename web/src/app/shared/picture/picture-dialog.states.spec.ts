import { beforeEach, describe, expect, it } from 'vitest';
import { cdp, page } from 'vitest/browser';
import { Avatar } from '../../api/identity-api';
import type { PictureAccess } from '../../api/pictures-api';
import { problem } from '../../api/testing/access-fakes';
import { click, expectState, openDialog, serverFailure, stable, until } from '../../testing/states';
import { Cut } from './crop';
import { PictureDialog, PictureDialogData } from './picture-dialog';
import { ChosenPicture, PICTURE_MAX_BYTES, PICTURE_TOOLS, choosePicture, openPicture } from './picture-file';
import { PictureSubject } from './picture-subject';
import { TestBed } from '@angular/core/testing';

type Paint = (ctx: CanvasRenderingContext2D, width: number, height: number) => void;

/** Red grows to the right and green downwards, so a pixel says which point of the picture it shows. */
const map: Paint = (ctx, width, height) => {
  const image = ctx.createImageData(width, height);
  for (let i = 0; i < width * height; i++) image.data.set([((i % width) / width) * 255, (Math.floor(i / width) / height) * 255, 0, 255], i * 4);
  ctx.putImageData(image, 0, 0);
};

/** A photo: a sky, a sun and two hills. */
const landscape: Paint = (ctx, w, h) => {
  const sky = ctx.createLinearGradient(0, 0, 0, h);
  sky.addColorStop(0, '#3f6fa8');
  sky.addColorStop(1, '#f3c38b');
  ctx.fillStyle = sky;
  ctx.fillRect(0, 0, w, h);
  for (const [colour, x, y, r] of [['#fff2c4', 0.6, 0.35, 0.12], ['#4d6b52', 0.3, 1.3, 0.7], ['#2f4a3c', 0.75, 1.4, 0.75]] as const) {
    ctx.fillStyle = colour;
    ctx.beginPath();
    ctx.arc(x * w, y * h, r * Math.min(w, h), 0, Math.PI * 2);
    ctx.fill();
  }
};

/** A dark logo on nothing. */
const logo: Paint = (ctx, w, h) => {
  ctx.fillStyle = '#1f3a5f';
  ctx.fillRect(w * 0.2, h * 0.2, w * 0.25, h * 0.6);
  ctx.beginPath();
  ctx.arc(w * 0.65, h * 0.5, h * 0.3, 0, Math.PI * 2);
  ctx.fill();
};

function file(paint: Paint, width: number, height: number, type = 'image/png'): Promise<File> {
  const canvas = Object.assign(document.createElement('canvas'), { width, height });
  paint(canvas.getContext('2d') as CanvasRenderingContext2D, width, height);
  return new Promise((resolve) => canvas.toBlob((b) => resolve(new File([b as Blob], 'picture', { type })), type, 0.9));
}

/** The JPEG with an EXIF block that says its orientation (R-API-055): 6 is a phone held upright. */
async function turned(jpeg: File, orientation: number): Promise<File> {
  const tiff = [0x4d, 0x4d, 0, 0x2a, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, orientation, 0, 0, 0, 0, 0, 0];
  const exif = [0x45, 0x78, 0x69, 0x66, 0, 0, ...tiff];
  const bytes = new Uint8Array(await jpeg.arrayBuffer());
  const app1 = new Uint8Array([0xff, 0xe1, 0, exif.length + 2, ...exif]);
  return new File([bytes.slice(0, 2), app1, bytes.slice(2)], 'photo.jpg', { type: 'image/jpeg' });
}

/** The state's dialog: its subject, a chosen file or the stored picture, and the calls it makes. */
interface Case {
  readonly subject?: PictureSubject;
  readonly file?: File;
  readonly stored?: { readonly file: File; readonly cut: Cut };
  readonly access?: Partial<PictureAccess>;
}

const REPOSITORY: PictureSubject = {
  kind: 'repository',
  name: 'platform-engineering/release-candidates-for-the-customer-portal-frontend',
  format: 'npm',
};
const never = (): Promise<never> => new Promise(() => undefined);

async function open({ subject = { kind: 'user' }, file: chosenFile, stored, access }: Case) {
  let chosen: ChosenPicture | null = null;
  const sent: unknown[] = [];
  const answer: Avatar = { url: '/api/v1/avatars/a', cut: { zoom: 1, x: 0.5, y: 0.5 }, width: 1, height: 1 };
  if (chosenFile) {
    TestBed.configureTestingModule({});
    chosen = (await choosePicture(chosenFile, TestBed.inject(PICTURE_TOOLS))) as ChosenPicture;
    TestBed.resetTestingModule();
  }
  const data: PictureDialogData = {
    subject,
    chosen,
    access: {
      read: async () => ({ value: { ...answer, cut: stored?.cut ?? answer.cut }, etag: '"1"' }),
      source: async () => stored?.file as Blob,
      set: async (image, cut) => (sent.push([image, cut]), answer),
      recut: async (cut) => (sent.push(cut), answer),
      remove: async () => undefined,
      ...access,
    },
  };
  const { panel } = await openDialog(PictureDialog, { data, width: '40rem', disableClose: true });
  if (chosenFile || stored) await until(() => panel.querySelector('.ground canvas') !== null, 'the picture');
  const editor = panel.querySelector('[role="application"]') as HTMLElement;
  const zoom = () => panel.querySelector('input[type="range"]')?.getAttribute('aria-valuetext');
  return { panel, editor, zoom, sent, chosen };
}

/** The point of the `map` picture a preview shows at a place of it, both as shares. */
function shown(panel: HTMLElement, x: number, y: number): readonly [number, number] {
  const preview = panel.querySelector('.preview canvas') as HTMLCanvasElement;
  const [red = 0, green = 0] = (preview.getContext('2d') as CanvasRenderingContext2D).getImageData(x * 255, y * 255, 1, 1).data;
  return [red / 255, green / 255];
}

/** The real pointer, through the browser: the editor captures it, which it cannot do with an event a test made up. */
async function pointer(type: 'mousePressed' | 'mouseMoved' | 'mouseReleased', x: number, y: number): Promise<void> {
  const frame = window.frameElement?.getBoundingClientRect() ?? { left: 0, top: 0 };
  await cdp().send('Input.dispatchMouseEvent', { type, x: frame.left + x, y: frame.top + y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1 });
}

async function touch(type: 'touchStart' | 'touchMove' | 'touchEnd', points: readonly (readonly [number, number])[]): Promise<void> {
  const frame = window.frameElement?.getBoundingClientRect() ?? { left: 0, top: 0 };
  await cdp().send('Input.dispatchTouchEvent', { type, touchPoints: points.map(([x, y], id) => ({ x: frame.left + x, y: frame.top + y, id })) });
}

describe('the crop dialog in a browser (R-UI-301)', () => {
  beforeEach(() => page.viewport(1440, 900));

  it('R-UI-301 a wide photo, a tall one and a transparent logo', async () => {
    const wide = await file(landscape, 1200, 500, 'image/jpeg');
    const tall = await file(landscape, 400, 900, 'image/jpeg');
    const transparent = await file(logo, 400, 300);
    await expectState('picture-user-wide', () => open({ file: wide }));
    await expectState('picture-project-tall', () => open({ subject: { kind: 'project', name: 'Customer portal' }, file: tall }));
    await expectState('picture-repository-transparent', () => open({ subject: REPOSITORY, file: transparent }));
  });

  it('R-UI-301 loading, sending and refusing', async () => {
    const stored = { file: await file(landscape, 640, 480), cut: { zoom: 2, x: 0.6, y: 0.5 } };
    await expectState('picture-loading', () => open({ access: { read: never } }));
    await expectState('picture-load-failure', () => open({ access: { read: () => Promise.reject(serverFailure()) } }));
    const send = (set: PictureAccess['set']) => async () => {
      const { panel } = await open({ file: stored.file, access: { set } });
      await click(panel, 'Save');
    };
    await expectState('picture-sending', send(never));
    await expectState('picture-refused', send(() => Promise.reject(problem(503, 'server_busy'))));
    await expectState('picture-failure', send(() => Promise.reject(serverFailure())));
  });

  it('R-UI-301 at 390 by 700 px nothing in the dialog scrolls, with the longest name of a repository', async () => {
    await page.viewport(390, 700);
    const picture = await file(landscape, 640, 480);
    for (const subject of [{ kind: 'user' }, REPOSITORY] as const) {
      const { panel } = await open({ subject, file: picture });
      const body = panel.querySelector('.dialog-body') as HTMLElement;
      expect(body.scrollHeight, `${subject.kind}: the body's content`).toBeLessThanOrEqual(body.clientHeight);
      expect(panel.getBoundingClientRect().height).toBeLessThanOrEqual(700 - 32);
      TestBed.resetTestingModule();
    }
  });

  it('R-UI-301 the wheel, a drag that ends outside the editor, the slider and the keyboard move what the previews show', async () => {
    const { panel, editor, zoom } = await open({ file: await file(map, 400, 400) });
    expect(zoom()).toBe('1');
    const box = editor.getBoundingClientRect();
    const centre = [box.left + box.width / 2, box.top + box.height / 2] as const;
    // The wheel zooms at the pointer: the frame's lower right corner stays the picture's.
    const half = box.height * 0.4;
    editor.dispatchEvent(new WheelEvent('wheel', { deltaY: -462.1, clientX: centre[0] + half, clientY: centre[1] + half, cancelable: true }));
    await stable();
    expect(zoom()).toBe('2');
    expect(shown(panel, 1, 1)[0]).toBeCloseTo(1, 1);
    expect(shown(panel, 0, 0)[0]).toBeCloseTo(0.5, 1);
    // Half a frame to the right and down, ending outside the editor: a quarter of the picture.
    await pointer('mousePressed', ...centre);
    await pointer('mouseMoved', centre[0] + 10, centre[1] + 10);
    await pointer('mouseMoved', centre[0] + half, centre[1] + half * 2);
    await stable();
    expect(centre[1] + half * 2).toBeGreaterThan(box.bottom);
    expect(shown(panel, 0.5, 0.5)[0]).toBeCloseTo(0.5, 1);
    expect(shown(panel, 0.5, 0.5)[1]).toBeCloseTo(0.25, 1);
    await pointer('mouseReleased', centre[0] + half, centre[1] + half * 2);
    await pointer('mouseMoved', centre[0], centre[1]);
    await stable();
    expect(shown(panel, 0.5, 0.5)[0]).toBeCloseTo(0.5, 1);
    // The keyboard: the editor has the focus since the press.
    expect(document.activeElement).toBe(editor);
    for (let i = 0; i < 5; i++) editor.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true, bubbles: true }));
    await stable();
    expect(shown(panel, 0.5, 0.5)[0]).toBeCloseTo(0.25, 1);
    await click(panel, 'Fit');
    expect(zoom()).toBe('1');
    expect(shown(panel, 0.5, 0.5)[1]).toBeCloseTo(0.5, 1);
    const slider = panel.querySelector('input[type="range"]') as HTMLInputElement;
    slider.value = slider.max;
    slider.dispatchEvent(new Event('input', { bubbles: true }));
    await stable();
    expect(zoom()).toBe('8');
  });

  it('R-UI-301 two fingers zoom and move', async () => {
    const { editor, zoom } = await open({ file: await file(map, 400, 400) });
    const box = editor.getBoundingClientRect();
    const [x, y] = [box.left + box.width / 2, box.top + box.height / 2];
    await touch('touchStart', [[x - 30, y], [x + 30, y]]);
    await touch('touchMove', [[x - 60, y], [x + 60, y]]);
    await touch('touchEnd', []);
    await stable();
    expect(zoom()).toBe('2');
  });

  it('R-UI-301 the frame shows the square the previews and the icon show', async () => {
    const { panel, editor } = await open({ stored: { file: await file(map, 800, 400), cut: { zoom: 2, x: 0.7, y: 0.4 } } });
    const picture = (panel.querySelector('.ground canvas') as HTMLElement).getBoundingClientRect();
    const frame = (editor.querySelector('.frame') as HTMLElement).getBoundingClientRect();
    expect(frame.width).toBeCloseTo(editor.getBoundingClientRect().height * 0.8, 0);
    expect((frame.left - picture.left) / picture.width).toBeCloseTo(0.7 - 0.125, 2);
    expect((frame.right - picture.left) / picture.width).toBeCloseTo(0.7 + 0.125, 2);
    expect((frame.top - picture.top) / picture.height).toBeCloseTo(0.4 - 0.25, 2);
    expect(shown(panel, 0, 0)[0]).toBeCloseTo(0.7 - 0.125, 1);
    expect(shown(panel, 1, 1)[1]).toBeCloseTo(0.4 + 0.25, 1);
  });

  it('R-UI-301 a photo stored on its side stands upright, is reduced, and leaves the browser without its EXIF block', async () => {
    const photo = await turned(await file(map, 2000, 1500, 'image/jpeg'), 6);
    const { panel, chosen, sent } = await open({ file: photo });
    const canvas = chosen?.canvas as HTMLCanvasElement;
    expect([canvas.width, canvas.height]).toEqual([886, 1182]);
    // A quarter turn clockwise: the file's left edge is the picture's top, its top edge the picture's right.
    expect(shown(panel, 1, 0.5)[1]).toBeCloseTo(0, 1);
    expect(shown(panel, 0.5, 0)[0]).toBeLessThan(0.2);
    await click(panel, 'Save');
    const [image] = sent[0] as [Blob, Cut];
    expect(image.type).toBe('image/jpeg');
    expect(image.size).toBeLessThanOrEqual(PICTURE_MAX_BYTES);
    expect(new TextDecoder('latin1').decode(await image.arrayBuffer())).not.toContain('Exif');
  });

  it('R-UI-301 a transparent picture is sent transparent and shown on white', async () => {
    const { panel, chosen, sent } = await open({ file: await file(logo, 400, 300) });
    const ground = getComputedStyle(panel.querySelector('.preview') as Element).backgroundColor;
    expect(ground).toBe('rgb(255, 255, 255)');
    await click(panel, 'Save');
    const [image] = sent[0] as [Blob, Cut];
    expect(image).toBe(chosen?.file);
    const back = (await openPicture(image, TestBed.inject(PICTURE_TOOLS))) as HTMLCanvasElement;
    expect(back.getContext('2d')?.getImageData(2, 2, 1, 1).data[3]).toBe(0);
  });
});

