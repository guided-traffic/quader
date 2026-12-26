import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, problem } from '../../api/testing/access-fakes';
import { AvatarStore } from '../../core/avatar-store';
import { Profile } from '../../features/profile/profile';
import { seriousViolations } from '../../testing/axe';
import { answerOf, buttonByText, holdCalls, renderScreen, settle, text } from '../../testing/screen';
import { robotDataUri } from '../ui/robot';
import { PICTURE_TOOLS } from './picture-file';
import { PictureSubject, cardTexts, dialogTitle, placesOf } from './picture-subject';
import { fakeTools, pictureFile } from './testing';

const SEED = '00000000-0000-7000-8000-000000000001';
const STORED = `/api/v1/avatars/${'0'.padStart(64, 'a')}`;

describe('The picture card and the crop dialog on the profile', () => {
  // The card loads the dialog when it opens; loaded here, no test waits for the module.
  beforeAll(() => import('./picture-dialog'));

  async function render(avatarUrl: string | null = null) {
    const screen = await renderScreen(Profile, {
      providers: [{ provide: PICTURE_TOOLS, useValue: fakeTools({ width: 640, height: 480 }) }],
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.meResult = { ...api.meResult, avatarUrl } as FakeIdentityApi['meResult'];
      },
    });
    const { fixture } = screen;
    const api = screen.get(IdentityApi) as FakeIdentityApi;
    const card = screen.root.querySelector('quader-picture-card') as HTMLElement;
    const dialog = () => document.querySelector<HTMLElement>('quader-picture-dialog');
    const body = () => dialog() as HTMLElement;
    const press = (root: ParentNode, label: string) => answerOf(fixture, () => buttonByText(root, label).click());
    const choose = async (file: File, root: HTMLElement = card): Promise<void> => {
      const input = root.querySelector('input[type="file"]') as HTMLInputElement;
      Object.defineProperty(input, 'files', { configurable: true, value: { item: () => file, length: 1 } });
      await answerOf(fixture, () => input.dispatchEvent(new Event('change')));
    };
    const key = (name: string, target: Element = document.body) =>
      answerOf(fixture, () => target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true })));
    const editor = () => body().querySelector('[role="application"]') as HTMLElement;
    const sent = () => api.calls.filter((c) => /^(set|recut|remove)Avatar/.test(c));
    return { ...screen, api, card, dialog, body, press, choose, key, editor, sent, store: screen.get(AvatarStore) };
  }

  it('R-UI-051 without an avatar the card shows the robot, offers a file and says what is kept', async () => {
    const { card, root } = await render();
    expect(card.querySelector('quader-avatar img')?.getAttribute('src')).toBe(robotDataUri(SEED));
    expect(buttonByText(card, 'Choose image…')).toBeTruthy();
    expect(text(card)).not.toContain('Remove avatar');
    expect(text(card)).toContain('at most 20 MiB');
    expect(text(card)).toContain('only you can open it');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-301 a chosen file opens the dialog and sends nothing; Save sends it with its cut and the page shows it', async () => {
    const { card, dialog, body, press, choose, key, editor, sent, store, root } = await render();
    await choose(pictureFile());
    expect(text(body())).toContain('Your avatar');
    expect(sent()).toEqual([]);
    expect(await seriousViolations(body())).toEqual([]);
    await key('+', editor());
    await press(body(), 'Save');
    expect(sent()).toHaveLength(1);
    expect(sent()[0]).toMatch(/^setAvatar image\/png 8 1\.1 0\.5/);
    expect(dialog()).toBeNull();
    expect(card.querySelector('quader-avatar img')?.getAttribute('src')).toBe(store.url());
    expect(text(root)).toContain('Remove avatar');
    expect(document.activeElement).toBe(buttonByText(card, 'Change…'));
  });

  it('R-UI-051 a file the browser refuses is told at the button and opens nothing', async () => {
    const { card, dialog, choose, sent } = await render();
    await choose(pictureFile('image/gif'));
    expect(card.querySelector('[role="alert"]')?.textContent).toContain('Only PNG, JPEG and WebP');
    expect(dialog()).toBeNull();
    expect(sent()).toEqual([]);
  });

  it('R-UI-301 Change… opens at the stored cut, and a new cut alone is sent, with its ETag', async () => {
    const { card, body, press, key, editor, sent, api } = await render(STORED);
    await press(card, 'Change…');
    expect(api.calls.slice(-2)).toEqual(['ownAvatar', 'ownAvatarSource']);
    expect(body().querySelector('input[type="range"]')?.getAttribute('aria-valuetext')).toBe('2');
    expect(buttonByText(body(), 'Save')).toHaveProperty('disabled', true);
    await key('0', editor());
    await press(body(), 'Save');
    expect(sent()).toEqual(['recutAvatar "0" 1 0.5 0.5']);
  });

  it('R-UI-301 while the stored picture loads the spinner stands in the editor\'s place', async () => {
    const { fixture, card, body, press, editor, api } = await render(STORED);
    const release = holdCalls(api, 'ownAvatarSource');
    await press(card, 'Change…');
    expect(text(editor())).toContain('Loading the picture.');
    release();
    await settle(fixture);
    expect(text(body())).not.toContain('Loading the picture.');
  });

  it('R-UI-301 a refusal keeps the dialog with its sentence, its cut and the focus on Save', async () => {
    const { fixture, body, press, choose, key, editor, api, sent, store } = await render();
    await choose(pictureFile());
    await key('+', editor());
    api.failure = problem(503, 'server_busy');
    await press(body(), 'Save');
    expect(body().querySelector('[role="alert"]')?.textContent).toContain('The server is too busy');
    expect(store.url()).toBeNull();
    await new Promise((resolve) => setTimeout(resolve));
    await settle(fixture);
    expect(document.activeElement).toBe(buttonByText(body(), 'Save'));
    await press(body(), 'Save');
    expect(sent()[1]).toBe(sent()[0]);
  });

  it('R-UI-301 a click beside the dialog keeps it, Escape and Cancel close it, neither while it sends', async () => {
    const { fixture, dialog, body, press, choose, key, sent, api } = await render();
    const backdrop = () => document.querySelector('.quader-dialog-backdrop') as HTMLElement;
    await choose(pictureFile());
    await answerOf(fixture, () => backdrop().click());
    expect(dialog()).not.toBeNull();
    await key('Escape');
    expect(dialog()).toBeNull();
    await choose(pictureFile());
    await press(body(), 'Cancel');
    expect(dialog()).toBeNull();
    await choose(pictureFile());
    const release = holdCalls(api, 'setAvatar');
    await press(body(), 'Save');
    await key('Escape');
    expect(dialog()).not.toBeNull();
    expect(buttonByText(body(), 'Cancel')).toHaveProperty('disabled', true);
    release();
    await settle(fixture);
    expect(dialog()).toBeNull();
    expect(sent()).toHaveLength(1);
  });

  it('R-UI-051 removing asks first, then shows the robot again', async () => {
    const { card, press, sent, store } = await render(STORED);
    await press(card, 'Remove avatar');
    const confirm = document.querySelector('quader-confirm-dialog') as HTMLElement;
    expect(confirm.textContent).toContain('Remove your avatar?');
    expect(sent()).toEqual([]);
    await press(confirm, 'Remove avatar');
    expect(sent()).toEqual(['removeAvatar']);
    expect(store.url()).toBeNull();
    expect(card.querySelector('quader-avatar img')?.getAttribute('src')).toBe(robotDataUri(SEED));
  });

  it('R-UI-301 the dialog names a project and a repository, and previews each where it appears', () => {
    const project: PictureSubject = { kind: 'project', name: 'Web' };
    const repository: PictureSubject = { kind: 'repository', name: 'web/npm-release', format: 'npm' };
    const places = (s: PictureSubject) => placesOf(s).map((p) => `${p.name} ${p.side}${p.badge ? ' badge' : ''}`);
    expect(dialogTitle(project)).toBe('Icon of Web');
    expect(dialogTitle(repository)).toBe('Icon of web/npm-release');
    expect(places({ kind: 'user' })).toEqual(['Profile 96', 'Top bar 32']);
    expect(places(project)).toEqual(['Lists 32', 'Side bar 20']);
    expect(places(repository)).toEqual(['Repository page 40', 'Lists 32 badge']);
    expect(cardTexts('project').kept).toContain('only those who may change the icon');
    expect(cardTexts('repository').purpose).toContain('the icon of its format');
  });
});
