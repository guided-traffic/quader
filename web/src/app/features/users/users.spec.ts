import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, problem, sampleUser } from '../../api/testing/access-fakes';
import { SessionsApi } from '../../api/sessions-api';
import { FakeSessionsApi } from '../../api/testing/access-fakes';
import { seriousViolations } from '../../testing/axe';
import { answerOf, buttonByText, choosePrincipal, renderScreen, settle, text, typeInto, searchList } from '../../testing/screen';
import { UserDetail } from './user-detail';
import { UserList } from './user-list';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

describe('Users list (R-UI-024)', () => {
  it('R-UI-024 lists username, display name, email, origin, status and last sign-in, and passes axe', async () => {
    const { root } = await renderScreen(UserList);
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(2);
    expect(text(rows[0]!)).toContain('alice');
    expect(text(rows[0]!)).toContain('Identity provider');
    expect(text(rows[1]!)).toContain('Disabled');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-005 without identities:write "New user" is disabled and the reason is next to it', async () => {
    const { root } = await renderScreen(UserList, { capabilities: ['identities:read'] });
    const add = buttonByText(root, 'New user') as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    expect(add.getAttribute('aria-describedby')).toBe('needs-users');
    expect(text(root.querySelector('#needs-users')!)).toContain('needs the permission identities:write');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-API-010 a page shorter than the list asked for is read on until the cursor ends, with no Load more after it', async () => {
    const { root } = await renderScreen(UserList, {
      setup: (get) => ((get(IdentityApi) as FakeIdentityApi).pageSize = 1),
    });
    expect(root.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(root.textContent).not.toContain('Load more');
  });

  it('R-UI-024 R-UI-100 a search starts a new traversal', async () => {
    const { fixture, root } = await renderScreen(UserList);
    await searchList(fixture, root, 'bob');
    const rows = root.querySelectorAll('tbody tr');
    expect(rows).toHaveLength(1);
    expect(text(rows[0]!)).toContain('bob');
  });

  it('R-UI-024 "New user" pre-provisions a user with an idempotency key and has no password field', async () => {
    const { fixture, root, get } = await renderScreen(UserList);
    buttonByText(root, 'New user').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-user-create-dialog') as HTMLElement;
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    typeInto(dialog, 'User name', 'carol');
    typeInto(dialog, 'Email', 'carol@example.com');
    buttonByText(dialog, 'Create user').click();
    await settle(fixture);
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.calls).toContain('createUser carol');
    expect(api.keys[0]).toMatch(/^[0-9a-f-]{36}$/);
  });

  it('R-AUTH-016 the subject of the identity waits behind More options of a chosen provider, and a refused one opens it', async () => {
    const { fixture, root, get } = await renderScreen(UserList);
    buttonByText(root, 'New user').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-user-create-dialog') as HTMLElement;
    expect(dialog.querySelector('quader-disclosure')).toBeNull();
    const provider = dialog.querySelector<HTMLSelectElement>('select[name="provider"]')!;
    provider.value = 'corp';
    provider.dispatchEvent(new Event('change'));
    await settle(fixture);
    const more = buttonByText(dialog, 'More options');
    expect(more.getAttribute('aria-expanded')).toBe('false');
    typeInto(dialog, 'User name', 'carol');
    typeInto(dialog, 'Subject at the identity provider', ' 4711 ');
    const api = get(IdentityApi) as FakeIdentityApi;
    api.failure = problem(409, 'identity_already_linked', { errors: [{ pointer: '/identities/0/subject', code: 'invalid_value', reason: 'refused', problem: 'identity_already_linked' }] });
    buttonByText(dialog, 'Create user').click();
    await settle(fixture);
    expect(more.getAttribute('aria-expanded')).toBe('true');
    expect(text(dialog.querySelector('quader-disclosure .field-error')!)).toContain('already linked to another user');
    buttonByText(dialog, 'Create user').click();
    await settle(fixture);
    expect(api.created.at(-1)!.identities).toEqual([{ provider: 'corp', subject: '4711' }]);
  });

  it('R-UI-042 a refused create shows the field problem next to the field', async () => {
    const { fixture, root, get } = await renderScreen(UserList);
    (get(IdentityApi) as FakeIdentityApi).failure = problem(422, 'username_invalid', {
      errors: [{ pointer: '/username', code: 'invalid_value', reason: 'refused', problem: 'username_invalid' }],
    });
    buttonByText(root, 'New user').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-user-create-dialog') as HTMLElement;
    typeInto(dialog, 'User name', 'Bad Name');
    buttonByText(dialog, 'Create user').click();
    await settle(fixture);
    expect(text(dialog.querySelector('.field-error')!)).toContain('lower-case letters');
    expect(await seriousViolations(overlay())).toEqual([]);
  });
});

describe('User detail (R-UI-024)', () => {
  it('R-UI-024 shows attributes, identities, groups, roles, tokens and sessions, and passes axe', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const t = text(root);
    expect(root.querySelector<HTMLInputElement>('input[name="displayName"]')!.value).toBe('Alice Example');
    expect(t).toContain('corp');
    expect(t).toContain('team-web');
    expect(t).toContain('System roles');
    expect(t).toContain('Tokens');
    expect(t).toContain('Firefox 140');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-024 the user is one column: name and email edited in place, ID and origin read-only, Save changes waits for a change, Advanced last', async () => {
    const { fixture, root } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    expect(root.querySelector('.settings > .card')).toBeNull();
    const save = buttonByText(root, 'Save changes') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    typeInto(root, 'Email', 'alice@new.example');
    await settle(fixture);
    expect(save.disabled).toBe(false);
    expect(root.querySelector<HTMLInputElement>('input[name="id"]')!.readOnly).toBe(true);
    expect(root.querySelector<HTMLInputElement>('input[name="origin"]')!.readOnly).toBe(true);
    const headings = [...root.querySelectorAll('.toggle')].map((e) => text(e));
    expect(headings[headings.length - 1]).toMatch(/Advanced$/);
  });

  it('R-UI-024 R-AUTH-008 a missing group claim opens Groups with a notice: the provider, the reason in words, since when, and what clear does', async () => {
    const { root } = await renderScreen(UserDetail, {
      inputs: { username: 'alice' },
      setup: (g) => {
        const api = g(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) =>
          u.username === 'alice'
            ? { ...u, groupClaimMissing: { provider: 'corp', reason: 'overage', since: '2026-11-04T08:30:00Z', onMissingClaim: 'clear' } }
            : u,
        );
      },
    });
    const groups = [...root.querySelectorAll('quader-disclosure')].find((d) => text(d.querySelector('.heading')!).includes('Groups'))!;
    expect(groups.querySelector('.toggle')?.getAttribute('aria-expanded')).toBe('true');
    const notice = text(groups.querySelector('p[role="status"]')!);
    expect(notice).toMatch(/Since 0[34]\.11\.2026 \d\d:\d\d:00 \(\w{3}\.\)/);
    expect(notice).toContain('sign-ins through corp carry too many groups for the token');
    expect(notice).toContain('are removed at each of them');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-024 R-AUTH-008 with keep the notice says the synchronized groups are kept; without a missing claim Groups stays closed and silent', async () => {
    const keep = await renderScreen(UserDetail, {
      inputs: { username: 'alice' },
      setup: (g) => {
        const api = g(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) =>
          u.username === 'alice'
            ? { ...u, groupClaimMissing: { provider: 'corp', reason: 'absent', since: '2026-11-04T08:30:00Z', onMissingClaim: 'keep' } }
            : u,
        );
      },
    });
    const notice = text(keep.root.querySelector('quader-disclosure p[role="status"].warn')!);
    expect(notice).toContain('carry no group claim');
    expect(notice).toContain('are kept as they were');
    const plain = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const groups = [...plain.root.querySelectorAll('quader-disclosure')].find((d) => text(d.querySelector('.heading')!).includes('Groups'))!;
    // The field Add to group has a live region of its own; the notice is the warning.
    expect(groups.querySelector('p[role="status"].warn')).toBeNull();
    expect(groups.querySelector('.toggle')?.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-UI-005 the self-lockout guard disables disable and delete on the own account', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    expect((buttonByText(root, 'Disable') as HTMLButtonElement).disabled).toBe(true);
    expect((buttonByText(root, 'Delete') as HTMLButtonElement).disabled).toBe(true);
    expect(root.textContent).toContain('cannot disable or delete your own account');
  });

  it('R-UI-270 R-AUTHZ-010 a user the Helm configuration binds to a role keeps Delete, unavailable with the key; a click does nothing', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, {
      inputs: { username: 'bob' },
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, declaredRoles: ['auditor'] } : u));
      },
    });
    const reason = (el: Element): string | undefined => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;
    const remove = buttonByText(root, 'Delete');
    expect(remove.getAttribute('aria-disabled')).toBe('true');
    expect(reason(remove)).toBe('Declared in config.authz.role_bindings of the Helm configuration: remove it there first, then delete it here.');
    remove.click();
    await settle(fixture);
    expect(document.querySelector('.cdk-overlay-container quader-confirm-dialog')).toBeNull();
    expect((get(IdentityApi) as FakeIdentityApi).calls.filter((c) => c.startsWith('deleteUser'))).toEqual([]);
  });

  it('R-UI-024 identity-provider memberships are read only; a manual one can be removed', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const rows = [...root.querySelectorAll('quader-disclosure tbody tr')];
    const web = rows.find((r) => text(r).includes('team-web'))!;
    const platform = rows.find((r) => text(r).includes('platform'))!;
    expect(web.querySelector('button')).toBeNull();
    expect(text(web)).toContain('Identity provider');
    platform.querySelector('button')!.click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('changeUserGroups alice + -platform');
  });

  it('R-UI-150 R-UI-152 a group is added from the search and sent by its name', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    await choosePrincipal(fixture, root, 'Add to group', 'leads', 'web-leads');
    buttonByText(root.querySelector('form.toolbar') as HTMLElement, 'Add').click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('changeUserGroups alice +web-leads -');
  });

  it('R-UI-051 an administrator removes the avatar of another user after a confirmation; a user without one shows none to remove', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, {
      inputs: { username: 'bob' },
      setup: (g) => {
        const api = g(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, avatarUrl: `/api/v1/avatars/${'b'.repeat(64)}` } : u));
      },
    });
    expect(root.querySelector('dd quader-avatar img')?.getAttribute('src')).toBe(`/api/v1/avatars/${'b'.repeat(64)}`);
    buttonByText(root, 'Remove avatar').click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(confirm.textContent).toContain('Remove the avatar of this user?');
    expect((get(IdentityApi) as FakeIdentityApi).calls).not.toContain('removeUserAvatar bob');
    await answerOf(fixture, () => buttonByText(confirm, 'Remove avatar').click());
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('removeUserAvatar bob');
    expect(root.textContent).not.toContain('Remove avatar');
    expect(root.querySelector('dd quader-avatar img')?.getAttribute('src')).toMatch(/^data:image\/svg\+xml/);
  });

  it('R-UI-024 the break-glass account, read with tokens:read and no Advanced action, shows its tokens and no section Advanced', async () => {
    const { root } = await renderScreen(UserDetail, {
      inputs: { username: 'break-glass' },
      capabilities: ['identities:read', 'tokens:read'],
      setup: (g) => {
        const api = g(IdentityApi) as FakeIdentityApi;
        api.userList = [
          ...api.userList,
          sampleUser({ id: '00000000-0000-7000-8000-0000000000bb', username: 'break-glass', displayName: 'Break-glass', origin: 'system', identities: [] }),
        ];
      },
    });
    const headings = [...root.querySelectorAll('quader-disclosure .heading')].map((h) => text(h).replace('chevron_right', '').trim());
    expect(headings).toContain('Tokens');
    expect(headings).not.toContain('Advanced');
    expect(root.textContent).not.toContain('Revoke all tokens');
  });

  it('R-AUTH-014 the local administrator is named in the screen\'s language, not by its stored name, and carries no note of the identity provider', async () => {
    // The stored name of a row written before the product named the account so (R-AUTH-014): the screens never show it.
    const system = sampleUser({ id: '00000000-0000-7000-8000-0000000000bb', username: 'admin', displayName: 'Break-glass administrator', origin: 'system', identities: [] });
    const setup = (g: <A>(token: abstract new (...args: never[]) => A) => A) => {
      const api = g(IdentityApi) as FakeIdentityApi;
      api.userList = [...api.userList, system];
    };
    const list = await renderScreen(UserList, { capabilities: ['identities:read', 'identities:write'], setup });
    const link = [...list.root.querySelectorAll('a')].find((a) => a.getAttribute('href') === '/admin/users/admin')!;
    expect(text(link)).toBe('Local administrator');
    expect(text(list.root)).not.toContain('Break-glass administrator');

    const detail = await renderScreen(UserDetail, { inputs: { username: 'admin' }, capabilities: ['identities:read', 'identities:write'], setup });
    expect(detail.root.querySelector<HTMLInputElement>('input[name="displayName"]')!.value).toBe('Local administrator');
    expect(text(detail.root)).not.toContain('come from the identity provider');
    // Another user keeps the note.
    const bob = await renderScreen(UserDetail, { inputs: { username: 'bob' }, capabilities: ['identities:read', 'identities:write'] });
    expect(text(bob.root)).toContain('come from the identity provider');
  });

  it('R-UI-051 without identities:write the administrator screen offers no removal', async () => {
    const { root } = await renderScreen(UserDetail, {
      inputs: { username: 'bob' },
      capabilities: ['identities:read'],
      setup: (g) => {
        const api = g(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, avatarUrl: `/api/v1/avatars/${'b'.repeat(64)}` } : u));
      },
    });
    expect(root.textContent).not.toContain('Remove avatar');
  });

  it('R-UI-024 disabling asks whether to revoke the tokens and sends the answer', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    // Another user: the self guard does not apply.
    fixture.componentRef.setInput('username', 'bob');
    await settle(fixture);
    // bob is disabled in the fake: enable first, then disable with revoke.
    buttonByText(root, 'Enable').click();
    await settle(fixture);
    buttonByText(root, 'Disable').click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(confirm.textContent).toContain('Also revoke all tokens');
    await answerOf(fixture, () => buttonByText(confirm, 'Disable').click());
    const calls = (get(IdentityApi) as FakeIdentityApi).calls;
    expect(calls).toContain('enableUser bob');
    expect(calls).toContain('disableUser bob revokeTokens=true');
  });

  it('R-UI-024 revoking all of a user\'s tokens is a danger button in the page\'s one section Advanced, not beside the token list', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const heading = (d: Element): string => d.querySelector('.heading')?.textContent?.replace('chevron_right', '').trim() ?? '';
    const tokens = [...root.querySelectorAll('quader-disclosure')].find((d) => heading(d) === 'Tokens')!;
    expect([...tokens.querySelectorAll('button')].map((b) => b.textContent?.trim())).not.toContain('Revoke all tokens');
    const advanced = [...root.querySelectorAll('quader-disclosure')].filter((d) => heading(d) === 'Advanced');
    expect(advanced).toHaveLength(1);
    const revoke = [...advanced[0]!.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Revoke all tokens')!;
    expect(revoke.classList.contains('btn-danger')).toBe(true);
  });

  it('R-UI-024 the tokens are a quiet section like the page\'s other sections, open while the user holds a token', async () => {
    const { root, fixture } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    await settle(fixture);
    expect(root.querySelector('section.tokens, h2#user-tokens')).toBeNull();
    const tokens = [...root.querySelectorAll('quader-disclosure')].find((d) => d.querySelector('.heading')?.textContent?.includes('Tokens'))!;
    expect(tokens.querySelector('quader-token-table')).toBeTruthy();
    expect(tokens.querySelector('.toggle')?.getAttribute('aria-expanded')).toBe('true');
  });

  it('R-UI-024 revoking the user\'s last token leaves the section Tokens open with its empty line', async () => {
    const { root, fixture } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    await settle(fixture);
    const tokens = [...root.querySelectorAll('quader-disclosure')].find((d) => d.querySelector('.heading')?.textContent?.includes('Tokens'))!;
    const toggle = tokens.querySelector('.toggle')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    buttonByText(tokens, 'Revoke').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog') as HTMLElement, 'Revoke').click());
    expect(text(tokens)).toContain('No active tokens.');
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
  });

  it('R-UI-024 another user on the same page starts with the section Tokens closed when he holds none', async () => {
    const { root, fixture } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    await settle(fixture);
    const expanded = (): string | null | undefined =>
      [...root.querySelectorAll('quader-disclosure')]
        .find((d) => d.querySelector('.heading')?.textContent?.includes('Tokens'))
        ?.querySelector('.toggle')
        ?.getAttribute('aria-expanded');
    expect(expanded()).toBe('true');
    fixture.componentRef.setInput('username', 'bob');
    await settle(fixture);
    expect(expanded()).toBe('false');
  });

  it('R-UI-024 ends all sessions of a user after confirmation', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    buttonByText(root, 'End all sessions').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog') as HTMLElement, 'End sessions').click());
    expect((get(SessionsApi) as FakeSessionsApi).calls).toContain('endAllOfUser alice');
  });

  it('R-UI-024 a correction of the display name is a merge patch of that member only', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    typeInto(root, 'Display name', 'Alice B.');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('updateUser alice {"displayName":"Alice B."}');
  });

  it('R-API-012 a user PATCH sends If-Match with the ETag of the loaded record', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const api = get(IdentityApi) as FakeIdentityApi;
    expect(api.etagOf('user:alice')).toBe('"1"');
    typeInto(root, 'Display name', 'Alice B.');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    expect(api.ifMatch).toEqual(['"1"']);
    // The answer's ETag is the one for the next write.
    typeInto(root, 'Display name', 'Alice C.');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    expect(api.ifMatch).toEqual(['"1"', '"2"']);
  });

  it('R-UI-042 a 412 on a user PATCH opens the conflict dialog; Overwrite sends the patch with the ETag read now', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const api = get(IdentityApi) as FakeIdentityApi;
    api.bumpRevision('user:alice');
    typeInto(root, 'Display name', 'Alice B.');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-conflict-dialog') as HTMLElement;
    expect(dialog).toBeTruthy();
    expect(text(dialog)).toContain('Display name'); // the form's label, Q-UI-1210
    await answerOf(fixture, () => buttonByText(dialog, 'Overwrite').click());
    // The stale tag was refused (it never reached the guard's bump), then the tag read after the 412 went through.
    expect(api.ifMatch).toEqual(['"1"', '"2"']);
    expect(api.userList[0]!.displayName).toBe('Alice B.');
  });

  it('R-UI-042 "Reload" on the conflict dialog drops the draft and writes nothing', async () => {
    const { fixture, root, get } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const api = get(IdentityApi) as FakeIdentityApi;
    api.bumpRevision('user:alice');
    typeInto(root, 'Display name', 'Alice B.');
    await settle(fixture);
    buttonByText(root, 'Save changes').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-conflict-dialog') as HTMLElement, 'Reload (discard mine)').click());
    expect(api.userList[0]!.displayName).toBe('Alice Example');
    expect(api.ifMatch).toEqual(['"1"']);
  });

  it('R-UI-005 a user the caller may not see is an error notice, not a blank page', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'nobody' } });
    expect(root.querySelector('[role="alert"]')).toBeTruthy();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-024 an administrator without identities:write sees no edit controls', async () => {
    const { root } = await renderScreen(UserDetail, {
      inputs: { username: 'bob' },
      capabilities: ['identities:read'],
    });
    expect(root.textContent).not.toContain('Save changes');
    expect(root.textContent).not.toContain('Enable');
    expect(root.textContent).not.toContain('Add to group');
  });
});
