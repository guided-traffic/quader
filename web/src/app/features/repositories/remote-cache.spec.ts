import { describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { Notifier } from '../../core/notifier';
import { expectAccessible, helpSigns, renderScreen, settle, text } from '../../testing/screen';
import { RemoteCacheInvalidation } from './remote-cache';

/**
 * **Invalidate cache** of a remote or virtual repository (R-UI-011, Q-UI-2098) over the in-memory fakes: the button opens a question
 * whose plain path invalidates everything of the whole repository; the path prefix and, on a remote, what is invalidated wait under
 * **Advanced**; a refused prefix stays at its field; the status line says what happened.
 */

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const repos = (get: Get) => get(RepositoriesApi) as FakeRepositoriesApi;
const dialog = () => document.querySelector<HTMLElement>('quader-cache-invalidate-dialog');
const buttonIn = (el: ParentNode, label: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label);
/** The toggle of **Advanced**: its text holds the chevron's icon name too. */
const advanced = (d: HTMLElement) => d.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!;

async function render(virtual = false, setup?: (api: FakeRepositoriesApi) => void) {
  const r = await renderScreen(RemoteCacheInvalidation, {
    inputs: { project: 'web', repository: virtual ? 'npm-all' : 'npmjs', virtual },
    setup: (get) => setup?.(repos(get)),
  });
  return { ...r, api: repos(r.get) };
}

async function openDialog(r: Awaited<ReturnType<typeof render>>): Promise<HTMLElement> {
  r.root.querySelector<HTMLButtonElement>('[data-testid="cache-invalidate"]')!.click();
  await settle(r.fixture);
  return dialog()!;
}

describe('Invalidate cache (R-UI-011)', () => {
  it('R-UI-011 the plain path asks first and invalidates metadata and misses of the whole remote', async () => {
    const r = await render(false, (api) => (api.invalidated = 12));
    const d = await openDialog(r);
    expect(text(d.querySelector('h2')!)).toBe('Invalidate the cache of web/npmjs?');
    expect(text(d)).toContain('The next request for each package asks the upstream again. Cached files stay');
    // The details wait under Advanced, closed, with the defaults as the values in their fields.
    const toggle = advanced(d);
    expect(text(toggle)).toContain('Advanced');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(d.querySelector<HTMLInputElement>('input[name="prefix"]')!.value).toBe('');
    expect(d.querySelector<HTMLSelectElement>('select[name="scope"]')!.value).toBe('all');
    expect(r.api.cacheInvalidations).toEqual([]);
    await expectAccessible(d);
    buttonIn(d, 'Invalidate cache')!.click();
    await settle(r.fixture);
    expect(r.api.cacheInvalidations).toEqual([{ ref: 'web/npmjs', body: { path: '', scope: 'all' } }]);
    expect(dialog()).toBeNull();
    expect(r.get(Notifier).notices().map((n) => n.text)).toContain('The cache is invalidated:\u00a012\u00a0cached metadata entries ask the upstream again.');
  });

  it('R-UI-011 under Advanced a prefix and a scope narrow it', async () => {
    const r = await render();
    const d = await openDialog(r);
    advanced(d).click();
    await settle(r.fixture);
    const prefix = d.querySelector<HTMLInputElement>('input[name="prefix"]')!;
    prefix.value = ' @acme ';
    prefix.dispatchEvent(new Event('input'));
    const scope = d.querySelector<HTMLSelectElement>('select[name="scope"]')!;
    scope.value = 'negative';
    scope.dispatchEvent(new Event('change'));
    await settle(r.fixture);
    buttonIn(d, 'Invalidate cache')!.click();
    await settle(r.fixture);
    expect(r.api.cacheInvalidations).toEqual([{ ref: 'web/npmjs', body: { path: '@acme', scope: 'negative' } }]);
    expect(r.get(Notifier).notices().map((n) => n.text)).toContain('The cache is invalidated.');
  });

  it('R-UI-011 a refused prefix stays in the dialog at its field, with Advanced open', async () => {
    const refusal = new ApiError(
      422,
      {
        code: 'validation_failed',
        detail: 'The path prefix must not start or end with a slash.',
        errors: [{ pointer: '/path', code: 'invalid_value', detail: 'must not start or end with a slash' }],
      },
      null,
    );
    const r = await render(false, (api) => (api.invalidateCacheError = refusal));
    const d = await openDialog(r);
    buttonIn(d, 'Invalidate cache')!.click();
    await settle(r.fixture);
    expect(dialog()).not.toBeNull();
    expect(advanced(d).getAttribute('aria-expanded')).toBe('true');
    expect(d.querySelector('.field-error')).not.toBeNull();
    expect(r.get(Notifier).notices()).toEqual([]);
  });

  it('R-UI-011 a virtual repository offers the prefix only and says the members are not touched', async () => {
    const r = await render(true);
    expect(text(r.root)).toContain('Merge the metadata from the members again.');
    const d = await openDialog(r);
    expect(text(d)).toContain("The members' own caches are not touched.");
    expect(d.querySelector('select[name="scope"]')).toBeNull();
    buttonIn(d, 'Invalidate cache')!.click();
    await settle(r.fixture);
    expect(r.api.cacheInvalidations).toEqual([{ ref: 'web/npm-all', body: { path: '' } }]);
    expect(r.get(Notifier).notices().map((n) => n.text)).toContain('The merged metadata is invalidated.');
  });

  it('R-UI-011 Cancel requests nothing and says nothing', async () => {
    const r = await render();
    const d = await openDialog(r);
    buttonIn(d, 'Cancel')!.click();
    await settle(r.fixture);
    expect(dialog()).toBeNull();
    expect(r.api.cacheInvalidations).toEqual([]);
    expect(r.get(Notifier).notices()).toEqual([]);
  });
});

/**
 * **Keep a copy of every downloaded artifact** in the section Cache (R-REPO-044, Q-UI-2114): only on the settings page of a remote whose
 * format can pass artifacts through, checked by default, saved on its own; a gate that needs the copy holds it checked and says why.
 */
describe('Keep a copy of every downloaded artifact (R-REPO-044)', () => {
  const box = (root: ParentNode) => root.querySelector<HTMLInputElement>('[data-testid="cache-store"] .check-row input');
  const reason = (el: Element) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;
  const storage = (inputs: Record<string, unknown>) =>
    renderScreen(RemoteCacheInvalidation, { inputs: { project: 'web', repository: 'releases', canChange: true, ...inputs } });

  it('R-REPO-044 a repository whose format stores every artifact shows no box', async () => {
    const r = await storage({});
    expect(box(r.root)).toBeNull();
    expect(r.root.querySelector('[data-testid="cache-store-manual"]')).toBeNull();
  });

  it("R-UI-050 under the box a link opens the manual's page of a remote without a copy in a tab of its own", async () => {
    const r = await storage({ storeArtifacts: false, format: 'oci' });
    const link = r.root.querySelector<HTMLAnchorElement>('[data-testid="cache-store-manual"]')!;
    expect(link.getAttribute('href')).toBe('/docs/administer/remote-without-a-copy');
    expect([link.target, link.rel]).toEqual(['_blank', 'noopener']);
    expect(link.textContent!.startsWith('What a repository without a copy serves')).toBe(true);
    expect(text(link.querySelector('.visually-hidden')!)).toBe('(opens in a new tab)');
    await expectAccessible(r.root);
  });

  it('R-REPO-044 is checked by default and saves what the writer clears, with what stops working as its help', async () => {
    const r = await storage({ storeArtifacts: true });
    const saved = vi.spyOn(r.fixture.componentInstance.save, 'emit');
    expect(box(r.root)!.checked).toBe(true);
    expect(box(r.root)!.hasAttribute('aria-disabled')).toBe(false);
    expect(helpSigns(r.root)).toEqual([
      [
        'About Keep a copy of every downloaded artifact',
        'Without a copy, every download is fetched from the upstream again and streamed to the client: the upstream must answer each one, and the artifact is never scanned, counted or downloaded ahead.',
      ],
    ]);
    expect(text(r.root)).toContain('Downloaded artifacts are kept. Ask the upstream again for what the repository cached.');
    box(r.root)!.click();
    await settle(r.fixture);
    expect(text(r.root)).toContain('Unsaved changes');
    r.root.querySelector<HTMLButtonElement>('[data-testid="cache-store"] button[type="submit"]')!.click();
    expect(saved.mock.calls).toEqual([[false]]);
    await expectAccessible(r.root);
  });

  it('R-REPO-044 a gate that needs the copy holds it checked and read-only, which is its tooltip', async () => {
    const r = await storage({ storeArtifacts: true, fixedBy: 'A mirror keeps every artifact it discovers.' });
    expect(box(r.root)!.checked).toBe(true);
    expect(box(r.root)!.getAttribute('aria-disabled')).toBe('true');
    expect(reason(box(r.root)!)).toBe('A mirror keeps every artifact it discovers.');
    expect(r.root.querySelector('[data-testid="cache-store"] button[type="submit"]')).toBeNull();
  });

  it('R-REPO-044 a repository that keeps no copy says so while the section is closed, and can be checked again', async () => {
    const r = await storage({ storeArtifacts: false, fixedBy: 'A mirror keeps every artifact it discovers.' });
    const saved = vi.spyOn(r.fixture.componentInstance.save, 'emit');
    expect(text(r.root)).toContain('Downloaded artifacts are not kept.');
    expect(box(r.root)!.checked).toBe(false);
    box(r.root)!.click();
    await settle(r.fixture);
    r.root.querySelector<HTMLButtonElement>('[data-testid="cache-store"] button[type="submit"]')!.click();
    expect(saved.mock.calls).toEqual([[true]]);
  });

  it('R-REPO-044 the help names what the format\'s clients meet without a copy while nothing holds the box; a format without such a cost keeps every format\'s', async () => {
    const every =
      'Without a copy, every download is fetched from the upstream again and streamed to the client: the upstream must answer each one, and the artifact is never scanned, counted or downloaded ahead.';
    const help = async (inputs: Record<string, unknown>) => helpSigns((await storage({ storeArtifacts: true, ...inputs })).root)[0]![1];
    expect(await help({ format: 'huggingface' })).toBe(
      `${every} Files are then downloaded over HTTP, not through Xet, and huggingface_hub cannot download a file above 50 GB that way.`,
    );
    expect(await help({ format: 'nuget' })).toBe(`${every} A package's embedded icon, license and README then answer 404.`);
    expect(await help({ format: 'generic' })).toBe(`${every} Where the upstream has no checksum file, Quader then answers none of its own: the request is not found (404).`);
    expect(await help({ format: 'oci' })).toBe(`${every} An image's signatures are then not fetched from the upstream.`);
    expect(await help({ format: 'vsx' })).toBe(`${every} An editor in a browser then cannot load an extension's files from this repository (404).`);
    expect(await help({ format: 'oci', fixedBy: 'Only images scanned for vulnerabilities can be downloaded from this repository.' })).toBe(every);
    expect(await help({ format: 'npm' })).toBe(every);
  });

  it('R-UI-011 the section says what the cache holds in the format\'s words', async () => {
    const intro = async (format: string) => text((await storage({ format })).root);
    expect(await intro('oci')).toContain('(tag lists, the manifest each tag names, and the images and tags it did not have)');
    expect(await intro('huggingface')).toContain("(a model's information, the commit each branch and tag names, and the models and files it did not have)");
    expect(await intro('ollama')).toContain('(the manifest each tag of a model names, and the models and tags it did not have)');
    expect(await intro('generic')).toContain('(where it redirects a file within its own address, and the files it did not have)');
    // A stored file follows the upstream by its own period, which an invalidation ends only once the file was compared (R-GENERIC-021).
    expect(await intro('generic')).toContain('is on, a stored file is compared with the upstream\'s when it is read after the metadata period.');
    expect(await intro('generic')).toContain('does not shorten that period for a newly stored file');
    expect(await intro('npm')).not.toContain('stored file');
    expect(await intro('npm')).toContain('(package lists, versions, and the packages it did not have)');
  });

  it('R-REPO-044 a reader who may not change the settings sees the box read-only, without a save', async () => {
    const r = await storage({ storeArtifacts: true, canChange: false });
    expect(box(r.root)!.disabled).toBe(true);
    expect(r.root.querySelector('[data-testid="cache-store"] button[type="submit"]')).toBeNull();
  });
});
