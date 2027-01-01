import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { vi } from 'vitest';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { DEB_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, RPM_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { button, expectAccessible, openSection, renderScreen, settle, text, type } from '../../testing/screen';
import { RepositoryContent } from './content/repository-content';
import { RepositoryCreate } from './repository-create';
import { RepositoryDetail } from './repository-detail';
import { RepositorySetCreate } from './repository-set-create';

/** What each repository's index answers: a local one its units, a remote one what it stores of its upstream's. */
const HELD: Readonly<Record<string, { readonly units?: string[]; readonly upstream?: string[] }>> = {
  'web/deb-local': { units: ['stable', 'testing'] },
  'web/debian': { upstream: ['bookworm', 'stable', 'pool/flat'] },
  'web/rpm-local': { units: ['el10/x86_64'] },
  'web/rocky': { upstream: ['10/BaseOS/x86_64/os'] },
};

function setup(get: (token: never) => unknown, deb: Record<string, unknown> = {}): void {
  const fake = get(RepositoriesApi as never) as FakeRepositoriesApi;
  fake.formatsResult = [GENERIC_FORMAT, DEB_FORMAT_WITH_PATTERN, RPM_FORMAT];
  const repo = (key: string, cls: string, format: string, more: object = {}) =>
    fake.repositories.push({ key, project: 'web', class: cls, format, ...more } as never);
  repo('deb-local', 'local', 'deb');
  repo('debian', 'remote', 'deb', { deb: { mirror: { suites: ['bookworm', 'bookworm-updates'] } } });
  const effectiveMembers = [{ key: 'deb-local', chain: [] }, { key: 'debian', chain: [] }];
  repo('apt', 'virtual', 'deb', { virtual: { members: ['deb-local', 'debian'], deployTarget: null, effectiveMembers }, deb });
  repo('apt-own', 'virtual', 'deb', { virtual: { members: ['deb-local'], deployTarget: null, effectiveMembers: effectiveMembers.slice(0, 1) }, deb: {} });
  repo('rpm-local', 'local', 'rpm');
  repo('rocky', 'remote', 'rpm');
  const index: IndexStateApi = get(IndexStateApi as never) as FakeIndexStateApi;
  index.state = async (ref) => {
    const held = HELD[ref];
    if (!held) throw new ApiError(403, { code: 'forbidden', detail: 'no' }, null);
    const unit = (name: string) => ({ unit: name, storedAt: '2026-12-30T10:00:00Z' });
    return { units: (held.units ?? []).map(unit), ...(held.upstream ? { upstream: held.upstream.map(unit) } : {}) } as unknown as IndexState;
  };
}

/** The suites' schema with the pattern of the server's: a flat repository's directory is no suite of a virtual one. */
const DEB_FORMAT_WITH_PATTERN = structuredClone(DEB_FORMAT);
Object.assign((DEB_FORMAT_WITH_PATTERN.settingsSchema as { properties: { suites: object } }).properties.suites, {
  maxItems: 32,
  items: { type: 'string', pattern: '^[a-z0-9][a-z0-9._+-]{0,63}$' },
});

const lines = (root: ParentNode, id: string): string[] =>
  root.querySelector<HTMLTextAreaElement>(id)!.value.split('\n').filter((l) => l !== '');

describe('What a virtual repository serves of its remote members', () => {
  async function virtualForm(format: string) {
    const r = await renderScreen(RepositoryCreate, { inputs: { project: 'web', format }, setup });
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    r.root.querySelector<HTMLInputElement>('input[name="class"][value="virtual"]')!.click();
    await settle(r.fixture);
    const add = async (key: string) => {
      [...r.root.querySelectorAll<HTMLElement>('[data-testid="vm-available"] [role="option"]')].find((o) => text(o).startsWith(key))!.click();
      await settle(r.fixture);
      button(r.root, 'Add').click();
      await settle(r.fixture);
    };
    return { ...r, add, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
  }
  const memberOf = (fake: FakeRepositoriesApi, key: string, format: string) =>
    (fake.repositories.find((x) => x.key === key) as unknown as Record<string, unknown>)[format];

  it('R-DEB-025 R-UI-081 the form of a virtual Debian repository holds the suites of the chosen members, which the person may change', async () => {
    const r = await virtualForm('deb');
    await r.add('deb-local');
    expect(r.root.querySelector('#f-deb-suites')).toBeNull();
    await r.add('debian');
    expect(r.root.querySelector('section[aria-labelledby="g-members"] #f-deb-suites')).not.toBeNull();
    expect(lines(r.root, '#f-deb-suites')).toEqual(['stable', 'testing', 'bookworm', 'bookworm-updates']);
    expect(r.root.querySelector('[data-testid="scope-empty"]')).toBeNull();
    await expectAccessible(r.root);

    // An emptied field stays empty, says what it means, and takes the members' suites again by the button.
    await type(r.root.querySelector<HTMLTextAreaElement>('#f-deb-suites')!, '');
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="scope-empty"]')!)).toContain(
      'Without a suite here, nothing from the remote members is served. Enter at least one.',
    );
    button(r.root, 'Add the suites of the members').click();
    await settle(r.fixture);
    expect(lines(r.root, '#f-deb-suites')).toEqual(['stable', 'testing', 'bookworm', 'bookworm-updates']);
    button(r.root, 'Create repository').click();
    await settle(r.fixture);
    expect(memberOf(r.fake, 'deb-virtual', 'deb')).toEqual({ suites: ['stable', 'testing', 'bookworm', 'bookworm-updates'] });
  });

  it('R-RPM-019 the form of a virtual RPM repository holds the paths its remote members store, never a local one', async () => {
    const r = await virtualForm('rpm');
    await r.add('rpm-local');
    await r.add('rocky');
    expect(lines(r.root, '#f-rpm-paths')).toEqual(['10/BaseOS/x86_64/os']);
  });

  it('R-DEB-025 R-UI-023 the set of a Debian repository asks for the suites of the virtual one and sends them', async () => {
    const r = await renderScreen(RepositorySetCreate, { inputs: { project: 'web', format: 'deb' }, setup });
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    expect(r.root.querySelector('[data-testid="scope-empty"]')).not.toBeNull();
    await type(r.root.querySelector<HTMLTextAreaElement>('#f-deb-suites')!, 'bookworm');
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="scope-empty"]')).toBeNull();
    await expectAccessible(r.root);
    button(r.root, 'Create repository set').click();
    await settle(r.fixture);
    const body = (r.get(RepositoriesApi) as FakeRepositoriesApi).quickSetups[0]!.body as unknown as { virtual: Record<string, unknown> };
    expect(body.virtual['deb']).toEqual({ suites: ['bookworm'] });
  });

  it('R-DEB-025 R-UI-022 the settings say that no suite is named, open the field and offer the suites of the members; nothing is changed before a save', async () => {
    const r = await renderScreen(RepositoryDetail, { inputs: { project: 'web', key: 'apt' }, setup });
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="scope-unnamed"]')!)).toContain(
      'No suite is named in the settings, so nothing from the remote members is served.',
    );
    button(r.root, 'Name the suites').click();
    await settle(r.fixture);
    expect(document.activeElement?.id).toBe('f-deb-suites');
    expect(lines(r.root, '#f-deb-suites')).toEqual([]);
    button(r.root, 'Add the suites of the members').click();
    await settle(r.fixture);
    expect(lines(r.root, '#f-deb-suites')).toEqual(['stable', 'testing', 'bookworm', 'bookworm-updates']);
    await expectAccessible(r.root);
    r.root.querySelector<HTMLTextAreaElement>('#f-deb-suites')!.closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await settle(r.fixture);
    expect((r.get(RepositoriesApi) as FakeRepositoriesApi).patches.at(-1)?.patch).toEqual({
      deb: { suites: ['stable', 'testing', 'bookworm', 'bookworm-updates'] },
    });
    expect(r.root.querySelector('[data-testid="scope-unnamed"]')).toBeNull();
  });

  it('R-DEB-025 the page of a virtual repository says it with the way to the setting; one with suites or without a remote member says nothing', async () => {
    const open = async (key: string, deb: Record<string, unknown> = {}) => {
      const r = await renderScreen(RepositoryContent, { inputs: { project: 'web', key }, setup: (get) => setup(get as never, deb) });
      await settle(r.fixture);
      return r.root.querySelector('[data-testid="scope-unnamed"]');
    };
    const empty = await open('apt');
    expect(text(empty!)).toContain('No suite is named in the settings, so nothing from the remote members is served.');
    expect(empty!.querySelector('a')?.getAttribute('href')).toBe('/projects/web/repositories/apt/settings#format');
    expect(await open('apt', { suites: ['stable'] })).toBeNull();
    expect(await open('apt-own')).toBeNull();
  });

  it('R-DEB-025 the settings of a virtual repository without a remote member offer no suites', async () => {
    const r = await renderScreen(RepositoryDetail, { inputs: { project: 'web', key: 'apt-own' }, setup });
    await openSection(r.fixture, r.root, 'Debian (APT) settings');
    expect(r.root.querySelector('#f-deb-suites')).not.toBeNull();
    expect(r.root.querySelector('quader-member-scope, [data-testid="scope-unnamed"]')).toBeNull();
  });
});
