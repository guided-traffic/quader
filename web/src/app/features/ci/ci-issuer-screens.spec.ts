import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeCiApi, sampleIssuance, sampleMapping } from '../../api/testing/fakes-ci';
import { helpFor } from '../../core/help-topics';
import { Navigation, areaItems } from '../../core/navigation';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import {
  answerOf,
  buttonByText,
  expectAccessible,
  filterDrawer,
  helpSigns,
  openFilters,
  renderScreen,
  settle,
  text,
  type,
  typeInto,
  unavailableReason,
} from '../../testing/screen';
import { ClaimTester } from './claim-tester';
import { IssuancesPage } from './issuances-page';
import { IssuerCreate, IssuerDetail } from './issuer-detail';
import { IssuerList } from './issuer-list';
import { MappingList } from './mapping-list';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

describe('The CI issuer list (R-UI-035)', () => {
  it('R-UI-035 lists name, kind, URL, audiences, availability to projects, mapping count and key status, and marks the configuration source', async () => {
    const { root } = await renderScreen(IssuerList, {
      setup: (g) => {
        ci(g).issuers = ci(g).issuers.map((i) => (i.name === 'corp-gitlab' ? { ...i, availableToProjects: false } : i));
      },
    });
    const rows = [...root.querySelectorAll('tbody tr')].map((r) => text(r));
    expect(rows).toHaveLength(2);
    const [corp, gitlab] = rows as [string, string];
    expect(gitlab).toContain('gitlab-com');
    expect(gitlab).toContain('gitlab');
    expect(gitlab).toContain('https://gitlab.example.com');
    expect(gitlab).toContain('https://quader.example.comnpm:quader.example.com');
    // One audience to a line, the first on the cell's first line (Q-UI-762).
    const audiences = root.querySelectorAll('tbody tr')[1]!.querySelectorAll('td')[2]!;
    expect([...audiences.querySelectorAll(':scope > span')].map((d) => text(d))).toEqual(['https://quader.example.com', 'npm:quader.example.com']);
    expect(audiences.querySelectorAll(':scope > br').length).toBe(1);
    // R-CI-035: whether projects may use the issuer, in words.
    expect(text(root.querySelectorAll('tbody tr')[1]!.querySelectorAll('td')[3]!)).toBe('Available');
    expect(text(root.querySelectorAll('tbody tr')[0]!.querySelectorAll('td')[3]!)).toBe('Not available');
    expect(text(root.querySelectorAll('tbody tr')[1]!.querySelectorAll('td')[4]!)).toBe('1');
    expect(gitlab).toContain('2 usable');
    expect(gitlab).toContain('API');
    // The issuer of the Helm configuration says so, and its failed fetch shows with its error, as text and not as colour alone.
    expect(corp).toContain('Helm configuration');
    expect(corp).toContain('Fetch failed');
    expect(corp).toContain('The issuer answered with the error status 502.');
    expect(corp).not.toContain('status=502');
    expect(root.querySelector('a[href="/admin/ci/gitlab-com"]')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-UI-035 "New issuer" is offered to the holder of ci:write only, the auditor reads', async () => {
    const admin = await renderScreen(IssuerList);
    expect(admin.root.querySelector('a[href="/admin/ci/new"]')).toBeTruthy();
    const auditor = await renderScreen(IssuerList, { capabilities: ['ci:read'] });
    expect(auditor.root.querySelector('a[href="/admin/ci/new"]')).toBeNull();
    expect(text(auditor.root)).toContain('Read only: changing this needs the permission ci:write');
  });

  it('R-UI-035 the navigation lists CI identity for ci:read and the help opens the CI page', async () => {
    await renderScreen(IssuerList, { capabilities: ['ci:read', 'identities:read'] });
    const identity = TestBed.inject(Navigation)
      .areas()
      .flatMap((a) => areaItems(a))
      .map((i) => i.route);
    expect(identity).toContain('/admin/ci');
    TestBed.inject(SessionStore);
    expect(helpFor('/admin/ci')).toBe('/docs/administer/ci-systems');
    expect(helpFor('/admin/ci/gitlab-com/mappings/x')).toBe('/docs/administer/ci-systems');
    // The tab Provider connections opens the provider connections' own page, the view's other tabs the CI systems'.
    expect(helpFor('/admin/ci?tab=providers')).toBe('/docs/administer/ci-provider-connections');
    expect(helpFor('/admin/ci?tab=issuers')).toBe('/docs/administer/ci-systems');
    expect(helpFor('/user-settings/connected-accounts')).toBe('/docs/administer/ci-provider-connections');
    expect(helpFor('/projects/web/ci')).toBe('/docs/use/ci-pipelines');
    expect(helpFor('/projects/web/ci/mappings/new?issuer=a')).toBe('/docs/use/ci-pipelines');
    expect(helpFor('/projects/web/settings')).toBe('/docs/administer/projects');
  });
});

describe('The rows of the mappings (R-UI-163)', () => {
  it('R-UI-163 a writer finds Edit, Test and Delete in the menu Actions for the mapping, and its name opens it', async () => {
    const { root, fixture, get } = await renderScreen(MappingList, { inputs: { issuer: 'gitlab-com' } });
    const row = [...root.querySelectorAll('tbody tr')].find((r) => text(r).includes('team-a-release'))!;
    expect(row.querySelector('th a')!.getAttribute('href')).toBe('/admin/ci/gitlab-com/mappings/team-a-release');
    expect(row.querySelector('td.actions .btn:not(.btn-icon)')).toBeNull();
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for team-a-release"]')!.click();
    await settle(fixture);
    const items = [...overlay().querySelectorAll('.menu-item')];
    expect(items.map((i) => text(i))).toEqual(['Edit', 'Test', 'Delete']);
    expect(items[0]!.getAttribute('href')).toBe('/admin/ci/gitlab-com/mappings/team-a-release');
    expect(items[1]!.getAttribute('href')).toBe('/admin/ci/gitlab-com/test?mapping=team-a-release');
    await answerOf(fixture, () => (items[2] as HTMLButtonElement).click());
    expect(text(document.querySelector('[role="dialog"]')!)).toContain('Delete mapping team-a-release?');
    expect(ci(get).calls.some((c) => c.startsWith('deleteMapping'))).toBe(false);
    await expectAccessible(root);
  });

  it('R-UI-163 a reader\'s one action is the word Test, named for the mapping; the name opens the mapping', async () => {
    const { root } = await renderScreen(MappingList, { inputs: { issuer: 'gitlab-com' }, capabilities: ['ci:read'] });
    const row = [...root.querySelectorAll('tbody tr')].find((r) => text(r).includes('team-a-release'))!;
    expect(row.querySelector('button[aria-label^="Actions for"]')).toBeNull();
    const words = [...row.querySelectorAll<HTMLAnchorElement>('td.actions .btn')];
    expect(words.map((w) => text(w))).toEqual(['Test team-a-release']);
    expect(words[0]!.classList).toContain('btn-tertiary');
    expect(words[0]!.getAttribute('href')).toBe('/admin/ci/gitlab-com/test?mapping=team-a-release');
    expect(text(row)).not.toContain('View');
    await expectAccessible(root);
  });
});

describe('The project rows of an issuer\'s mappings (R-UI-035, R-CI-019, R-CI-035)', () => {
  it('R-UI-035 a project\'s row opens, tests and deletes through the project\'s routes, and a suspended one says so', async () => {
    const { root, fixture, get } = await renderScreen(MappingList, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        ci(g).mappings = [
          sampleMapping({ name: 'release' }),
          sampleMapping({ name: 'release', tier: 'project:web', project: 'web', priority: 10, suspended: true }),
        ];
      },
    });
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(2);
    // The same name in the system tier and in the project's: each row opens its own mapping.
    expect(rows[0]!.querySelector('th a')!.getAttribute('href')).toBe('/admin/ci/gitlab-com/mappings/release');
    expect(rows[1]!.querySelector('th a')!.getAttribute('href')).toBe('/projects/web/ci/mappings/release?issuer=gitlab-com');
    expect(text(rows[0]!)).not.toContain('Suspended');
    expect(text(rows[1]!.querySelector('th')!)).toContain('Suspended');
    expect(helpSigns(rows[1]!).map(([name]) => name)).toContain('About Suspended');
    rows[1]!.querySelector<HTMLButtonElement>('button[aria-label="Actions for release"]')!.click();
    await settle(fixture);
    const items = [...overlay().querySelectorAll('.menu-item')];
    expect(items[0]!.getAttribute('href')).toBe('/projects/web/ci/mappings/release?issuer=gitlab-com');
    expect(items[1]!.getAttribute('href')).toBe('/projects/web/ci/test?issuer=gitlab-com&mapping=release');
    await answerOf(fixture, () => (items[2] as HTMLButtonElement).click());
    const dialog = document.querySelector('[role="dialog"]')!;
    await answerOf(fixture, () => type(dialog.querySelector('input')!, 'release'));
    await answerOf(fixture, () => buttonByText(dialog, 'Delete mapping').click());
    expect(ci(get).calls).toContain('deleteMapping web gitlab-com/release');
    expect(ci(get).mappings.map((m) => m.tier)).toEqual(['system']);
    await expectAccessible(root);
  });
});

describe('A CI issuer (R-UI-035, R-CI-001, R-CI-002)', () => {
  it('R-UI-035 opens on the mappings and offers settings, keys, mappings, delegations and issuances as tabs, "Test with claims" once beside the mappings', async () => {
    const { root } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com' } });
    const labels = [...root.querySelectorAll('[role="tab"]')].map((t) => text(t));
    expect(labels).toEqual(['Settings', 'Keys', 'Mappings', 'Delegations', 'Issuances']);
    expect(text(root)).toContain('team-a-release');
    expect(text(root)).toContain('namespace_id in [4711] and ref_protected = true');
    expect(text(root)).toContain('Policy ci-read-internal');
    expect(text(root)).toContain('30 minutes');
    const testLinks = [...root.querySelectorAll('a')].filter((a) => text(a) === 'Test with claims');
    expect(testLinks).toHaveLength(1);
    expect(testLinks[0]!.closest('quader-ci-mapping-list')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-CI-001 R-UI-270 an issuer of the Helm configuration is read-only under its mark, and Delete says why it cannot act', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'corp-gitlab', tab: 'settings' } });
    await settle(fixture);
    // The mark and its help, no paragraph (Q-UI-1629's pattern).
    expect(text(root.querySelector('[data-testid="ci-issuer-declared"]')!)).toContain('Helm configuration');
    expect(text(root)).not.toContain('its settings are changed there');
    expect(helpSigns(root)).toContainEqual([
      'About Helm configuration',
      'Its settings are set in config.ci.issuers of the Helm configuration and changed there. Its mappings are managed here.',
    ]);
    expect(root.querySelector('form')).toBeNull();
    expect(root.querySelector<HTMLInputElement>('input[name="ro-issuer"]')!.readOnly).toBe(true);
    // Not deletable while it is still declared: the button stands, unavailable, its reason its tooltip.
    const remove = buttonByText(root, 'Delete issuer');
    expect(unavailableReason(remove)).toBe(
      'Declared in config.ci.issuers of the Helm configuration: remove it there first, then delete it here.',
    );
    remove.click();
    await settle(fixture);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(ci(get).calls.some((c) => c.startsWith('deleteIssuer'))).toBe(false);
    await expectAccessible(root);
  });

  it('R-CI-001 an issuer that left the Helm configuration says it is disabled and can be deleted', async () => {
    const { root, fixture } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'corp-gitlab', tab: 'settings' },
      setup: (get) => {
        const api = ci(get);
        api.issuers = api.issuers.map((i) => (i.name === 'corp-gitlab' ? { ...i, removedFromConfiguration: true, enabled: false } : i));
      },
    });
    await settle(fixture);
    expect(text(root)).toContain('The issuer is no longer in the Helm configuration.');
    expect(unavailableReason(buttonByText(root, 'Delete issuer'))).toBeNull();
  });

  it('R-UI-035 the settings of an API issuer are edited and saved with the loaded ETag', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'settings' } });
    await settle(fixture);
    expect(root.querySelector('form')).toBeTruthy();
    typeInto(root, 'Description', 'Changed');
    await answerOf(fixture, () => buttonByText(root, 'Save changes').click());
    expect(ci(get).calls).toContain('replaceIssuer gitlab-com');
    expect(ci(get).ifMatch).toEqual(['"1"']);
    expect(text(root)).not.toContain('Changed by someone else');
  });

  it('R-CI-035 the availability to projects is a main setting with its help, and its save is sent', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'settings' } });
    await settle(fixture);
    const box = [...root.querySelectorAll('quader-checkbox')].find((c) => text(c).startsWith('Available to projects'))!;
    expect(box.closest('quader-disclosure')).toBeNull();
    expect(helpSigns(root).map(([name]) => name)).toContain('About Available to projects');
    const input = box.querySelector('input') as HTMLInputElement;
    expect(input.checked).toBe(true);
    input.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save changes').click());
    expect(ci(get).calls).toContain('replaceIssuer gitlab-com');
    expect(ci(get).issuers.find((i) => i.name === 'gitlab-com')!.availableToProjects).toBe(false);
  });

  it('R-CI-002 R-UI-042 "Overwrite" keeps the audience removed and the single-use switch set by another administrator', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'settings' } });
    await settle(fixture);
    ci(get).issuers = ci(get).issuers.map((i) =>
      i.name === 'gitlab-com' ? { ...i, version: 2, allowedAudiences: ['https://quader.example.com'], singleUseSubjectTokens: true } : i,
    );
    typeInto(root, 'Description', 'mine');
    await answerOf(fixture, () => buttonByText(root, 'Save changes').click());
    expect(document.querySelector('quader-conflict-dialog')).toBeTruthy();
    await answerOf(fixture, () => (buttonByText(document.body, 'Overwrite') as HTMLButtonElement).click());
    const stored = ci(get).issuers.find((i) => i.name === 'gitlab-com')!;
    expect(stored.description).toBe('mine');
    expect(stored.allowedAudiences).toEqual(['https://quader.example.com']);
    expect(stored.singleUseSubjectTokens).toBe(true);
    expect(ci(get).ifMatch).toEqual(['"1"', '"2"']);
  });

  it('R-UI-042 a save that needs a recent sign-in keeps the entries of the issuer form, and the form opened again shows them', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'settings' } });
    await settle(fixture);
    typeInto(root, 'Description', 'drafted');
    ci(get).failure = new ApiError(401, { code: 'reauthentication_required' }, 'r');
    await answerOf(fixture, () => buttonByText(root, 'Save changes').click());
    fixture.destroy();
    const again = TestBed.createComponent(IssuerDetail);
    again.componentRef.setInput('issuer', 'gitlab-com');
    await answerOf(again, () => again.componentRef.setInput('tab', 'settings'));
    const root2 = again.nativeElement as HTMLElement;
    expect(root2.querySelector<HTMLInputElement>('input[name="description"]')!.value).toBe('drafted');
    expect(TestBed.inject(Notifier).notices().map((n) => n.text)).toContain('Your entries were restored. Save the issuer again.');
  });

  it('R-UI-035 the keys tab shows the key status and "Refresh keys" fetches again', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'corp-gitlab', tab: 'keys' },
    });
    await settle(fixture);
    expect(text(root)).toContain('The issuer answered with the error status 502.');
    // The facts of the line stand without a click (Q-UI-1227).
    const facts = root.querySelector('[data-testid="key-error-facts"]')!;
    expect(text(facts)).toContain('http_status');
    expect(text(facts)).toContain('502 Bad Gateway');
    expect(text(facts)).toContain('git.corp.example.com');
    expect(text(facts)).toContain('http_status status=502 host=git.corp.example.com');
    expect(text(root)).toContain('Ignored');
    expect(text(root)).toContain('key_too_small');
    await answerOf(fixture, () => buttonByText(root, 'Refresh keys').click());
    expect(ci(get).calls).toContain('refreshKeys corp-gitlab');
    expect(text(root)).toContain('In use');
    expect(text(root)).not.toContain('HTTP 502 from git.corp.example.com');
  });

  it('R-CI-003 a refresh that cannot reach the issuer says so', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'keys' } });
    await settle(fixture);
    ci(get).discoveryFailures['https://gitlab.example.com'] = 'x';
    await answerOf(fixture, () => buttonByText(root, 'Refresh keys').click());
    expect(text(root)).toContain('did not answer correctly');
  });

  it('R-CI-002 deleting an issuer with mappings names them and cascades after the name is typed', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'settings' } });
    await settle(fixture);
    buttonByText(root, 'Delete issuer').click();
    await settle(fixture);
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Its mapping and its principal are deleted with it.');
    type(ask.querySelector('input') as HTMLInputElement, 'gitlab-com');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(ask, 'Delete issuer').click());
    expect(ci(get).calls).toContain('deleteIssuer gitlab-com cascade');
  });

  it('R-CI-002 a missing issuer shows its state', async () => {
    const missing = await renderScreen(IssuerDetail, { inputs: { issuer: 'nope' } });
    expect(text(missing.root)).toContain('does not exist');
  });
});

describe('Creating a CI issuer (R-UI-035, R-CI-002)', () => {
  it('R-CI-002 a discovery that fails shows the reason of the 422 code next to the URL and nothing is stored', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate, {
      setup: (g) => (ci(g).discoveryFailures['https://gitlab.broken.example.com'] = 'discovery_unreachable'),
    });
    typeInto(root, 'Name', 'broken');
    typeInto(root, 'Issuer URL', 'https://gitlab.broken.example.com');
    await answerOf(fixture, () => buttonByText(root, 'Create issuer').click());
    expect(text(root)).toContain("discovery document or key set could not be fetched");
    expect(ci(get).issuers.some((i) => i.name === 'broken')).toBe(false);
    await expectAccessible(root);
  });

  it('R-CI-002 the other validation codes have their own sentence', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate);
    for (const [code, sentence] of [
      ['issuer_mismatch', 'names a different issuer'],
      ['no_usable_keys', 'publishes no signing key'],
      ['algorithms_not_offered', 'does not offer any of the allowed signing algorithms'],
    ] as const) {
      ci(get).failure = new ApiError(422, { code }, 'r');
      typeInto(root, 'Name', 'x1');
      typeInto(root, 'Issuer URL', 'https://gitlab.example.org');
      await answerOf(fixture, () => buttonByText(root, 'Create issuer').click());
      expect(text(root), code).toContain(sentence);
    }
  });

  it('R-CI-001 the name and the URL are checked before the request, and a created issuer opens its keys', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    typeInto(root, 'Name', 'Bad Name');
    typeInto(root, 'Issuer URL', 'http://insecure');
    buttonByText(root, 'Create issuer').click();
    await settle(fixture);
    expect(text(root)).toContain('Use two to 64 characters');
    expect(text(root)).toContain('must be an https URL');
    expect(ci(get).calls).toEqual([]);
    typeInto(root, 'Name', 'new-gitlab');
    typeInto(root, 'Issuer URL', 'https://gitlab.new.example.com');
    await answerOf(fixture, () => buttonByText(root, 'Create issuer').click());
    expect(ci(get).calls).toEqual(['createIssuer new-gitlab']);
    expect(navigate).toHaveBeenCalledWith(['/admin/ci', 'new-gitlab'], { queryParams: { tab: 'keys' } });
  });

  it('R-CI-002 a name or URL that exists is refused with the existing-object message', async () => {
    const { root, fixture } = await renderScreen(IssuerCreate);
    typeInto(root, 'Name', 'gitlab-com');
    typeInto(root, 'Issuer URL', 'https://other.example.com');
    await answerOf(fixture, () => buttonByText(root, 'Create issuer').click());
    expect(text(root)).toContain('already exists');
  });
});

describe('The issued CI tokens (R-UI-035, R-CI-020)', () => {
  const second = sampleIssuance({
    tokenId: '22222222-2222-4222-8222-222222222222',
    jobId: '555',
    runId: '900',
    repositoryId: '7',
    repositoryPath: 'team-b/other',
    mappingNames: ['team-b-read'],
  });

  it('R-CI-020 lists the records and filters by the fields of the API', async () => {
    const { root, fixture, get } = await renderScreen(IssuancesPage, { setup: (g) => (ci(g).issuances = [sampleIssuance(), second]) });
    expect([...root.querySelectorAll('tbody tr')]).toHaveLength(2);
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Job ID', '555');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(1);
    expect(text(rows[0]!)).toContain('team-b/other');
    expect(ci(get).issuances).toHaveLength(2);
  });

  it('R-CI-020 a record whose token went with its mapping reads as removed, not as expired', async () => {
    const { root } = await renderScreen(IssuancesPage, {
      setup: (g) => (ci(g).issuances = [sampleIssuance({ active: false, state: 'removed' })]),
    });
    const row = root.querySelector('tbody tr') as HTMLElement;
    expect(text(row)).toContain('Removed');
    expect(text(row)).not.toContain('Expired');
  });

  it('R-CI-020 the detail shows the claims snapshot, the grants, the scope and the usage summary', async () => {
    const { root, fixture } = await renderScreen(IssuancesPage);
    await answerOf(fixture, () => buttonByText(root, 'Details').click());
    const dialog = overlay().querySelector('quader-ci-issuance-detail') as HTMLElement;
    expect(text(dialog)).toContain('team-a/app');
    expect(text(dialog)).toContain('read deploy:npm-internal');
    expect(text(dialog)).toContain('"project_path": "team-a/app"');
    expect(text(dialog)).toContain('"repositories"');
    expect(text(dialog)).toMatch(/12 audited requests, the last .+Allowed reads are counted only while authz\.audit\.reads is all\./);
    expect(text(dialog)).toContain('@team-a/ui@1.0.0');
    await expectAccessible(dialog);
  });

  it('R-CI-020 the detail names the groups of the bundle, and a group deleted since as deleted, never by its ID', async () => {
    const [kept, gone] = ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20', '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a21'];
    const record = sampleIssuance({
      grants: { version: 3, contributions: [{ ref: 'ci:gitlab/release', tier: 'system', groups: [kept, gone], grantVersion: 1 }] },
      groups: [
        { id: kept, name: 'release-managers', fromClaim: false },
        { id: gone, name: null, fromClaim: false },
      ],
    });
    const { root, fixture } = await renderScreen(IssuancesPage, { setup: (g) => (ci(g).issuances = [record]) });
    await answerOf(fixture, () => buttonByText(root, 'Details').click());
    const grants = text(overlay().querySelector('quader-ci-issuance-detail pre')!);
    expect(grants).toContain('"release-managers"');
    expect(grants).toContain('"deleted group"');
    expect(grants).not.toContain(kept);
    expect(grants).not.toContain(gone);
  });

  it('R-CI-020 the bulk revoke needs an issuer and a narrowing filter, and the confirmation states how many tokens it revokes', async () => {
    const { root, fixture, get } = await renderScreen(IssuancesPage, {
      setup: (g) => (ci(g).issuances = [sampleIssuance(), sampleIssuance({ tokenId: '33333333-3333-4333-8333-333333333333' }), sampleIssuance({ tokenId: '44444444-4444-4444-8444-444444444444', active: false })]),
    });
    expect((buttonByText(root, 'Revoke matching tokens') as HTMLButtonElement).disabled).toBe(true);
    expect(text(root)).toContain('filter by one issuer');
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Issuer', 'gitlab-com');
    typeInto(filterDrawer()!, 'Job ID', '98765');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    const revoke = buttonByText(root, 'Revoke matching tokens') as HTMLButtonElement;
    expect(revoke.disabled).toBe(false);
    await answerOf(fixture, () => revoke.click());
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    // Three records match, two of them are active: the number is the one the request revokes.
    expect(text(ask)).toContain('Revoke 2 tokens?');
    expect(text(ask)).toContain('The 2 active tokens that match');
    await answerOf(fixture, () => buttonByText(ask, 'Revoke 2 tokens').click());
    expect(ci(get).calls).toContain('revoke {"issuer":"gitlab-com","jobId":"98765"}');
    expect(ci(get).issuances.filter((i) => i.active)).toHaveLength(0);
  });

  it('R-CI-020 the confirmation of one matching token speaks of one token', async () => {
    const { root, fixture, get } = await renderScreen(IssuancesPage, { setup: (g) => (ci(g).issuances = [sampleIssuance()]) });
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Issuer', 'gitlab-com');
    typeInto(filterDrawer()!, 'Job ID', '98765');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    await answerOf(fixture, () => buttonByText(root, 'Revoke matching tokens').click());
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Revoke 1 token?');
    expect(text(ask)).toContain('The active token that matches the applied filters stops working');
    expect(text(ask)).not.toContain('tokens');
    await answerOf(fixture, () => buttonByText(ask, 'Revoke 1 token').click());
    expect(ci(get).issuances.filter((i) => i.active)).toHaveLength(0);
  });

  it('R-CI-020 a filter the revoke does not understand (repository path, issued from or until, state) disables the bulk revoke and says why', async () => {
    const { root, fixture } = await renderScreen(IssuancesPage, {});
    for (const [label, value] of [['Repository path', 'team-a/app'], ['Issued from', '2026-11-02'], ['Issued until', '2026-11-03']] as const) {
      await openFilters(fixture, root);
      typeInto(filterDrawer()!, 'Issuer', 'gitlab-com');
      typeInto(filterDrawer()!, 'Job ID', '98765');
      typeInto(filterDrawer()!, label, value);
      await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
      expect((buttonByText(root, 'Revoke matching tokens') as HTMLButtonElement).disabled, label).toBe(true);
      expect(text(root.querySelector('#ci-revoke-note')!), label).toContain(label);
      await openFilters(fixture, root);
      typeInto(filterDrawer()!, label, '');
    }
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Issuer', 'gitlab-com');
    typeInto(filterDrawer()!, 'Job ID', '98765');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    expect((buttonByText(root, 'Revoke matching tokens') as HTMLButtonElement).disabled).toBe(false);
  });

  it('R-CI-020 the day filters are the bounds of the local day the table shows, the end exclusive', async () => {
    const { root, fixture, get } = await renderScreen(IssuancesPage, {});
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Issued from', '2026-11-02');
    typeInto(filterDrawer()!, 'Issued until', '2026-11-03');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    const last = ci(get).listFilters.at(-1)!;
    expect(last.from).toBe(new Date(2026, 10, 2).toISOString());
    expect(last.to).toBe(new Date(2026, 10, 4).toISOString());
  });

  it('R-CI-020 without a matching active token nothing is asked and nothing is revoked', async () => {
    const { root, fixture, get } = await renderScreen(IssuancesPage, { setup: (g) => (ci(g).issuances = [sampleIssuance({ active: false })]) });
    await openFilters(fixture, root);
    typeInto(filterDrawer()!, 'Issuer', 'gitlab-com');
    typeInto(filterDrawer()!, 'Job ID', '98765');
    await answerOf(fixture, () => filterDrawer()!.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    await answerOf(fixture, () => buttonByText(root, 'Revoke matching tokens').click());
    expect(overlay()?.querySelector('quader-confirm-dialog') ?? null).toBeNull();
    expect(ci(get).calls.filter((c) => c.startsWith('revoke'))).toEqual([]);
  });

  it('R-CI-020 a caller without tokens:revoke sees the list and no revoke control', async () => {
    const { root } = await renderScreen(IssuancesPage, { capabilities: ['ci:read', 'tokens:read'] });
    expect(root.textContent).not.toContain('Revoke matching tokens');
  });

});

describe('The claim tester route is reachable from the issuer (R-UI-036)', () => {
  it('R-UI-036 a standalone tester for an issuer renders its heading and no result', async () => {
    const { root } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    expect(text(root)).toContain('Claim tester');
    expect(root.querySelector('#ci-t-result')).toBeNull();
  });
});

describe('The CI system of a new issuer (R-UI-035, R-CI-031)', () => {
  it('R-UI-035 the CI system and its host fill the URL, the defaults stand in the fields and the title names the system', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate);
    expect(text(root.querySelector('h1')!)).toBe('New GitLab issuer');
    expect(root.querySelector<HTMLInputElement>('input[name="issuer"]')!.value).toBe('https://gitlab.com');
    buttonByText(root, 'GitHub Actions').click();
    await settle(fixture);
    expect(text(root.querySelector('h1')!)).toBe('New GitHub issuer');
    expect(root.querySelector<HTMLInputElement>('input[name="issuer"]')!.value).toBe('https://token.actions.githubusercontent.com');
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="pinClaims"]')!.value).toBe('repository_id\nrepository_owner_id\nenterprise_id');
    buttonByText(root, 'Enterprise Server').click();
    await settle(fixture);
    typeInto(root, 'Host name', 'github.example.com');
    await settle(fixture);
    expect(root.querySelector<HTMLInputElement>('input[name="issuer"]')!.value).toBe('https://github.example.com/_services/token');
    buttonByText(root, 'Bitbucket Pipelines').click();
    await settle(fixture);
    typeInto(root, 'Workspace', 'acme');
    await settle(fixture);
    expect(root.querySelector<HTMLInputElement>('input[name="issuer"]')!.value).toBe('https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc');
    typeInto(root, 'Name', 'bitbucket-acme');
    await answerOf(fixture, () => buttonByText(root, 'Test connection').click());
    expect(ci(get).calls).toEqual(['testIssuer https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc']);
    await expectAccessible(root);
  });

  it('R-CI-002 R-UI-288 Test connection shows the stages up to the keys, and a document of another issuer fails Discovery with both values', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate);
    const result = (): Element => root.querySelector('[data-testid="ci-test-result"]')!;
    await answerOf(fixture, () => buttonByText(root, 'Test connection').click());
    expect(text(result())).toContain('The connection works: 6 stages passed');
    expect([...result().querySelectorAll('li.stage')].map((li) => li.getAttribute('data-stage'))).toEqual([
      'address',
      'dns',
      'tcp',
      'tls',
      'discovery',
      'keys',
    ]);
    expect(text(result().querySelector('[data-stage="keys"]')!)).toContain('Usable keys');
    ci(get).testFailures['https://gitlab.com'] = 'issuer_mismatch';
    await answerOf(fixture, () => buttonByText(root, 'Test connection').click());
    expect(text(result())).toContain('Failed at stage 5 of 6: Discovery');
    const discovery = text(result().querySelector('[data-stage="discovery"]')!);
    expect(discovery).toContain('The discovery document names another issuer than the one entered');
    expect(discovery).toContain('Issuer it names');
    expect(discovery).toContain('Issuer entered');
    expect(result().querySelector('[data-stage="keys"]')!.classList).toContain('state-not_reached');
    await expectAccessible(root);
  });

  it('R-CI-034 another CI system takes a recipe, which fills the claims of its roles', async () => {
    const { root, fixture } = await renderScreen(IssuerCreate);
    buttonByText(root, 'Other CI system').click();
    await settle(fixture);
    expect(text(root.querySelector('h1')!)).toBe('New issuer of another CI system');
    const recipe = root.querySelector<HTMLSelectElement>('select[name="recipe"]')!;
    recipe.value = 'kubernetes';
    recipe.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="repositoryClaim"]')!.value).toBe('kubernetes.io\nserviceaccount\nuid');
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="protectionClaim"]')!.value).toBe('');
  });

  it('R-CI-034 the Entra recipe has no default audience: the field is empty, required and says what goes in it', async () => {
    const { root, fixture } = await renderScreen(IssuerCreate);
    const field = () => root.querySelector<HTMLTextAreaElement>('textarea[name="audiences"]')!;
    const hint = () => text(field().closest('.field')!.querySelector('.hint')!);
    buttonByText(root, 'Other CI system').click();
    await settle(fixture);
    const recipe = root.querySelector<HTMLSelectElement>('select[name="recipe"]')!;
    recipe.value = 'entra';
    recipe.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(field().value).toBe('');
    expect(field().required).toBe(true);
    expect(hint()).toContain("the client ID of Quader's app registration");
    // Back to a system whose tokens name this server, the field holds the default again.
    buttonByText(root, 'GitLab').click();
    await settle(fixture);
    expect(field().value).toBe('https://quader.example.net\nnpm:quader.example.net');
  });

  it('R-UI-035 R-CI-002 a new issuer\'s audiences start with the two the server would fill in, editable, and an entry of the administrator stands', async () => {
    const { root, fixture, get } = await renderScreen(IssuerCreate);
    const field = () => root.querySelector<HTMLTextAreaElement>('textarea[name="audiences"]')!;
    // A default is a value in the field (CLAUDE.md): this server's base URL and npm:<host>, as the server's default (Q-UI-2138).
    expect(field().value).toBe('https://quader.example.net\nnpm:quader.example.net');
    expect(text(field().closest('.field')!.querySelector('.hint')!)).toBe('One per line.');
    typeInto(root, 'Name', 'new-gitlab');
    typeInto(root, 'Issuer URL', 'https://gitlab.new.example.com');
    typeInto(root, 'Accepted audiences', 'https://quader.example.net');
    buttonByText(root, 'GitHub').click();
    await settle(fixture);
    expect(field().value).toBe('https://quader.example.net');
    typeInto(root, 'Name', 'new-github');
    await answerOf(fixture, () => buttonByText(root, 'Create issuer').click());
    expect(ci(get).issuers.find((i) => i.name === 'new-github')?.allowedAudiences).toEqual(['https://quader.example.net']);
  });

  it('R-UI-035 without a base URL the audiences start empty and the hint says to name them', async () => {
    const { root } = await renderScreen(IssuerCreate, { setup: (g) => ((g(RepositoriesApi) as FakeRepositoriesApi).baseUrlResult = null) });
    const field = root.querySelector<HTMLTextAreaElement>('textarea[name="audiences"]')!;
    expect(field.value).toBe('');
    expect(text(field.closest('.field')!.querySelector('.hint')!)).toBe('One per line. This server has no base URL, so name the audiences.');
  });

  it('R-UI-035 R-UI-216 a failed read of the server\'s address stands at the audiences with Retry, which fills them; an entry of the administrator stands', async () => {
    const down = (g: Get): FakeRepositoriesApi => Object.assign(g(RepositoriesApi) as FakeRepositoriesApi, { formatsError: new ApiError(502, null, null) });
    const audiences = (root: HTMLElement) => root.querySelector<HTMLTextAreaElement>('textarea[name="audiences"]')!;
    for (const [typed, after] of [
      ['', 'https://quader.example.net\nnpm:quader.example.net'],
      ['corp', 'corp'],
    ] as const) {
      const { root, fixture, get } = await renderScreen(IssuerCreate, { setup: down });
      const notice = () => root.querySelector<HTMLElement>('[data-testid="ci-address-failure"]');
      expect(text(notice()!)).toContain("This server's address could not be read, so the audiences are not filled in.");
      expect(audiences(root).value).toBe('');
      if (typed) typeInto(root, 'Accepted audiences', typed);
      Object.assign(get(RepositoriesApi), { formatsError: null });
      await answerOf(fixture, () => buttonByText(notice()!, 'Retry').click());
      expect(notice()).toBeNull();
      expect(audiences(root).value).toBe(after);
    }
  });

  it('R-UI-035 the audiences of a stored issuer are its own, never the default', async () => {
    const { root } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'gitlab-com', tab: 'settings' },
      setup: (g) => (ci(g).issuers = ci(g).issuers.map((i) => (i.name === 'gitlab-com' ? { ...i, allowedAudiences: ['corp'] } : i))),
    });
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="audiences"]')!.value).toBe('corp');
  });

  it('R-CI-032 a mapping that writes where the CI system confirms no protection carries its note in the list', async () => {
    const { root } = await renderScreen(MappingList, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => (ci(g).mappings[0] = { ...ci(g).mappings[0]!, unconfirmedProtection: 'branch' }),
    });
    expect(text(root.querySelector('[data-testid="ci-unconfirmed-note"]')!)).toContain(
      'The CI system does not confirm that this branch is protected: everyone who can push to it can publish.',
    );
  });
});
