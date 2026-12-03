import { TestBed } from '@angular/core/testing';
import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, sampleUser } from '../../api/testing/access-fakes';
import { GroupDetail } from '../groups/group-detail';
import { QuaderDialog } from '../../shared/ui/dialog';
import { seriousViolations } from '../../testing/axe';
import { button, buttonByText, helpSigns, openFilters, renderScreen, settle, text, typeInto, chipTexts } from '../../testing/screen';
import { UserCreateDialog } from './user-create-dialog';
import { UserDetail } from './user-detail';
import { UserList } from './user-list';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

const externalBox = (root: ParentNode): HTMLInputElement =>
  [...root.querySelectorAll<HTMLInputElement>('quader-checkbox input')].find((i) => i.labels?.[0]?.textContent?.includes('External user'))!;

describe('The external flag of a user (R-UI-056)', () => {
  it('R-UI-056 the user page has the checkbox External user with its sentence and its own save, and passes axe', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const box = externalBox(root);
    expect(box.checked).toBe(false);
    // What the flag means is the help of its box (R-UI-267), not a paragraph under it.
    expect(helpSigns(box.closest('quader-checkbox')!)).toEqual([
      [
        'About External user',
        'Sees only the projects it is a member of, what a policy grants it, and what is public. Internal projects and repositories stay hidden.',
      ],
    ]);
    const save = () => button(root, /Save changes\s+\(external user\)/);
    expect(save().disabled).toBe(true);
    box.click();
    await settle(fixture);
    expect(save().disabled).toBe(false);
    save().click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('updateUser alice {"external":true}');
    expect(api.userList.find((u) => u.username === 'alice')?.external).toBe(true);
    expect(save().disabled).toBe(true);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-056 the break-glass account shows it disabled with the reason', async () => {
    const { fixture, root } = await renderScreen(UserDetail, {
      inputs: { username: 'admin' },
      // without tokens:read the Tokens section is not created: the page of a user without Advanced actions reads the section's offersRevokeAll before its input is set (finding)
      capabilities: ['identities:read', 'identities:write'],
      setup: (get) => {
        (get(IdentityApi) as FakeIdentityApi).userList = [sampleUser({ username: 'admin', origin: 'system' })];
      },
    });
    await settle(fixture);
    // R-UI-270: the box stays, greyed out, its reason its tooltip; no line under it says it again (Q-UI-1654).
    expect(externalBox(root).getAttribute('aria-disabled')).toBe('true');
    expect(document.getElementById(externalBox(root).getAttribute('aria-describedby')!)?.textContent).toBe('The local administrator is never external.');
    expect(text(root)).not.toContain('The local administrator is never external.');
  });

  it('R-UI-056 without identities:write the flag is shown but cannot be changed', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'alice' }, capabilities: ['identities:read'] });
    expect(externalBox(root).disabled).toBe(true);
    expect(() => button(root, /Save changes\s+\(external user\)/)).toThrow();
  });

  it('R-UI-056 the list shows the badge External next to an external user, says why, and filters by it', async () => {
    const { fixture, root } = await renderScreen(UserList, {
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, external: true } : u));
      },
    });
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows.map((r) => r.querySelector('.badge')?.textContent?.trim() ?? null)).toEqual([null, 'External']);
    const badge = rows[1]!.querySelector('.badge')!;
    expect(document.getElementById(badge.getAttribute('aria-describedby')!)?.textContent).toBe('Set on the person');

    const drawer = await openFilters(fixture, root);
    const select = drawer.querySelector<HTMLSelectElement>('select[name="external"]')!;
    select.value = 'true';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    buttonByText(drawer, 'Apply filters').click();
    await settle(fixture);
    expect(chipTexts(root)).toEqual(['External: External users']);
    expect([...root.querySelectorAll('tbody tr th a')].map((a) => text(a))).toEqual(['Bob Example']);
  });

  it('R-UI-056 New user has the checkbox, unticked as every new user starts, and sends the flag when ticked', async () => {
    const r = await renderScreen(UserList);
    const create = async (name: string, tick: boolean): Promise<void> => {
      TestBed.inject(QuaderDialog).open(UserCreateDialog, { maxWidth: '36rem' });
      await settle(r.fixture);
      const dialog = overlay().querySelector('quader-user-create-dialog') as HTMLElement;
      expect(externalBox(dialog).checked).toBe(false);
      expect(helpSigns(dialog).map(([n]) => n)).toEqual(['About External user']);
      if (tick) externalBox(dialog).click();
      typeInto(dialog, 'User name', name);
      await settle(r.fixture);
      buttonByText(dialog, 'Create user').click();
      await settle(r.fixture);
    };
    await create('erin', true);
    await create('fred', false);
    const api = r.get(IdentityApi) as FakeIdentityApi;
    expect(api.userList.find((u) => u.username === 'erin')?.external).toBe(true);
    expect(api.userList.find((u) => u.username === 'fred')?.external).toBe(false);
  });

  it('R-AUTH-044 the user page names the groups that make the user external, beside its own flag', async () => {
    const marked = (get: <A>(token: abstract new (...args: never[]) => A) => A): void => {
      const api = get(IdentityApi) as FakeIdentityApi;
      api.groupList = api.groupList.map((g) => (g.name === 'platform' ? { ...g, membersExternal: true } : g));
    };
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'alice' }, setup: marked });
    // Flag off, in a marked group: the box is unticked, the line names the group with its link.
    expect(externalBox(root).checked).toBe(false);
    const line = root.querySelector('[data-testid="user-external-groups"]')!;
    expect(text(line)).toContain('External as a member of platform.');
    expect(line.querySelector('a')?.getAttribute('href')).toBe('/admin/groups/platform');

    // Own flag set, in no marked group: the box is ticked and no line.
    const own = await renderScreen(UserDetail, {
      inputs: { username: 'alice' },
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'alice' ? { ...u, external: true } : u));
      },
    });
    expect(externalBox(own.root).checked).toBe(true);
    expect(own.root.querySelector('[data-testid="user-external-groups"]')).toBeNull();
  });

  it('R-AUTH-044 the list says both reasons when the flag is set and a group marks the user', async () => {
    const { root } = await renderScreen(UserList, {
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.groupList = api.groupList.map((g) => (g.name === 'platform' ? { ...g, membersExternal: true } : g));
        api.userList = api.userList.map((u) => (u.username === 'alice' ? { ...u, external: true } : u));
      },
    });
    const badge = root.querySelector('tbody tr .badge')!;
    expect(document.getElementById(badge.getAttribute('aria-describedby')!)?.textContent).toBe('Set on the person and by the groups platform');
  });
});

describe('A group marks its members external (R-AUTH-044)', () => {
  const switchBox = (root: ParentNode): HTMLInputElement =>
    [...root.querySelectorAll<HTMLInputElement>('quader-checkbox input')].find((i) => i.labels?.[0]?.textContent?.includes('Members are external'))!;

  it('R-AUTH-044 the group page has the switch with its help and its own save, and passes axe', async () => {
    const { fixture, root, get } = await renderScreen(GroupDetail, { inputs: { name: 'platform' } });
    const box = switchBox(root);
    expect(box.checked).toBe(false);
    expect(helpSigns(box.closest('quader-checkbox')!).map(([n]) => n)).toEqual(['About Members are external']);
    const save = () => button(root, /Save changes\s+\(members are external\)/);
    expect(save().disabled).toBe(true);
    typeInto(root, 'Description', 'Partners');
    box.click();
    await settle(fixture);
    save().click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('updateGroup platform {"membersExternal":true}');
    expect(save().disabled).toBe(true);
    // The unsaved description stays: the switch's save sends and takes only the switch (Q-UI-222).
    expect(root.querySelector<HTMLInputElement>('input[name="description"]')!.value).toBe('Partners');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-044 a group SCIM owns takes the switch; without identities:write it cannot change', async () => {
    const scim = await renderScreen(GroupDetail, { inputs: { name: 'scim-sales' } });
    expect(switchBox(scim.root).disabled).toBe(false);
    expect(text(scim.root)).toContain('its name, description and members cannot be changed here');
    const reader = await renderScreen(GroupDetail, { inputs: { name: 'platform' }, capabilities: ['identities:read'] });
    expect(switchBox(reader.root).disabled).toBe(true);
    expect(() => button(reader.root, /Save changes\s+\(members are external\)/)).toThrow();
  });
});
