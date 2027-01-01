import { ClaimsApi } from '../../api/claims-api';
import { FakeClaimsApi, claim } from '../../api/testing/fakes-claims';
import { button, expectAccessible, renderScreen, searchList, settle, text } from '../../testing/screen';
import { RepositoryAutomaticNames } from './repository-automatic-names';

const REF = 'web/npm-internal';

async function open(claims: ReturnType<typeof claim>[], capabilities?: readonly string[]) {
  const r = await renderScreen(RepositoryAutomaticNames, {
    inputs: { project: 'web', key: 'npm-internal' },
    ...(capabilities ? { capabilities } : {}),
    setup: (get) => void (get(ClaimsApi) as FakeClaimsApi).claims.set(REF, claims),
  });
  return { ...r, claims: r.get(ClaimsApi) as FakeClaimsApi };
}

const auto = (n: number) =>
  Array.from({ length: n }, (_, i) => claim({ pattern: `lib-${i}`, source: 'auto', createdAt: new Date(Date.UTC(2026, 11, 1, 0, i)).toISOString() }));
const names = (root: ParentNode) => [...root.querySelectorAll('[data-testid="names-automatic-row"] th')].map((n) => text(n));

describe('The page of the names a first publish claimed (R-UI-087)', () => {
  it('R-UI-215 lists them fifty at a time, the newest first, and narrows them by a part of the name', async () => {
    const { root, fixture } = await open([claim(), ...auto(60)]);
    expect(text(root.querySelector('h1')!)).toBe('Names claimed by a first publish');
    expect(text(root)).toContain('60 names of npm-internal. Their claims keep them for this repository in the virtual repositories.');
    expect(names(root)).toHaveLength(50);
    expect(names(root)[0]).toBe('lib-59');
    button(root, 'Load more').click();
    await settle(fixture);
    expect(names(root)).toHaveLength(60);
    await searchList(fixture, root, 'B-5');
    expect(names(root)).toEqual(['lib-59', 'lib-58', 'lib-57', 'lib-56', 'lib-55', 'lib-54', 'lib-53', 'lib-52', 'lib-51', 'lib-50', 'lib-5']);
    await searchList(fixture, root, 'nothing');
    expect(text(root)).toContain('No name matches.');
    await expectAccessible(root);
  });

  it('R-REPO-023 a removal takes the row away and keeps the claims made by hand', async () => {
    const { root, fixture, claims } = await open([claim(), ...auto(2)]);
    button(root, /Remove\s*lib-0$/).click();
    await settle(fixture);
    button(document.querySelector('quader-confirm-dialog')!, 'Remove claim').click();
    await settle(fixture);
    expect(names(root)).toEqual(['lib-1']);
    expect(claims.claims.get(REF)!.map((c) => c.pattern)).toEqual(['@acme/*', 'lib-1']);
  });

  it('R-REPO-023 beside a claim of every virtual repository only an administrator removes one, and the page says so', async () => {
    const { root } = await open([claim({ scope: 'global' }), ...auto(1)], []);
    expect(names(root)).toEqual(['lib-0']);
    expect(root.querySelector('[data-testid="names-automatic-row"] button')).toBeNull();
    expect(root.querySelector('[data-testid="names-global-locked"]')).not.toBeNull();
  });
});
