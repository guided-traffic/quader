import { PolicyApi } from '../../api/authz-api';
import { FakePolicyApi, problem, samplePolicy } from '../../api/testing/access-fakes';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { Notifier } from '../../core/notifier';
import { SearchApi } from '../../api/search-api';
import { FakeSearchApi } from '../../api/testing/fakes-search';
import {
  RenderOptions,
  RenderedScreen,
  answerOf,
  buttonByText,
  chipTexts,
  choosePrincipal,
  renderScreen,
  settle,
  steppedClock,
  text,
  type,
  typeAndLeave,
  typeInto,
  unavailableReason,
} from '../../testing/screen';
import { seriousViolations } from '../../testing/axe';
import { PREVIEW_DEBOUNCE_MS, PolicyEditor } from './policy-editor';
import { PolicyList } from './policy-list';
import { ProjectPolicies } from '../projects/project-policies';
import { projectEntries } from '../../core/navigation';
import { SessionStore } from '../../core/session-store';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

/**
 * The editor rendered on the test's clock until the live validation of its first draft answered: the pause that starts as it renders
 * is stepped by exactly PREVIEW_DEBOUNCE_MS, and the rest of the test runs on the host's clock.
 */
async function renderValidated(options: RenderOptions = {}): Promise<RenderedScreen<PolicyEditor>> {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  try {
    const screen = await renderScreen(PolicyEditor, options);
    await vi.advanceTimersByTimeAsync(PREVIEW_DEBOUNCE_MS);
    await settle(screen.fixture);
    return screen;
  } finally {
    vi.useRealTimers();
  }
}

describe('Policy list (R-UI-027)', () => {
  it('R-UI-027 lists name, description, principals, repositories and actions, and passes axe', async () => {
    const { root } = await renderScreen(PolicyList);
    const row = root.querySelector('tbody tr') as HTMLElement;
    expect(text(row)).toContain('team-web-publish');
    expect(text(row)).toContain('Groups: 1');
    expect(text(row)).toContain('npm-internal');
    expect(text(row)).toContain('read, annotate, deploy');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-027 the principal query parameter filters the list', async () => {
    const { root } = await renderScreen(PolicyList, { inputs: { principal: 'user:nobody' } });
    expect(root.textContent).toContain('No policy matches');
    expect(chipTexts(root)).toEqual(['Principal: nobody']);
  });
});

describe('Policy editor (R-UI-027)', () => {
  it('R-UI-027 the groups are sections without a card, and Delete policy is last under Advanced', async () => {
    const { root } = await renderScreen(PolicyEditor, { inputs: { name: 'team-web-publish' } });
    expect(root.querySelector('section.card')).toBeNull();
    const toggles = [...root.querySelectorAll('.toggle')].map((e) => text(e));
    expect(toggles.map((t) => t.replace('chevron_right', ''))).toEqual([
      'Principals and actions',
      'Repositories and patterns',
      'Limit to package names or paths',
      'Advanced',
    ]);
    // Package names and paths are details on demand: open here, where the policy has patterns, closed on a new draft.
    const expanded = (r: HTMLElement) => r.querySelector('quader-disclosure.limits button[aria-expanded]')?.getAttribute('aria-expanded');
    expect(expanded(root)).toBe('true');
    const draft = await renderScreen(PolicyEditor);
    expect(expanded(draft.root)).toBe('false');
    const advanced = [...root.querySelectorAll('quader-disclosure')].pop()!;
    expect(advanced.querySelector('button.btn-danger')).toBeTruthy();
    expect(root.querySelector('.save-bar')!.textContent).not.toContain('Delete policy');
  });

  it('R-UI-027 validates the draft after 500 ms and shows the covered repositories', async () => {
    const { fixture, root, get } = await renderValidated();
    const api = get(PolicyApi) as FakePolicyApi;
    api.validated.length = 0;
    // The pause is what is tested, on the test's clock: within it the draft is not validated, after it once.
    const step = steppedClock(fixture);
    typeInto(root, 'Repository selectors', 'npm-internal');
    await step(PREVIEW_DEBOUNCE_MS - 1);
    expect(api.validated).toHaveLength(0);
    await step(1);
    expect(api.validated).toHaveLength(1);
    expect(api.validated[0]?.resources?.repositories).toEqual(['npm-internal']);
    expect(text(root)).toContain('Repositories covered now: 1');
    expect(text(root.querySelector('.covered')!)).toBe('npm-internal');
  });

  it('R-UI-027 R-UI-044 the name shows no error before it is touched, then its rule in words, never the pattern', async () => {
    const { fixture, root } = await renderValidated({
      setup: (api) => {
        (api(PolicyApi) as FakePolicyApi).validation = () => ({
          valid: false,
          errors: [{ pointer: '/name', code: 'invalid_value', reason: 'name', detail: 'The name matches ^[a-z0-9][a-z0-9._-]{0,127}$.' }],
          warnings: [],
          covers: [],
          virtualOnly: false,
        });
      },
    });
    const nameField = () => [...root.querySelectorAll('quader-text-field')].find((f) => text(f).startsWith('Name'))!;
    // An empty field the user has not touched is never red (UI-A-42), and the preview lists no problem of it either.
    expect(nameField().querySelector('.field-error')).toBeNull();
    expect(nameField().querySelector('input')?.getAttribute('aria-invalid')).toBeNull();
    expect(root.querySelector('.preview .problems')).toBeNull();
    await answerOf(fixture, () => typeAndLeave(root, 'Name', 'Team X'), PREVIEW_DEBOUNCE_MS);
    const error = text(nameField().querySelector('.field-error')!);
    expect(error).toContain('lower-case letters, digits');
    expect(text(root)).not.toContain('^[a-z0-9]');
    // The preview names the field by its label, not by its JSON pointer.
    const problem = text(root.querySelector('.preview .problems li')!);
    expect(problem).toMatch(/^Name: Use lower-case letters/);
    expect(problem).not.toContain('/name');
  });

  it('R-UI-027 Explain is a normal button that says what is missing when pressed before a principal and a repository are named', async () => {
    const { fixture, root } = await renderScreen(PolicyEditor);
    const explain = buttonByText(root, 'Explain') as HTMLButtonElement;
    expect(explain.disabled).toBe(false);
    explain.click();
    await settle(fixture);
    expect(text(root.querySelector('.preview [role="alert"]')!)).toBe('Name a principal and a repository first.');
  });

  it('R-UI-027 R-AUTHZ-005 a path pattern over a repository whose packages have no path is refused at the field, in the screen\'s words', async () => {
    const { fixture, root } = await renderScreen(PolicyEditor, {
      setup: (api) => {
        (api(PolicyApi) as FakePolicyApi).validation = () => ({
          valid: false,
          errors: [
            {
              pointer: '/resources/paths/exclude/0',
              code: 'invalid_value', reason: 'pattern',
              detail: 'The path pattern "pool/main/s/**" cannot narrow web/apt-internal.',
              repository: 'web/apt-internal',
            },
          ],
          warnings: [],
          covers: [],
          virtualOnly: false,
        });
      },
    });
    root.querySelector<HTMLButtonElement>('quader-disclosure.limits button[aria-expanded]')!.click();
    await settle(fixture);
    const exclude = root.querySelector<HTMLTextAreaElement>('textarea[name="pathsExclude"]')!;
    await answerOf(
      fixture,
      () => {
        type(exclude, 'pool/main/s/**');
        exclude.dispatchEvent(new FocusEvent('blur'));
      },
      PREVIEW_DEBOUNCE_MS,
    );
    const field = exclude.closest('quader-text-field')!;
    expect(text(field.querySelector('.field-error')!)).toBe(
      'A path pattern cannot narrow web/apt-internal: its packages have no path of their own. Narrow it by package names instead, or leave the paths empty.',
    );
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-027 R-AUTHZ-004 a policy of virtual repositories alone is offered no patterns, and a stored one keeps its refused patterns until removed', async () => {
    const { fixture, root } = await renderValidated({
      inputs: { name: 'team-web-publish' },
      setup: (api) => {
        const fake = api(PolicyApi) as FakePolicyApi;
        fake.policies = [samplePolicy({ resources: { repositories: ['npm-all'], packages: { include: ['@team-web/*'], exclude: [] }, paths: { include: [], exclude: [] } } })];
        fake.validation = (input) => {
          const refused = (input.resources?.packages?.include ?? []).length > 0;
          return {
            valid: !refused,
            errors: refused
              ? [{ pointer: '/resources/packages/include', code: 'invalid_value', reason: 'not_for_kind', detail: 'The policy names only virtual repositories.' }]
              : [],
            warnings: [],
            covers: refused ? [] : ['npm-all'],
            virtualOnly: true,
          };
        };
      },
    });
    // The stored pattern stays in the form, and the preview says the refusal in the screen's words: it can be removed there.
    const include = root.querySelector<HTMLTextAreaElement>('textarea[name="packagesInclude"]')!;
    expect(include.value).toBe('@team-web/*');
    expect(text(root.querySelector('.preview .problems li')!)).toBe(
      "Package names: A virtual repository's content is decided on its members, so these patterns narrow nothing. Put them on a policy of the members.",
    );
    expect(root.querySelector('.virtual-only')).toBeNull();
    await answerOf(
      fixture,
      () => {
        type(include, '');
        include.dispatchEvent(new FocusEvent('blur'));
      },
      PREVIEW_DEBOUNCE_MS,
    );
    // Without a pattern the form stops offering them and says where they belong.
    expect(root.querySelector('quader-disclosure.limits')).toBeNull();
    expect(root.querySelector('textarea[name="packagesInclude"]')).toBeNull();
    expect(text(root.querySelector('.virtual-only')!)).toBe(
      'These selectors name only virtual repositories. A virtual repository serves what its members allow, so limit package names or paths in a policy of the members.',
    );
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTHZ-045 the preview says that package patterns leave APT, dnf and apk without an index, and what serves such readers', async () => {
    const { fixture, root } = await renderScreen(PolicyEditor, {
      setup: (api) => {
        (api(PolicyApi) as FakePolicyApi).validation = () => ({
          valid: true,
          errors: [],
          warnings: ['package_patterns_hide_index'],
          covers: ['debian-internal'],
          virtualOnly: false,
        });
      },
    });
    await answerOf(
      fixture,
      () => {
        typeInto(root, 'Name', 'acme-readers');
        typeAndLeave(root, 'Repository selectors', 'debian-internal');
      },
      PREVIEW_DEBOUNCE_MS,
    );
    expect(text(root.querySelector('.preview ul.problems li')!)).toBe(
      'warning Package patterns leave APT, dnf and apk without the index of a Debian, RPM or Alpine repository, so they install nothing from it: give such readers a repository they read whole, or for RPM an endpoint whose exposure rules select the packages.',
    );
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-027 shows validation problems next to the field and refuses to save before the API does', async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor, {
      setup: (api) => {
        (api(PolicyApi) as FakePolicyApi).validation = () => ({
          valid: false,
          errors: [{ pointer: '/entries/0/principal', code: 'invalid_value', reason: 'unknown', detail: 'no such group' }],
          warnings: ['selector_matches_nothing'],
          covers: [],
          virtualOnly: false,
        });
      },
    });
    buttonByText(root, 'Add principal').click();
    await settle(fixture);
    await answerOf(
      fixture,
      () => {
        typeInto(root, 'Name', 'team-x');
        typeAndLeave(root, 'Principal', 'group:nope');
      },
      PREVIEW_DEBOUNCE_MS,
    );
    expect(text(root.querySelector('fieldset.entry .field-error')!)).toContain('This does not exist. Choose one that does.');
    expect(text(root)).toContain('A repository selector matches no repository yet');
    expect(await seriousViolations(root)).toEqual([]);

    buttonByText(root, 'Create policy').click();
    await settle(fixture);
    expect((get(PolicyApi) as FakePolicyApi).calls).toEqual([]);
    expect(text(root)).toContain('Fix the problems in the preview first');
  });

  it('R-UI-027 R-UI-150 R-UI-152 creating through the editor sends the same document the API takes, with an idempotency key', async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor);
    typeInto(root, 'Name', 'team-x');
    typeInto(root, 'Repository selectors', 'npm-internal\nnpm-team-*');
    buttonByText(root, 'Add principal').click();
    await settle(fixture);
    await choosePrincipal(fixture, root, 'Principal', 'leads', 'web-leads');
    buttonByText(root.querySelector('fieldset.entry')!, 'write').click();
    await settle(fixture);
    buttonByText(root, 'Create policy').click();
    await settle(fixture);
    const api = get(PolicyApi) as FakePolicyApi;
    expect(api.calls).toEqual(['create team-x']);
    expect(api.keys[0]).toMatch(/^[0-9a-f-]{36}$/);
    const stored = api.policies.find((p) => p.name === 'team-x')!;
    expect(stored.resources.repositories).toEqual(['npm-internal', 'npm-team-*']);
    expect(stored.entries).toEqual([{ principal: 'group:web-leads', actions: ['read', 'annotate', 'deploy'] }]);
  });

  it("R-UI-027 a stored policy's preview is validated with its name, which the server checks in every body", async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor, { inputs: { name: 'team-web-publish' } });
    const api = get(PolicyApi) as FakePolicyApi;
    api.validated.length = 0;
    await answerOf(fixture, () => typeInto(root, 'Description', 'Publishes the web team’s packages.'), PREVIEW_DEBOUNCE_MS);
    expect(api.validated.at(-1)?.name).toBe('team-web-publish');
  });

  it('R-UI-027 saving an existing policy shows the diff, then PUTs with the loaded ETag', async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor, { inputs: { name: 'team-web-publish' } });
    buttonByText(root, 'Add principal').click();
    await settle(fixture);
    const rows = root.querySelectorAll('fieldset.entry');
    await choosePrincipal(fixture, rows[1]!, 'Principal', 'sam', '@sam');
    buttonByText(root, 'Review and save').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-policy-diff-dialog') as HTMLElement;
    const items = dialog.querySelectorAll('li');
    expect(items).toHaveLength(1);
    expect(text(items[0]!)).toContain('Principal added: user:sam');
    expect(await seriousViolations(overlay())).toEqual([]);
    await answerOf(fixture, () => buttonByText(dialog, 'Save policy').click());
    expect((get(PolicyApi) as FakePolicyApi).calls).toEqual(['replace team-web-publish "3"']);
  });

  it('R-UI-042 a 412 opens the conflict dialog and Overwrite sends mine with the ETag read now', async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor, { inputs: { name: 'team-web-publish' } });
    const api = get(PolicyApi) as FakePolicyApi;
    // Someone else saves first: version 3 becomes 4 and the description differs.
    const current = await api.load('team-web-publish', null);
    await api.replace(
      'team-web-publish',
      null,
      { resourceType: 'repository', description: 'Changed by someone else', resources: current.policy.resources, entries: current.policy.entries },
      current.etag,
    );
    api.calls.length = 0;
    typeInto(root, 'Description', 'Mine');
    await settle(fixture);
    buttonByText(root, 'Review and save').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-policy-diff-dialog') as HTMLElement, 'Save policy').click());
    const conflict = overlay().querySelector('quader-conflict-dialog') as HTMLElement;
    expect(conflict).toBeTruthy();
    expect(text(conflict)).toContain('Changed by someone else');
    await answerOf(fixture, () => buttonByText(conflict, 'Overwrite').click());
    expect(api.calls).toEqual(['replace team-web-publish "3"', 'replace team-web-publish "4"']);
    expect(api.policies[0]?.description).toBe('Mine');
  });

  it('R-UI-042 a 412 authz_epoch_unknown re-reads the policy and says the change is stored when it matches', async () => {
    const { fixture, root, get } = await renderScreen(PolicyEditor, { inputs: { name: 'team-web-publish' } });
    const api = get(PolicyApi) as FakePolicyApi;
    typeInto(root, 'Description', 'Same text');
    await settle(fixture);
    // The write committed, but its answer was refused on a replica that did not know the epoch.
    const realReplace = api.replace.bind(api);
    api.replace = async (name, project, input, etag) => {
      await realReplace(name, project, input, etag);
      throw problem(412, 'authz_epoch_unknown');
    };
    buttonByText(root, 'Review and save').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-policy-diff-dialog') as HTMLElement, 'Save policy').click());
    expect(api.policies[0]?.description).toBe('Same text');
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The change is stored.');
    expect(document.querySelector('quader-conflict-dialog')).toBeNull();
  });

  it('R-UI-027 the pattern tester says whether a value matches and why', async () => {
    const { fixture, root } = await renderScreen(PolicyEditor);
    typeInto(root, 'Include', '@team-a/*');
    await settle(fixture);
    typeInto(root, 'Does this match?', '@team-a/ui');
    await settle(fixture);
    expect(text(root.querySelector('.tester + p')!)).toContain('Matches: included by @team-a/*');
    typeInto(root, 'Does this match?', '@team-b/ui');
    await settle(fixture);
    expect(text(root.querySelector('.tester + p')!)).toContain('no include pattern matches');
  });

  it('R-UI-027 R-UI-152 "Try it" explains an allowed and a denied question from the draft, in order', async () => {
    const { fixture, root } = await renderValidated({
      inputs: { name: 'team-web-publish' },
      setup: (get) => {
        (get(SearchApi) as FakeSearchApi).users.push({
          id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a30',
          username: 'alice',
          displayName: 'Alice Archer',
          origin: 'jit',
          disabled: false,
          avatarUrl: null,
        });
      },
    });
    // The principal is chosen once from the search (R-UI-150); the field keeps it for both questions.
    await choosePrincipal(fixture, root.querySelector('.try') as HTMLElement, 'Principal', 'alice', '@alice');
    const ask = async (action: string): Promise<string> => {
      const form = root.querySelector('.try') as HTMLElement;
      typeInto(form, 'Repository', 'npm-internal');
      typeInto(form, 'Action', action);
      await settle(fixture);
      buttonByText(root, 'Explain').click();
      await settle(fixture);
      return text(root.querySelector('.preview-body > div[role="status"]') ?? root);
    };
    // The fake user alice is in team-web, which the stored entry names.
    const allowed = await ask('deploy');
    expect(allowed).toContain('Allowed by this draft');
    expect(allowed).toContain('applies to user:alice through its group or class');
    const denied = await ask('delete');
    expect(denied).toContain('Not granted by this draft');
    expect(denied).toContain('do not include the action delete');
    expect(root.querySelectorAll('.steps')[0]?.tagName).toBe('OL');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-027 without policies:write the editor is read only', async () => {
    const { root } = await renderScreen(PolicyEditor, {
      inputs: { name: 'team-web-publish' },
      capabilities: ['policies:read'],
    });
    expect(root.textContent).not.toContain('Review and save');
    expect(root.textContent).not.toContain('Add principal');
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="description"]')!.readOnly).toBe(true);
  });

  describe('a delegated manager (R-AUTHZ-025)', () => {
    /** lead-web, member of team-web, holds deploy, manage and read in web's team-web-publish; erin holds read, frank read and delete. */
    const asDelegate = () =>
      renderScreen(PolicyEditor, {
        inputs: { name: 'team-web-publish', project: 'web' },
        setup: (get) => {
          (get(SessionApi) as FakeSessionApi).meResult = {
            roles: [],
            capabilities: [],
            principals: ['user:lead-web', 'group:team-web'],
            projects: [{ key: 'web', role: 'developer' }],
            delegatedPolicies: [{ project: 'web', name: 'team-web-publish' }],
          };
          (get(PolicyApi) as FakePolicyApi).policies = [
            samplePolicy({
              project: 'web',
              entries: [
                { principal: 'group:team-web', actions: ['annotate', 'deploy', 'read'] },
                { principal: 'user:lead-web', actions: ['deploy', 'manage', 'read'] },
                { principal: 'user:erin', actions: ['read'] },
                { principal: 'user:frank', actions: ['delete', 'read'] },
              ],
            }),
          ];
        },
      });
    const entryOf = (root: HTMLElement, principal: string) =>
      [...root.querySelectorAll<HTMLElement>('fieldset.entry')].find((f) => text(f).includes(principal))!;
    const box = (entry: HTMLElement, action: string) =>
      [...entry.querySelectorAll('quader-checkbox')].find((c) => text(c) === action)!.querySelector('input')!;

    it('R-AUTHZ-025 changes the entries only: the description is read-only, Delete is gone, Review and save stays', async () => {
      const { root } = await asDelegate();
      expect(text(root)).toContain('You manage who is in this policy.');
      expect(root.querySelector<HTMLTextAreaElement>('textarea[name="description"]')!.readOnly).toBe(true);
      expect(root.textContent).not.toContain('Delete policy');
      expect(root.textContent).toContain('Add principal');
      expect(root.textContent).toContain('Review and save');
      expect(await seriousViolations(root)).toEqual([]);
    });

    it('R-AUTHZ-025 its own entries, manage and the actions it does not hold cannot change, each with its reason', async () => {
      const { root } = await asDelegate();
      expect(unavailableReason(box(entryOf(root, 'team-web'), 'read'))).toContain('Your own entry');
      expect(unavailableReason(box(entryOf(root, 'erin'), 'manage'))).toContain("Only the project's Owners");
      expect(unavailableReason(box(entryOf(root, 'erin'), 'delete'))).toContain('You do not hold delete');
      expect(unavailableReason(box(entryOf(root, 'erin'), 'deploy'))).toBeNull();
      const remove = (who: string) => buttonByText(entryOf(root, who), 'Remove entry');
      expect(unavailableReason(remove('erin'))).toBeNull();
      expect(unavailableReason(remove('frank'))).toContain('delete');
      expect(unavailableReason(remove('lead-web'))).toContain('Your own entry');
    });

    it("R-AUTHZ-025 the project's side bar offers its policies, and the list says which entries it manages", async () => {
      const { get } = await asDelegate();
      const routes = projectEntries('web', get(SessionStore)).flatMap((e) => (e.kind === 'group' ? e.items : [e])).map((i) => i.route);
      expect(routes).toContain('/projects/web/policies');
      expect(projectEntries('mobile', get(SessionStore)).flatMap((e) => (e.kind === 'group' ? e.items : [e])).map((i) => i.route)).not.toContain(
        '/projects/mobile/policies',
      );
      const list = await renderScreen(ProjectPolicies, {
        inputs: { project: 'web' },
        setup: (get) => {
          (get(SessionApi) as FakeSessionApi).meResult = {
            capabilities: [],
            principals: ['user:lead-web'],
            projects: [{ key: 'web', role: 'developer' }],
            delegatedPolicies: [{ project: 'web', name: 'team-web-publish' }],
          };
          (get(PolicyApi) as FakePolicyApi).policies = [samplePolicy({ project: 'web' })];
        },
      });
      expect(text(list.root.querySelector('tbody th')!)).toContain('You manage the entries');
    });

    it('R-AUTHZ-025 adds a person with read and deploy and saves with the loaded ETag', async () => {
      const { fixture, root, get } = await asDelegate();
      buttonByText(root, 'Add principal').click();
      await settle(fixture);
      const rows = root.querySelectorAll('fieldset.entry');
      await choosePrincipal(fixture, rows[rows.length - 1]!, 'Principal', 'bob', '@bob');
      const added = root.querySelectorAll<HTMLElement>('fieldset.entry')[rows.length - 1]!;
      // A delegate ticks the actions it holds: no preset is offered to it.
      expect(added.querySelectorAll('.entry-tools [role="group"] button')).toHaveLength(0);
      box(added, 'read').click();
      box(added, 'deploy').click();
      await settle(fixture);
      buttonByText(root, 'Review and save').click();
      await settle(fixture);
      await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-policy-diff-dialog') as HTMLElement, 'Save policy').click());
      expect((get(PolicyApi) as FakePolicyApi).calls).toEqual(['replace team-web-publish "3"']);
    });
  });

  it('R-AUTHZ-025 the help of manage in a project policy says it manages who is in the policy', async () => {
    const { root } = await renderScreen(PolicyEditor, {
      inputs: { name: 'team-web-publish', project: 'web' },
      setup: (get) => {
        (get(PolicyApi) as FakePolicyApi).policies = [samplePolicy({ project: 'web' })];
      },
    });
    expect(text(root.querySelector('dl.help')!)).toContain('manage who is in this policy');
  });

  it('R-UI-005 an unknown policy is an error notice and the page still passes axe', async () => {
    const { root } = await renderScreen(PolicyEditor, { inputs: { name: 'nope' } });
    expect(root.querySelector('[role="alert"]')).toBeTruthy();
    expect(await seriousViolations(root)).toEqual([]);
  });
});
