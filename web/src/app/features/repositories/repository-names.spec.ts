import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { of } from 'rxjs';
import { ApiError } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi, Repository } from '../../api/repositories-api';
import { CiApi } from '../../api/ci-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeClaimsApi, claim, reservationOwner } from '../../api/testing/fakes-claims';
import { FakeCiApi, sampleMapping } from '../../api/testing/fakes-ci';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { ClaimsApi } from '../../api/claims-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import {
  button,
  choosePrincipal,
  expectAccessible,
  openSection,
  renderScreen,
  saveButton,
  sectionHeadings,
  settle,
  text,
} from '../../testing/screen';
import { inputOf, newRow, rowFieldOf, rowsOf, sameClaims } from './names-model';
import { RepositoryDetail } from './repository-detail';

const NPM = { ...PACKAGE_FORMAT, pinsAndClaims: true };

const NPM_LOCAL = {
  key: 'npm-internal',
  project: 'web',
  class: 'local',
  format: 'npm',
  description: 'Internal packages',
  visibility: { artifacts: 'private', wiki: 'private' },
  local: { packageOwnership: 'enforce' },
} as unknown as Repository;

const REF = 'web/npm-internal';

interface Options {
  readonly capabilities?: readonly string[];
  readonly repository?: Repository;
  readonly consumer?: boolean;
  readonly claims?: ReturnType<typeof claim>[];
  readonly autoLimit?: number;
}

async function openNames(options: Options = {}) {
  const r = await renderScreen(RepositoryDetail, {
    inputs: { project: 'web', key: 'npm-internal' },
    ...(options.capabilities ? { capabilities: options.capabilities } : {}),
    setup: (get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      repos.formatsResult = [GENERIC_FORMAT, NPM];
      repos.repositories.push(options.repository ?? NPM_LOCAL);
      repos.consumerOnly = options.consumer ?? false;
      const claims = get(ClaimsApi) as FakeClaimsApi;
      claims.claims.set(REF, options.claims ?? []);
      claims.autoLimit = options.autoLimit ?? claims.autoLimit;
      (get(ProjectsApi) as FakeProjectsApi).memberLists['web'] = [
        { project: 'web', principal: 'user:alice', kind: 'user', name: 'alice', displayName: 'Alice Archer', id: 'a1', avatarUrl: null, role: 'developer' },
        { project: 'web', principal: 'group:team-web', kind: 'group', name: 'team-web', role: 'developer' },
      ];
    },
  });
  await openSection(r.fixture, r.root, 'Names');
  const section = [...r.root.querySelectorAll<HTMLElement>('quader-repository-names')][0]!;
  return { ...r, section, claims: r.get(ClaimsApi) as FakeClaimsApi, projects: r.get(ProjectsApi) as FakeProjectsApi };
}

describe('The section Names of a repository (R-UI-087)', () => {
  describe('the rows (names-model)', () => {
    it('R-UI-087 a stored reservation without owners stays closed, and a row without owners is no reservation', () => {
      const rows = rowsOf([
        claim({ pattern: '@acme/*', reservation: { owners: [reservationOwner('group:team-web')] } }),
        claim({ pattern: '@old/*', reservation: { owners: [] } }),
        claim({ pattern: '@open/*' }),
      ]);
      expect(rows.map((r) => r.pattern)).toEqual(['@acme/*', '@old/*', '@open/*']);
      expect(inputOf(rows)?.claims.map((c) => c.reservation)).toEqual([{ owners: ['group:team-web'] }, { owners: [] }, null]);
      expect(sameClaims(rows, rowsOf([]))).toBe(false);
      expect(inputOf([{ ...newRow(), pattern: ' @x/* ' }])?.claims).toEqual([{ pattern: '@x/*', scope: 'members', reservation: null }]);
      expect(rowFieldOf('/claims/2/reservation/owners/0')).toEqual({ index: 2, field: 'reservation' });
      expect(rowFieldOf('/claims/0/pattern')).toEqual({ index: 0, field: 'pattern' });
      expect(rowFieldOf('/removeAuto/0')).toBeNull();
    });

    it('R-UI-087 a reservation whose owners are not told is withheld, not closed, and nothing is written from it', () => {
      const rows = rowsOf([claim({ pattern: '@acme/*', reservation: { owners: null } }), claim({ pattern: '@open/*' })]);
      expect(rows.map((r) => [r.pattern, r.owners, r.closed, r.withheld])).toEqual([
        ['@acme/*', [], false, true],
        ['@open/*', [], false, false],
      ]);
      expect(inputOf(rows)).toBeNull();
      expect(inputOf(rows.slice(1))?.claims).toEqual([{ pattern: '@open/*', scope: 'members', reservation: null }]);
      expect(sameClaims(rows, rows.slice(1))).toBe(false);
    });
  });

  it('R-UI-087 a local npm repository has Names after Access details; opened it lists each claim, its owners and the names claimed by a first publish', async () => {
    const r = await openNames({
      claims: [
        claim({ pattern: '@acme/*', reservation: { owners: [reservationOwner('user:alice', 'Alice Archer'), reservationOwner('group:team-web')] } }),
        claim({ pattern: '@partner/*' }),
        claim({ pattern: 'left-pad', source: 'auto' }),
        claim({ pattern: 'right-pad', source: 'auto' }),
      ],
    });
    const headings = sectionHeadings(r.root);
    expect(headings.indexOf('Names')).toBe(headings.indexOf('Access details') + 1);
    const rows = [...r.section.querySelectorAll('[data-testid="names-row"]')];
    expect(rows.length).toBe(2);
    expect(rows[0]!.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.value).toBe('@acme/*');
    // A person's chip shows the display name its owner carries, a member of the project or not (Q-AUTHZ-9100); a group its name.
    expect(text(rows[0]!.querySelector('quader-principal-field')!)).toContain('Alice Archer');
    expect(text(rows[0]!.querySelector('quader-principal-field')!)).toContain('team-web');
    expect(text(r.section.querySelector('[data-testid="names-auto"]')!)).toMatch(/^2\s+names were claimed by their first publish\.$/);
    // The administrator holds repositories:write-config: where a claim applies is a field of every row, its default a value in it.
    const scope = rows[1]!.querySelector<HTMLSelectElement>('select')!;
    expect(scope.value).toBe('members');
    expect([...scope.options].map((o) => o.label)).toEqual(['Where this repository is a member', 'In every virtual repository']);
    await expectAccessible(r.section);
  });

  it('R-REPO-023 at the most names first publishes claim, the section warns and names what protects a new one; below it, it only counts', async () => {
    const auto = [claim({ pattern: 'left-pad', source: 'auto' }), claim({ pattern: 'right-pad', source: 'auto' })];
    const full = await openNames({ claims: auto, autoLimit: 2 });
    const warning = text(full.section.querySelector('[data-testid="names-auto-full"]')!);
    expect(warning).toMatch(/no longer claims it: this repository already holds 2\s+such names/);
    expect(warning).toContain('A prefix claimed by hand, such as @acme/*, protects every name under it.');
    expect(full.section.querySelector('[data-testid="names-auto"]')).toBeNull();
    await expectAccessible(full.section);
    // The remedy is a claim like any other: the section stays editable.
    expect(full.section.querySelector('[data-testid="names-add"]')).not.toBeNull();
    TestBed.resetTestingModule();

    const below = await openNames({ claims: auto, autoLimit: 3 });
    expect(below.section.querySelector('[data-testid="names-auto-full"]')).toBeNull();
    expect(text(below.section.querySelector('[data-testid="names-auto"]')!)).toMatch(/^2\s+names were claimed/);
  });

  it('R-UI-217 a closed section that has read nothing shows no spinner: it would turn forever, as nothing loads', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'npm-internal' },
      setup: (get) => {
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.formatsResult = [GENERIC_FORMAT, NPM];
        repos.repositories.push(NPM_LOCAL);
      },
    });
    await settle(r.fixture);
    const section = r.root.querySelector<HTMLElement>('quader-repository-names')!;
    expect(section).not.toBeNull();
    expect(section.querySelector('quader-loading')).toBeNull();
  });

  it('R-UI-087 a new reserved prefix is written with every manual claim and the loaded tag, and the section says so', async () => {
    const r = await openNames({ claims: [claim({ pattern: '@partner/*' })] });
    button(r.section, /Add a name/).click();
    await settle(r.fixture);
    const inputs = r.section.querySelectorAll<HTMLInputElement>('input[name^="claim-pattern-"]');
    inputs[1]!.value = '@acme/*';
    inputs[1]!.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    // The administrator searches the project's lookup.
    const fields = r.section.querySelectorAll('quader-principal-field');
    await choosePrincipal(r.fixture, fields[1]!, 'Reserved for', 'web', 'web-leads');
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(true);
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes).toEqual([
      {
        ref: REF,
        etag: '"1"',
        confirmShadowing: null,
        input: {
          claims: [
            { pattern: '@partner/*', scope: 'members', reservation: null },
            { pattern: '@acme/*', scope: 'members', reservation: { owners: ['group:web-leads'] } },
          ],
        },
      },
    ]);
    expect(r.projects.lookups.at(-1)).toMatchObject({ key: 'web', q: 'web', kinds: ['user', 'group', 'service_account'] });
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  it("R-REPO-048 saved claims that leave names to other members ask in those words and are saved with the names' confirmation", async () => {
    const confirmation = 'c'.repeat(64);
    const r = await openNames({ claims: [claim({ pattern: '@old/*' }), claim({ pattern: '@b/*' })] });
    r.claims.failure = new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'The change would let…', shadowed: ['@old/ui'], unchecked: [], confirmation }, null);
    r.section.querySelectorAll<HTMLButtonElement>('.row-tools button')[0]!.click();
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    const asked = document.querySelector<HTMLElement>('quader-shadowing-dialog')!;
    expect(text(asked.querySelector('h2')!)).toBe('Let other members answer for these names?');
    expect(text(asked)).toContain('After saving, the other members of the virtual repositories answer for these names');
    asked.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    await settle(r.fixture);
    expect(r.claims.writes.map((w) => w.confirmShadowing)).toEqual([null, confirmation]);
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  describe('the names a first publish claimed', () => {
    const auto = (pattern: string, day: number) => claim({ pattern, source: 'auto', createdAt: `2026-12-${String(day).padStart(2, '0')}T09:00:00Z` });
    const listed = (root: ParentNode) => [...root.querySelectorAll('[data-testid="names-automatic-row"] th')].map((n) => text(n));
    const served = { holds: true, asked: true, pairs: [{ virtual: 'web/npm-all', remote: 'web/npmjs' }], more: false };
    const dialog = () => document.querySelector<HTMLElement>('quader-confirm-dialog')!;
    const remove = async (r: Awaited<ReturnType<typeof openNames>>, name: string) => {
      button(r.section, new RegExp(`Remove\\s*${name}$`)).click();
      await settle(r.fixture);
    };

    it('R-UI-215 the section lists the newest eight, each with Remove, and links to the page of all of them', async () => {
      const r = await openNames({ claims: [claim(), ...Array.from({ length: 10 }, (_, i) => auto(`lib-${i}`, i + 1))] });
      expect(listed(r.section)).toEqual(['lib-9', 'lib-8', 'lib-7', 'lib-6', 'lib-5', 'lib-4', 'lib-3', 'lib-2']);
      const all = r.section.querySelector<HTMLAnchorElement>('[data-testid="names-auto-all"]')!;
      expect(text(all)).toBe('All names claimed by a first publish (10)');
      expect(all.getAttribute('href')).toBe('/projects/web/repositories/npm-internal/names');
      await expectAccessible(r.section);
    });

    it('R-REPO-023 Remove says who serves the package afterwards and keeps the claims made by hand and the unsaved rows', async () => {
      const r = await openNames({ claims: [claim(), auto('left-pad', 1), auto('right-pad', 2)] });
      r.claims.serves.set('left-pad', served);
      button(r.section, /Add a name/).click();
      await settle(r.fixture);
      await remove(r, 'left-pad');
      expect(text(dialog().querySelector('h2')!)).toBe('Remove the claim of left-pad?');
      expect(text(dialog().querySelector('.dialog-body')!)).toBe('Without the claim, the package comes from web/npm-internal first in web/npm-all, then from web/npmjs.');
      await expectAccessible(dialog());
      button(dialog(), 'Cancel').click();
      await settle(r.fixture);
      expect(r.claims.writes).toEqual([]);

      await remove(r, 'left-pad');
      // The shadowing check names what the question said: it is not asked a second time.
      r.claims.failure = new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'x', shadowed: ['left-pad'], unchecked: [], confirmation: 'c1' }, null);
      button(dialog(), 'Remove claim').click();
      await settle(r.fixture);
      expect(document.querySelector('[role="dialog"]')).toBeNull();
      const input = { claims: [{ pattern: '@acme/*', scope: 'members', reservation: null }], removeAuto: ['left-pad'] };
      expect(r.claims.writes.map((w) => [w.input, w.confirmShadowing])).toEqual([[input, null], [input, 'c1']]);
      expect(listed(r.section)).toEqual(['right-pad']);
      expect(r.section.querySelectorAll('[data-testid="names-row"]')).toHaveLength(2);
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(true);
    });

    it('R-REPO-048 a refusal that says more than the question did is asked in its own dialog', async () => {
      const r = await openNames({ claims: [auto('left-pad', 1)] });
      await remove(r, 'left-pad');
      expect(text(dialog().querySelector('.dialog-body')!)).toBe('Without the claim too, no virtual repository asks a remote repository for this package.');
      r.claims.failure = new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'x', shadowed: ['left-pad'], unchecked: [], confirmation: 'c1' }, null);
      button(dialog(), 'Remove claim').click();
      await settle(r.fixture);
      const asked = document.querySelector<HTMLElement>('quader-shadowing-dialog')!;
      button(asked, 'Cancel').click();
      await settle(r.fixture);
      expect(listed(r.section)).toEqual(['left-pad']);
    });

    it('R-UI-042 a first publish in between moves the tag and the removal is written again; a claim already gone counts as removed', async () => {
      const r = await openNames({ claims: [auto('left-pad', 1), auto('right-pad', 2)] });
      r.claims.beforeWrite = (ref) => {
        r.claims.beforeWrite = null;
        r.claims.claims.set(ref, [auto('new-name', 3)]);
        r.claims.versions.set(ref, 2);
      };
      await remove(r, 'left-pad');
      button(dialog(), 'Remove claim').click();
      await settle(r.fixture);
      expect(r.claims.writes.map((w) => w.etag)).toEqual(['"1"', '"2"']);
      expect(listed(r.section)).toEqual(['new-name']);
      expect(r.section.querySelector('quader-error-notice')).toBeNull();
    });

    it('R-UI-087 who may not change the claims reads the names without Remove', async () => {
      const r = await openNames({ claims: [claim({ scope: 'global' }), auto('left-pad', 1)], capabilities: [] , consumer: true });
      expect(listed(r.section)).toEqual(['left-pad']);
      expect(r.section.querySelector('[data-testid="names-automatic-row"] button')).toBeNull();
    });

    it('R-UI-087 a repository without automatic names reads and shows no list of them', async () => {
      const none = await openNames({ claims: [claim()] });
      expect(none.claims.autoReads).toBe(0);
      expect(none.section.querySelector('quader-automatic-names')).toBeNull();
    });
  });

  it('R-UI-087 an empty pattern is refused in the screen before any call', async () => {
    const r = await openNames();
    expect(text(r.section.querySelector('[data-testid="names-none"]')!)).toBe('No name or prefix is claimed by hand yet.');
    button(r.section, /Add a name/).click();
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes).toEqual([]);
    expect(text(r.section)).toContain('Enter a name or a prefix.');
  });

  it('R-AUTHZ-018 a reservation whose last owner was deleted stays closed until it is lifted, which writes null', async () => {
    const r = await openNames({ claims: [claim({ pattern: '@old/*', reservation: { owners: [] } }), claim({ pattern: '@b/*' })] });
    expect(text(r.section.querySelector('[data-testid="names-closed"]')!)).toContain('No owner is left');
    // Another change writes the closed reservation back as it is.
    r.section.querySelectorAll<HTMLButtonElement>('.row-tools button')[1]!.click();
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes.at(-1)!.input.claims).toEqual([{ pattern: '@old/*', scope: 'members', reservation: { owners: [] } }]);
    button(r.section, 'Lift the reservation').click();
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes.at(-1)!.input.claims).toEqual([{ pattern: '@old/*', scope: 'members', reservation: null }]);
  });

  it('R-UI-087 a manager who is not told the owners of a reservation reads why nothing can be changed, and Load again opens the section', async () => {
    const r = await openNames({ claims: [claim({ pattern: '@acme/*', reservation: { owners: null } })] });
    expect(r.section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.readOnly).toBe(true);
    expect(r.section.querySelector('[data-testid="names-closed"]')).toBeNull();
    expect(r.section.querySelector('[data-testid="names-add"]')).toBeNull();
    expect(r.section.querySelector('.row-tools')).toBeNull();
    const note = (): Element | null => r.section.querySelector('[data-testid="names-withheld"]');
    expect(text(note()!)).toContain('The owners of a reservation could not be shown just now, so the names cannot be changed.');
    expect(text(r.section.querySelector('[data-testid="names-row"]')!)).toContain('Reserved; for whom is not shown.');
    await expectAccessible(r.section);

    // An answer that withholds them again leaves the note where it is.
    button(r.section, 'Load again').click();
    await settle(r.fixture);
    expect(note()).not.toBeNull();

    r.claims.claims.set(REF, [claim({ pattern: '@acme/*', reservation: { owners: [reservationOwner('group:team-web')] } })]);
    button(r.section, 'Load again').click();
    await settle(r.fixture);
    expect(note()).toBeNull();
    expect(text(r.section.querySelector('quader-principal-field')!)).toContain('team-web');
    expect(r.section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.readOnly).toBe(false);
    expect(r.section.querySelector('[data-testid="names-add"]')).not.toBeNull();
    expect(r.claims.writes).toEqual([]);
  });

  it('R-UI-042 a 412 that only a first publish caused is written again on the new tag, without a dialog', async () => {
    const r = await openNames({ claims: [claim({ pattern: '@a/*' })] });
    r.claims.beforeWrite = (ref) => {
      r.claims.beforeWrite = null;
      r.claims.claims.set(ref, [...r.claims.claims.get(ref)!, claim({ pattern: 'new-name', source: 'auto' })]);
      r.claims.versions.set(ref, 2);
    };
    r.section.querySelector<HTMLButtonElement>('.row-tools button')!.click();
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes.map((w) => w.etag)).toEqual(['"1"', '"2"']);
    expect(document.body.querySelector('[role="dialog"]')).toBeNull();
    expect(r.claims.claims.get(REF)!.map((c) => c.pattern)).toEqual(['new-name']);
  });

  it('R-AUTHZ-018 an owner the server refuses is named at its row, in the screen\'s words', async () => {
    const r = await openNames({ claims: [claim({ pattern: '@a/*', reservation: { owners: [reservationOwner('sa:other/deploy')] } })] });
    r.claims.failure = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/claims/0/reservation/owners/0', code: 'invalid_value', reason: 'outside_project', detail: 'x' }] },
      null,
    );
    r.section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.value = '@b/*';
    r.section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    saveButton(r.section).click();
    await settle(r.fixture);
    const row = r.section.querySelector('[data-testid="names-row"]')!;
    expect(text(row)).toContain('A service account of another project cannot own names here.');
    expect(text(r.section.querySelector('quader-error-summary')!)).toContain('@b/*, Reserved for');
  });

  it('R-UI-087 where package ownership is off the section says so and offers no new reservation', async () => {
    const r = await openNames({
      repository: { ...NPM_LOCAL, local: { packageOwnership: 'off' } } as unknown as Repository,
      claims: [claim({ pattern: '@a/*' }), claim({ pattern: '@kept/*', reservation: { owners: [reservationOwner('group:team-web')] } })],
    });
    expect(text(r.section.querySelector('[data-testid="names-ownership-off"]')!)).toBe('A reservation needs package ownership; it is off here.');
    const rows = r.section.querySelectorAll('[data-testid="names-row"]');
    expect(rows[0]!.querySelector('quader-principal-field')).toBeNull();
    expect(rows[1]!.querySelector('quader-principal-field')).not.toBeNull();
  });

  it('R-UI-087 a Maintainer of a repository with package ownership off is told so in the reduced view and offered no new reservation', async () => {
    const r = await openNames({
      capabilities: [],
      consumer: true,
      repository: { ...NPM_LOCAL, local: { packageOwnership: 'off' } } as unknown as Repository,
      claims: [claim({ pattern: '@a/*' }), claim({ pattern: '@kept/*', reservation: { owners: [reservationOwner('group:team-web')] } })],
    });
    expect(text(r.section.querySelector('[data-testid="names-ownership-off"]')!)).toBe('A reservation needs package ownership; it is off here.');
    const rows = r.section.querySelectorAll('[data-testid="names-row"]');
    expect(rows[0]!.querySelector('quader-principal-field')).toBeNull();
    expect(rows[1]!.querySelector('quader-principal-field')).not.toBeNull();
    // A new row is no reservation either: the save the server would refuse with 422 not_applicable is never offered (Q-API-572).
    button(r.section, /Add a name/).click();
    await settle(r.fixture);
    expect(r.section.querySelectorAll('[data-testid="names-row"]')[2]!.querySelector('quader-principal-field')).toBeNull();
  });

  it('R-UI-150 a Maintainer in the reduced view edits the names and searches the project\'s members, never the lookup', async () => {
    const r = await openNames({ capabilities: [], consumer: true, claims: [claim({ pattern: '@a/*' })] });
    expect(r.section).toBeDefined();
    const field = r.section.querySelector('quader-principal-field')!;
    await choosePrincipal(r.fixture, field, 'Reserved for', 'ali', 'Alice Archer');
    expect(r.projects.lookups).toEqual([]);
    // The server searches: no list of every member is read for the field (Q-UI-1731).
    expect(r.projects.memberSearches).toEqual(['web ali 20']);
    // Without repositories:write-config the scope is no field: a claim of such a caller applies where it always does.
    expect(r.section.querySelector('select')).toBeNull();
    saveButton(r.section).click();
    await settle(r.fixture);
    expect(r.claims.writes.at(-1)!.input.claims).toEqual([{ pattern: '@a/*', scope: 'members', reservation: { owners: ['user:alice'] } }]);
  });

  it('R-REPO-023 a claim of every virtual repository leaves a caller without repositories:write-config reading, not editing', async () => {
    const r = await openNames({ capabilities: [], consumer: true, claims: [claim({ pattern: '@a/*', scope: 'global' })] });
    expect(text(r.section.querySelector('[data-testid="names-global-locked"]')!)).toContain('only an administrator changes the names');
    expect(r.section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.readOnly).toBe(true);
    expect(r.section.querySelector('[data-testid="names-add"]')).toBeNull();
    expect([...r.section.querySelectorAll('button')].some((b) => /Save changes/.test(b.textContent ?? ''))).toBe(false);
  });

  it('R-UI-150 an Owner names a CI mapping of the project as an owner', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'npm-internal' },
      setup: (get) => {
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.formatsResult = [GENERIC_FORMAT, NPM];
        repos.repositories.push(NPM_LOCAL);
        (get(ClaimsApi) as FakeClaimsApi).claims.set(REF, [claim({ pattern: '@a/*' })]);
        (get(CiApi) as FakeCiApi).mappings = [sampleMapping({ name: 'web-release', tier: 'project:web', project: 'web' })];
      },
    });
    await openSection(r.fixture, r.root, 'Names');
    const section = r.root.querySelector<HTMLElement>('quader-repository-names')!;
    await choosePrincipal(r.fixture, section.querySelector('quader-principal-field')!, 'Reserved for', 'web-rel', 'web-release');
    expect(text(section.querySelector('quader-principal-field .chips')!)).toContain('web-release');
    saveButton(section).click();
    await settle(r.fixture);
    expect((r.get(ClaimsApi) as FakeClaimsApi).writes.at(-1)!.input.claims[0]!.reservation).toEqual({
      owners: ['ci:gitlab-com/web/web-release'],
    });
  });

  it('R-UI-087 a reader of the configuration who holds no manage sees the names read-only', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'npm-internal' },
      capabilities: ['repositories:read-config'],
      setup: (get) => {
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.formatsResult = [GENERIC_FORMAT, NPM];
        repos.repositories.push(NPM_LOCAL);
        (get(ClaimsApi) as FakeClaimsApi).claims.set(REF, [claim({ pattern: '@a/*' }), claim({ pattern: '@b/*', reservation: { owners: null } })]);
        (get(SessionApi) as FakeSessionApi).allow = () => false;
      },
    });
    await openSection(r.fixture, r.root, 'Names');
    const section = r.root.querySelector<HTMLElement>('quader-repository-names')!;
    expect(section.querySelector<HTMLInputElement>('input[name="claim-pattern-0"]')!.readOnly).toBe(true);
    // A row without a reservation shows no empty owner field to a reader.
    expect(section.querySelector('quader-principal-field')).toBeNull();
    // They are told that a name is reserved, and nothing of a change they were never offered.
    const rows = section.querySelectorAll('[data-testid="names-row"]');
    expect(text(rows[0]!)).not.toContain('Reserved');
    expect(text(rows[1]!)).toContain('Reserved; for whom is not shown.');
    expect(section.querySelector('[data-testid="names-withheld"]')).toBeNull();
    expect(section.querySelector('[data-testid="names-add"]')).toBeNull();
    expect([...section.querySelectorAll('button')].some((b) => /Save changes/.test(b.textContent ?? ''))).toBe(false);
  });

  it('R-VSX-034 the address #names, where the client setup of VS Code extensions leads, opens the section and reads its claims', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'npm-internal' },
      providers: [{ provide: ActivatedRoute, useValue: { fragment: of('names'), snapshot: { fragment: 'names' } } }],
      setup: (get) => {
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.formatsResult = [GENERIC_FORMAT, NPM];
        repos.repositories.push(NPM_LOCAL);
        (get(ClaimsApi) as FakeClaimsApi).claims.set(REF, []);
      },
    });
    await settle(r.fixture);
    const section = r.root.querySelector<HTMLElement>('quader-repository-names')!;
    expect(section.querySelector('.toggle')!.getAttribute('aria-expanded')).toBe('true');
    expect(section.querySelector('[data-testid="names-none"]')).not.toBeNull();
  });
});
