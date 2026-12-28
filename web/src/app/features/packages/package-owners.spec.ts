import { ApiError } from '../../api/problem';
import { OwnershipApi } from '../../api/ownership-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { CLAMAV_DEFINITIONS_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakePackagesApi, NPM_REPOSITORIES } from '../../api/testing/fakes-packages';
import { PackagesApi } from '../../api/packages-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeOwnershipApi, effective, holder, packageOwner, packageOwners } from '../../api/testing/fakes-ownership';
import { answerOf, buttonByText, choosePrincipal, expectAccessible, helpSigns, inProject, openSection, renderScreen, settle, text } from '../../testing/screen';
import { PackageDetail } from './package-detail';
import { publisherRows, sourceText, verdictText } from './owners-model';

const LOCAL = 'web/npm-local';
const NAME = '@team-a/ui';
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

interface Options {
  /** The session's capabilities; an administrator's by default. */
  readonly capabilities?: readonly string[];
  /** The session's owner identities (`authz/me` principals). */
  readonly principals?: readonly string[];
  /** The actions the session's checks allow on the package. */
  readonly allow?: readonly string[];
  readonly setup?: (fake: FakeOwnershipApi) => void;
  /** Changes the package's repositories. */
  readonly repositories?: readonly string[];
}

/** The package page of `@team-a/ui` (held by web/npm-local and web/npm-all) with its Details open. */
async function open(options: Options = {}) {
  const r = await renderScreen(
    PackageDetail,
    inProject({
      inputs: { format: 'npm', name: NAME },
      ...(options.capabilities ? { capabilities: options.capabilities } : {}),
      setup: (get) => {
        const session = get(SessionApi) as FakeSessionApi;
        if (options.principals && !(session.meResult instanceof ApiError)) {
          session.meResult = { ...session.meResult, principals: [...options.principals] };
        }
        if (options.allow) {
          const allowed = options.allow;
          session.allow = (c) => allowed.includes(c.action);
        }
        // npm claims its names: its local repository keeps owners, its remote and virtual ones none (R-AUTHZ-018).
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.formatsResult = [GENERIC_FORMAT, CLAMAV_DEFINITIONS_FORMAT, { ...PACKAGE_FORMAT, pinsAndClaims: true }];
        repos.repositories.push(...NPM_REPOSITORIES);
        if (options.repositories) {
          const pkg = (get(PackagesApi) as FakePackagesApi).packages.find((p) => p.name === NAME)!;
          pkg.repositories = [...options.repositories];
        }
        const fake = get(OwnershipApi) as FakeOwnershipApi;
        options.setup?.(fake);
      },
    }),
  );
  await openSection(r.fixture, r.root, 'Details');
  return { ...r, fake: r.get(OwnershipApi) as FakeOwnershipApi };
}

/** Opens a fold inside a section (an inline disclosure) by its words, and waits for what it reads. */
async function openFold(r: { fixture: Parameters<typeof settle>[0]; root: HTMLElement }, label: string): Promise<void> {
  const toggle = [...r.root.querySelectorAll<HTMLButtonElement>('quader-disclosure .inline-toggle')].find((b) => text(b).includes(label));
  if (!toggle) throw new Error(`no fold "${label}"`);
  await answerOf(r.fixture, () => toggle.click());
}

const ownerRows = (root: ParentNode) => [...root.querySelectorAll<HTMLElement>('[data-testid="owner-row"] .who')].map((who) => text(who));
const owned = (fake: FakeOwnershipApi, owners: readonly string[], over = {}) =>
  fake.names.set(FakeOwnershipApi.key(LOCAL, NAME), packageOwners(LOCAL, NAME, owners, over));

describe("A package's owners in its Details (R-API-048)", () => {
  it('R-API-048 the Details name the owners in each local repository that checks them, with the reservation the name lies under', async () => {
    const r = await open({
      setup: (fake) => owned(fake, ['user:alice', 'group:team-web'], { reservation: { pattern: '@team-a/*', repository: LOCAL } }),
    });
    const details = r.root.querySelector('quader-disclosure.pkg-details')!;
    expect(text(details.querySelector('.hint')!)).toContain('its owners');
    // web/npm-all is virtual, as the list of the named repositories says: it has no owners and is not asked.
    expect(r.fake.ownerReads).toEqual([`${LOCAL}|${NAME}`]);
    const blocks = details.querySelectorAll('[data-testid="package-owners"]');
    expect(blocks.length).toBe(1);
    expect(text(details.querySelector('.owners h3')!)).toBe('Owners');
    expect(ownerRows(details)).toEqual([expect.stringMatching(/^alice\s*@alice/), expect.stringMatching(/^team-web\s*Group/)]);
    expect(text(details.querySelector('[data-testid="owners-reservation"]')!)).toBe(
      "Under the reservation @team-a/* of web/npm-local: a new name under it belongs to the reservation's owners.",
    );
    // One repository: the block names none of its own.
    expect(details.querySelector('.repo')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-API-048 an owner who is no member of the project is drawn with its own picture and display name, an owner the reader is not told by its reference', async () => {
    const r = await open({
      capabilities: [],
      allow: ['read'],
      setup: (fake) =>
        owned(fake, [], {
          state: 'claimed',
          owners: [
            packageOwner('user:petra', 'added', { displayName: 'Petra Partner', avatarUrl: '/api/v1/avatars/abc' }),
            packageOwner('user:quinn', 'added', { id: null }),
          ],
        }),
    });
    expect(ownerRows(r.root)).toEqual([expect.stringMatching(/^Petra Partner\s*@petra/), expect.stringMatching(/^quinn\s*@quinn/)]);
    expect(r.root.querySelector('[data-testid="owner-row"] img')!.getAttribute('src')).toBe('/api/v1/avatars/abc');
  });

  it('R-AUTHZ-018 a remote repository is never asked for owners, also one that holds an older version and not the newest', async () => {
    const r = await open({
      repositories: ['web/npm-local', 'web/npm-remote', 'web/npm-all'],
      setup: (fake) => owned(fake, ['user:alice']),
    });
    expect(r.fake.ownerReads).toEqual([`${LOCAL}|${NAME}`]);
    expect(ownerRows(r.root).length).toBe(1);
  });

  it('R-AUTHZ-018 where package ownership is off, or the reader may not read the owners, no owner is named', async () => {
    const r = await open({ setup: (fake) => owned(fake, ['user:alice'], { checked: false }) });
    expect(r.root.querySelector('.owners')).toBeNull();
    expect(text(r.root.querySelector('quader-disclosure.pkg-details .hint')!)).toContain('its owners');
  });

  it('R-AUTHZ-019 a reader who neither owns nor manages sees the owners and nothing to change', async () => {
    const r = await open({ capabilities: [], principals: ['user:bob'], allow: ['read'], setup: (fake) => owned(fake, ['user:alice', 'group:team-web']) });
    expect(ownerRows(r.root).length).toBe(2);
    expect(r.root.querySelector('[data-testid="owner-add"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="owner-remove"]')).toBeNull();
    // The effective read admits policies:read and manage alone: no list of who may publish, and it is not asked.
    expect(r.root.querySelector('quader-disclosure.publishers')).toBeNull();
    expect(r.fake.effectiveReads).toEqual([]);
  });

  it('R-AUTHZ-019 an owner through its group adds an owner with the person field and removes one; the last one it keeps', async () => {
    const r = await open({
      capabilities: [],
      principals: ['user:bob', 'group:team-web'],
      allow: ['read', 'deploy'],
      setup: (fake) => owned(fake, ['group:team-web']),
    });
    // The last owner: only a holder of manage releases it.
    expect(r.root.querySelector('[data-testid="owner-remove"], [data-testid="owner-release"]')).toBeNull();
    // A member of the project searches the project's members (Q-UI-1731): no lookup of the project.
    await choosePrincipal(r.fixture, r.root, 'Add an owner', 'web', 'web-leads');
    await answerOf(r.fixture, () => buttonByText(r.root.querySelector('[data-testid="owner-add"]')!, 'Add owner').click());
    expect(r.fake.writes.map((w) => [w.op, w.owner])).toEqual([['add', 'group:web-leads']]);
    expect(r.fake.writes[0]!.key).toBeTruthy();
    expect(ownerRows(r.root)).toEqual([expect.stringContaining('team-web'), expect.stringContaining('web-leads')]);

    const remove = r.root.querySelectorAll<HTMLButtonElement>('[data-testid="owner-remove"]');
    expect(remove.length).toBe(2);
    await answerOf(r.fixture, () => remove[1]!.click());
    expect(r.fake.writes.at(-1)).toEqual({ op: 'remove', repository: LOCAL, name: NAME, owner: 'group:web-leads', release: false });
    expect(ownerRows(r.root)).toEqual([expect.stringContaining('team-web')]);
  });

  it('R-AUTHZ-019 a refused owner is said at the field, a refused change above the owners with what the answer carried', async () => {
    const r = await open({ setup: (fake) => owned(fake, ['user:alice']) });
    r.fake.failure = new ApiError(422, { code: 'validation_failed', detail: 'Invalid.', errors: [{ pointer: '/owner', code: 'invalid_value', reason: 'outside_project', detail: 'Elsewhere.' }] }, null);
    await choosePrincipal(r.fixture, r.root, 'Add an owner', 'bo', 'bob');
    await answerOf(r.fixture, () => buttonByText(r.root.querySelector('[data-testid="owner-add"]')!, 'Add owner').click());
    expect(text(r.root.querySelector('[data-testid="owner-add"] .field-error')!)).toBe('A service account of another project cannot own names here.');

    r.fake.failure = new ApiError(403, { code: 'forbidden', detail: 'You need manage on web/npm-local.' }, 'req-7');
    await answerOf(r.fixture, () => buttonByText(r.root.querySelector('[data-testid="owner-add"]')!, 'Add owner').click());
    const notice = r.root.querySelector('[data-testid="package-owners"] quader-error-notice')!;
    expect(text(notice)).toContain('req-7');
  });

  it('R-AUTHZ-019 a holder of manage releases the last owner after a confirmation that says what a release means', async () => {
    const r = await open({ setup: (fake) => owned(fake, ['user:alice']) });
    (r.root.querySelector('[data-testid="owner-release"]') as HTMLButtonElement).click();
    await settle(r.fixture);
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Release @team-a/ui?');
    expect(text(ask)).toContain('its next version needs someone who manages the repository');
    await answerOf(r.fixture, () => buttonByText(ask, 'Release').click());
    expect(r.fake.writes.at(-1)).toEqual({ op: 'remove', repository: LOCAL, name: NAME, owner: 'user:alice', release: true });
    expect(text(r.root.querySelector('[data-testid="owners-none"]')!)).toBe(
      'Nobody owns the name: its next version needs someone who manages the repository.',
    );
  });

  it('R-AUTHZ-024 who may publish the next version: read when opened, those who may first, ten rows and then Show all', async () => {
    const holders = [
      holder('user:dave', { publish: 'not-owner' }),
      holder('user:alice', { publish: 'owner', displayName: 'Alice Archer' }),
      holder('group:team-web', { publish: 'owner', sources: [{ kind: 'policy', name: 'team-web-publish', project: 'web' }] }),
      holder('user:lead', { publish: 'manage', sources: [{ kind: 'role', project: 'web', role: 'maintainer' }] }),
      holder('user:reader', { publish: 'none', actions: ['read'] }),
      ...Array.from({ length: 8 }, (_, i) => holder(`user:dev${i}`, { publish: 'not-owner' })),
    ];
    const r = await open({
      setup: (fake) => {
        owned(fake, ['group:team-web']);
        fake.reads.set(FakeOwnershipApi.target(LOCAL, { package: NAME }), effective(LOCAL, holders, { package: NAME, ownership: { checked: true, state: 'claimed', versions: true, owners: [packageOwner('group:team-web')], reservation: null } }));
      },
    });
    expect(r.fake.effectiveReads).toEqual([]);
    await openFold(r, 'Who may publish the next version');
    const table = r.root.querySelector('[data-testid="publishers-table"]')!;
    const rows = [...table.querySelectorAll('tbody tr')];
    expect(rows.length).toBe(10);
    expect(text(rows[0]!)).toContain('Alice Archer');
    expect(text(rows[0]!)).toContain('As an owner');
    expect(text(rows[1]!)).toContain('Policy team-web-publish');
    expect(rows[1]!.querySelector('a')!.getAttribute('href')).toBe('/projects/web/policies/team-web-publish');
    expect(text(rows[2]!)).toContain('Maintainer in web');
    expect(text(rows[2]!)).toContain('Manages the repository');
    expect(text(rows[3]!)).toContain('Only if added as an owner');
    // A holder of read alone is no publisher.
    expect(text(table)).not.toContain('reader');
    // Every column's help says what it means for every row.
    expect(helpSigns(table).map(([name]) => name)).toEqual(['About the column Principal', 'About the column Through', 'About the column May publish']);
    buttonByText(r.root, 'Show all 12').click();
    await settle(r.fixture);
    expect(r.root.querySelectorAll('[data-testid="publishers-table"] tbody tr').length).toBe(12);
    await expectAccessible(r.root);
  });
});

describe('The words of who may publish (owners-model)', () => {
  it('R-AUTHZ-024 a verdict says who can change it, and a source where the right comes from', () => {
    const read = effective(LOCAL, [], { ownership: { checked: true, state: 'claimed', versions: true, owners: [], reservation: null } });
    expect(verdictText(holder('user:a', { publish: 'not-owner' }), read, 'package')).toBe('Only through someone who manages the repository');
    expect(verdictText(holder('user:a', { publish: 'owner' }), read, 'namespace')).toBe('As an owner of the reservation');
    expect(verdictText(holder('user:a', { publish: 'bypass' }), read, 'package')).toBe('Administrator');
    // A CI mapping owns through a project: the project is named by the path its owner entry was recorded with, not by its number.
    const jobs = holder('ci:gitlab:web', { publish: 'owner', ownerIdentities: ['ci:gitlab:repo:4712'] });
    const owner = { owner: 'ci:gitlab:repo:4712', display: 'web/portal', id: null, displayName: null, avatarUrl: null, reason: 'added' as const, addedAt: '2026-11-02T09:00:00Z', addedBy: null };
    const owned = effective(LOCAL, [], { ownership: { checked: true, state: 'claimed', versions: true, owners: [owner], reservation: null } });
    expect(verdictText(jobs, owned, 'package')).toBe('Only the jobs of web/portal, an owner');
    expect(verdictText(jobs, owned, 'namespace')).toBe('Only the jobs of web/portal, an owner of the reservation');
    expect(verdictText(jobs, read, 'package')).toBe('Only the jobs of ci:gitlab:repo:4712, an owner');
    expect(sourceText({ kind: 'policy', name: 'global-publish' }, false)).toEqual({ text: 'Policy global-publish', link: null });
    expect(sourceText({ kind: 'policy', name: 'global-publish' }, true).link).toEqual(['/admin', 'permissions', 'global-publish']);
    expect(sourceText({ kind: 'ci-inline', ordinal: 0 }, true).text).toBe('Grant 1 of the CI mapping');
    expect(publisherRows(effective(LOCAL, [holder('user:x', { publish: 'none' }), holder('user:y', { publish: 'not-owner' }), holder('user:z', { publish: 'free' })])).map((p) => p.principal)).toEqual(['user:z', 'user:y']);
  });
});
