import { PolicyApi } from '../../api/authz-api';
import { FakePolicyApi, samplePolicy } from '../../api/testing/access-fakes';
import { buttonByText, chipTexts, choosePrincipal, openFilters, renderScreen, settle, text } from '../../testing/screen';
import type { PolicyFilters } from '../../api/authz-api';
import { PolicyList } from './policy-list';

describe('Policy list table and filter panel (R-UI-027, R-UI-020)', () => {
  it('R-UI-027 the name header sorts through the API', async () => {
    const { fixture, root } = await renderScreen(PolicyList, {
      setup: (get) => {
        (get(PolicyApi) as FakePolicyApi).policies = [samplePolicy({ name: 'alpha' }), samplePolicy({ name: 'omega' })];
      },
    });
    expect(text(root.querySelector('tbody tr')!)).toContain('alpha');
    root.querySelector<HTMLButtonElement>('th button.th-sort')!.click();
    await settle(fixture);
    expect(text(root.querySelector('tbody tr')!)).toContain('omega');
    expect(root.querySelector('th[aria-sort]')!.getAttribute('aria-sort')).toBe('descending');
  });

  it('R-UI-171 R-UI-027 a policy\'s repositories and actions are lists of identifiers: the first three repositories, then the rest counted', async () => {
    const base = samplePolicy();
    const { root } = await renderScreen(PolicyList, {
      setup: (get) => {
        (get(PolicyApi) as FakePolicyApi).policies = [
          samplePolicy({ resources: { ...base.resources, repositories: ['web/generic-local', 'assets', 'npm-*', 'docs', 'charts'] } }),
        ];
      },
    });
    const [repos, actions] = [...root.querySelectorAll('tbody tr td.wrap')];
    const items = (cell: Element) => [...cell.querySelectorAll('quader-id-list .id-item')].map((i) => i.textContent);
    expect(items(repos!)).toEqual(['web/generic-local,', 'assets,', 'npm-*']);
    expect(text(repos!)).toBe('web/generic-local, assets, npm-* and 2 more');
    expect(items(actions!)).toEqual(['read,', 'annotate,', 'deploy']);
  });

  it('R-UI-027 two projects\' policies of one name are two rows', async () => {
    const { root } = await renderScreen(PolicyList, {
      setup: (get) => {
        (get(PolicyApi) as FakePolicyApi).policies = [
          samplePolicy({ name: 'readers', project: 'web' }),
          samplePolicy({ name: 'readers', project: 'data' }),
        ];
      },
    });
    const links = [...root.querySelectorAll<HTMLAnchorElement>('tbody th a')].map((a) => a.getAttribute('href'));
    expect(links.sort()).toEqual(['/projects/data/policies/readers', '/projects/web/policies/readers']);
  });

  it('R-UI-027 a policy whose repositories are gone says that it grants nothing and why, and its empty cell is a value', async () => {
    const base = samplePolicy();
    const { root } = await renderScreen(PolicyList, {
      setup: (get) => {
        (get(PolicyApi) as FakePolicyApi).policies = [samplePolicy({ inert: true, resources: { ...base.resources, repositories: [] } })];
      },
    });
    const mark = root.querySelector('tbody th .badge.warn')!;
    expect(text(mark)).toContain('Grants nothing');
    expect(mark.getAttribute('tabindex')).toBe('0');
    const why = document.getElementById(mark.getAttribute('aria-describedby') ?? '');
    expect(why?.textContent).toContain('The repositories this policy named were deleted.');
    expect(root.querySelector('tbody td.wrap quader-no-value')).not.toBeNull();
  });

  it('R-UI-027 R-UI-100 a link with a principal shows the filter as a chip beside Filters, counted on the button', async () => {
    const { root } = await renderScreen(PolicyList, { inputs: { principal: 'user:alice' } });
    expect(chipTexts(root)).toEqual(['Principal: alice']);
    expect(root.querySelector('button.filter-toggle .filter-count')?.textContent).toBe('1');
  });

  it('R-UI-150 R-UI-152 the principal filter is chosen from the search and sent as the reference', async () => {
    const { fixture, root, get } = await renderScreen(PolicyList);
    const api = get(PolicyApi) as FakePolicyApi;
    const seen: (string | undefined)[] = [];
    const list = api.list.bind(api);
    api.list = (filters: PolicyFilters) => {
      seen.push(filters.principal);
      return list(filters);
    };
    const drawer = await openFilters(fixture, root);
    await choosePrincipal(fixture, drawer, 'Principal', 'sam', '@sam');
    buttonByText(drawer, 'Apply filters').click();
    await settle(fixture);
    expect(seen.at(-1)).toBe('user:sam');
    expect(chipTexts(root)).toEqual(['Principal: sam']);
  });
});
