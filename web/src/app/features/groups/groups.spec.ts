import { PolicyApi } from '../../api/authz-api';
import { IdentityApi } from '../../api/identity-api';
import { ApiError } from '../../api/problem';
import { SearchApi } from '../../api/search-api';
import { FakeIdentityApi } from '../../api/testing/access-fakes';
import { FakeSearchApi } from '../../api/testing/fakes-search';
import { buttonByText, choosePrincipal, principalSearchAnswered, renderScreen, settle, text, typeInto, waitUntil } from '../../testing/screen';
import { seriousViolations } from '../../testing/axe';
import { GroupDetail } from './group-detail';
import { GroupList } from './group-list';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

describe('Groups (R-UI-025)', () => {
  it('R-UI-025 lists name, description, origin and member count, and passes axe', async () => {
    const { root } = await renderScreen(GroupList);
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(3);
    // The list is sorted by name (the API's default order), so team-web comes last.
    expect(text(rows[2]!)).toContain('team-web');
    expect(text(rows[2]!)).toContain('Identity provider');
    expect(text(rows[2]!)).toContain('2');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-025 creates a group with an idempotency key', async () => {
    const { fixture, root, get } = await renderScreen(GroupList);
    buttonByText(root, 'New group').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-group-create-dialog') as HTMLElement;
    typeInto(dialog, 'Name', 'ops');
    buttonByText(dialog, 'Create group').click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('createGroup ops');
    expect(api.keys).toHaveLength(1);
  });

  it('R-UI-025 R-UI-150 R-UI-152 adding a manual member chosen from the search lists it with the source manual', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    await choosePrincipal(fixture, root, 'Add a member', 'sam', '@sam');
    buttonByText(root, 'Add').click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('changeGroupMembers platform +sam -');
    const row = [...root.querySelectorAll('tbody tr')].find((r) => text(r).startsWith('sam'));
    expect(row).toBeTruthy();
    expect(text(row!)).toContain('Manual');
  });

  it('R-UI-150 a group offers no local administrator as a member, and the field says that it joins no group', async () => {
    const { fixture, root } = await renderScreen(GroupDetail, {
      inputs: { name: 'platform' },
      setup: (get) => {
        (get(SearchApi) as FakeSearchApi).users = [
          { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a21', username: 'admin', displayName: null, origin: 'system', disabled: false, avatarUrl: null },
        ];
      },
    });
    typeInto(root, 'Add a member', 'adm');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(root.querySelectorAll('quader-principal-field [role="option"]')).toHaveLength(0);
    expect(text(root)).toContain('Nobody matches “adm”.');
    expect(text(root)).toContain('A user or a service account: type its name. The local administrator joins no group.');
  });

  it('R-UI-151 a member row shows the avatar, the name and the username; a service account its icon and its kind', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'team-web' } });
    const rows = [...root.querySelectorAll<HTMLElement>('quader-disclosure tbody tr')];
    const alice = rows.find((r) => text(r).startsWith('alice'))!;
    expect(alice.querySelector('th > .person-line quader-avatar')).not.toBeNull();
    expect(text(alice.querySelector('th')!)).toContain('@alice');
    const bot = rows.find((r) => text(r).includes('ci-bot'))!;
    expect(bot.querySelector('th > .person-line .material-icons')?.textContent).toBe('smart_toy');
    expect(text(bot.querySelector('th')!)).toContain('Service account');
  });

  it('R-UI-025 only manual members can be removed', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'team-web' } });
    const rows = [...root.querySelectorAll('quader-disclosure tbody tr')];
    expect(rows).toHaveLength(2);
    const provider = rows.find((r) => text(r).startsWith('alice'))!;
    const mixed = rows.find((r) => text(r).includes('ci-bot'))!;
    expect(provider.querySelector('button')).toBeNull();
    expect(mixed.querySelector('button')).toBeTruthy();
    // Remove is a direct child of its cell in a table.data, which the shared rule centres on the row's first line (R-UI-145, Q-UI-562).
    expect(mixed.querySelector('table.data tbody td.actions > button.btn') ?? mixed.closest('table.data')!.querySelector('tbody td.actions > button.btn')).toBeTruthy();
  });

  it('R-UI-025 a SCIM group is read-only and says why', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'scim-sales' } });
    expect(text(root)).toContain('managed by SCIM');
    // R-UI-267 Q-UI-1661: where the group comes from is a standing fact, muted, never a line in the warning colour.
    const note = root.querySelector('[data-testid="group-scim-note"]')!;
    expect(note.classList).toContain('muted');
    expect(note.classList).not.toContain('warn');
    // The one save left is the switch that marks the members external, which every group takes (R-AUTH-044).
    expect([...root.querySelectorAll('button')].filter((b) => b.textContent?.includes('Save changes')).map((b) => text(b))).toEqual([
      'Save changes (members are external)',
    ]);
    expect(root.textContent).not.toContain('Add a member');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-025 a detached group says the provider no longer fills it and attaches again with syncDetached false', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, { inputs: { name: 'team-web' } });
    expect(text(root)).toContain('no longer fills this group');
    expect(await seriousViolations(root)).toEqual([]);
    buttonByText(root, 'Attach to group synchronization again').click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('updateGroup team-web {"syncDetached":false}');
    expect(text(root)).not.toContain('no longer fills this group');
  });

  it('R-UI-025 an attached group shows no detached note and no attach action', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    expect(text(root)).not.toContain('no longer fills this group');
    expect(root.textContent).not.toContain('Attach to group synchronization again');
  });

  it('R-UI-025 shows the bound roles and the policies that name the group, both read only', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    expect(text(root)).toContain('repository-admin');
    expect(root.querySelector('a[href="/admin/roles"]')).toBeTruthy();
    expect(text(root)).toContain('Permission policies naming this group');
  });

  it('R-UI-270 R-AUTHZ-010 a group the Helm configuration binds: its role carries the mark, the name and Delete group are unavailable with the key', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, {
      inputs: { name: 'platform' },
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.groupList = api.groupList.map((g) => (g.name === 'platform' ? { ...g, declaredRoles: ['repository-admin'] } : g));
      },
    });
    const reason = (el: Element): string | undefined => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;
    expect(text(root.querySelector('[data-testid="group-role-declared"]')!)).toContain('Helm configuration');
    const name = root.querySelector<HTMLInputElement>('input[name="name"]')!;
    expect(name.getAttribute('aria-disabled')).toBe('true');
    expect(name.readOnly).toBe(true);
    expect(reason(name)).toBe('Its name is declared in config.authz.role_bindings of the Helm configuration: change it there.');
    const remove = buttonByText(root, 'Delete group');
    expect(remove.getAttribute('aria-disabled')).toBe('true');
    expect(reason(remove)).toBe('Declared in config.authz.role_bindings of the Helm configuration: remove it there first, then delete it here.');
    remove.click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls.filter((c) => c.startsWith('deleteGroup'))).toEqual([]);
    expect(document.querySelector('.cdk-overlay-container quader-confirm-dialog')).toBeNull();
  });

  it('R-UI-270 a group no role of the Helm configuration binds keeps its name field and Delete group as they are', async () => {
    const { root } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    expect(root.querySelector('[data-testid="group-role-declared"]')).toBeNull();
    expect(root.querySelector('input[name="name"]')!.getAttribute('aria-disabled')).toBeNull();
    expect(buttonByText(root, 'Delete group').getAttribute('aria-disabled')).toBeNull();
  });

  it('R-UI-216 a failed read of the policies naming the group says so in their place and reads them again, not hidden as none', async () => {
    const { root, fixture } = await renderScreen(GroupDetail, {
      inputs: { name: 'platform' },
      setup: (get) => {
        const policies = get(PolicyApi);
        const list = policies.list.bind(policies);
        policies.list = () => {
          policies.list = list;
          return async () => {
            throw new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/policies' } });
          };
        };
      },
    });
    expect(text(root)).not.toContain('Permission policies naming this group');
    const notice = root.querySelector<HTMLElement>('[data-testid="error-notice"]')!;
    expect(notice.textContent).toContain('/api/v1/policies');
    buttonByText(notice, 'Retry').click();
    await settle(fixture);
    expect(root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(text(root)).toContain('Permission policies naming this group');
  });

  it('R-UI-025 saves only the members that changed and passes axe', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    typeInto(root, 'Description', 'Platform and infra');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('updateGroup platform {"description":"Platform and infra"}');
    expect(api.ifMatch).toEqual(['"1"']);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-025 the group is edited in place: Save changes waits for a change, the origin is read-only, Delete is under Advanced', async () => {
    const { fixture, root } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    expect(root.querySelector('.settings > form')).toBeTruthy();
    const save = buttonByText(root, 'Save changes') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    typeInto(root, 'Description', 'Changed');
    await settle(fixture);
    expect(save.disabled).toBe(false);
    expect(root.querySelector<HTMLInputElement>('input[name="origin"]')!.readOnly).toBe(true);
    const advanced = [...root.querySelectorAll('quader-disclosure')].find((e) => text(e).includes('Advanced'))!;
    expect(text(advanced)).toContain('Delete group');
    expect(advanced.querySelector('button.btn-danger')).toBeTruthy();
  });

  it('R-UI-042 a 412 on a group PATCH opens the conflict dialog', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    (get(IdentityApi) as FakeIdentityApi).bumpRevision('group:platform');
    typeInto(root, 'Description', 'Platform and infra');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    expect(document.querySelector('.cdk-overlay-container quader-conflict-dialog')).toBeTruthy();
  });
});
