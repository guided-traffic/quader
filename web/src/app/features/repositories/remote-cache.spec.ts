import { describe, expect, it } from 'vitest';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { Notifier } from '../../core/notifier';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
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
    expect(r.get(Notifier).notices().map((n) => n.text)).toContain('The cache is invalidated: 12\u00a0cached metadata entries ask the upstream again.');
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
