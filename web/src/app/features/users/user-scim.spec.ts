import { IdentityApi, User } from '../../api/identity-api';
import { FakeIdentityApi } from '../../api/testing/access-fakes';
import { seriousViolations } from '../../testing/axe';
import { buttonByText, chipTexts, renderScreen, settle, text } from '../../testing/screen';
import { GroupList } from '../groups/group-list';
import { UserDetail } from './user-detail';
import { UserList } from './user-list';

/** The fake's user bob as one SCIM provisions, with the state given. */
function scimBob(over: Partial<User> = {}) {
  return {
    inputs: { username: 'bob' },
    setup: (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
      const api = get(IdentityApi) as FakeIdentityApi;
      api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, origin: 'scim' as const, ...over } : u));
    },
  };
}

const openAdvanced = async (root: HTMLElement, fixture: { detectChanges(): void; whenStable(): Promise<unknown> }): Promise<HTMLElement> => {
  const sections = [...root.querySelectorAll<HTMLElement>('quader-disclosure')];
  const advanced = sections.find((s) => text(s.querySelector('button[aria-expanded]')!).includes('Advanced'))!;
  advanced.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
  await settle(fixture as never);
  return advanced;
};

describe('A user SCIM provisions (R-UI-024, R-AUTH-039)', () => {
  it('R-UI-024 says so at the top; name, display name and email are read-only with no Save changes; the external flag stays', async () => {
    const { root } = await renderScreen(UserDetail, scimBob({ status: 'active', disabledReason: null }));
    expect(text(root.querySelector('[data-testid="user-scim-note"]')!)).toContain(
      'This user is managed by SCIM: the identity provider sets its name, display name and email. You can still disable and delete it here.',
    );
    for (const name of ['displayName', 'email']) {
      expect(root.querySelector<HTMLInputElement>(`input[name="${name}"]`)!.readOnly).toBe(true);
    }
    expect(text(root)).not.toContain('replaced at the user\'s next sign-in');
    const forms = [...root.querySelectorAll('form')];
    expect(forms[0]!.querySelector('button[type="submit"]')).toBeNull();
    // SCIM never writes the external flag (R-AUTH-044): it stays the administrator's, with its own save.
    expect(root.querySelector<HTMLInputElement>('quader-checkbox input')!.disabled).toBe(false);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-024 Disable and Delete stay for an active SCIM user', async () => {
    const { root, fixture, get } = await renderScreen(UserDetail, scimBob({ status: 'active', disabledReason: null }));
    const advanced = await openAdvanced(root, fixture);
    expect((buttonByText(advanced, 'Disable') as HTMLButtonElement).disabled).toBe(false);
    expect((buttonByText(advanced, 'Delete') as HTMLButtonElement).disabled).toBe(false);
    buttonByText(advanced, 'Disable').click();
    await settle(fixture);
    const confirm = document.querySelector('.cdk-overlay-container quader-confirm-dialog') as HTMLElement;
    buttonByText(confirm, 'Disable').click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('disableUser bob revokeTokens=true');
  });

  it('R-UI-024 R-AUTH-039 a user SCIM disabled offers no Enable and says who enables it', async () => {
    const { root, fixture } = await renderScreen(UserDetail, scimBob({ status: 'disabled', disabledReason: 'scim' }));
    const advanced = await openAdvanced(root, fixture);
    expect([...advanced.querySelectorAll('button')].map((b) => text(b))).not.toContain('Enable');
    expect(text(advanced.querySelector('[data-testid="user-scim-enable"]')!)).toBe('The identity provider enables this user again.');
    expect((buttonByText(advanced, 'Delete') as HTMLButtonElement).disabled).toBe(false);
  });

  it('R-UI-024 R-AUTH-039 a SCIM user an administrator disabled is enabled here, since SCIM never lifts that disable', async () => {
    const { root, fixture, get } = await renderScreen(UserDetail, scimBob({ status: 'disabled', disabledReason: 'admin' }));
    const advanced = await openAdvanced(root, fixture);
    expect(advanced.querySelector('[data-testid="user-scim-enable"]')).toBeNull();
    buttonByText(advanced, 'Enable').click();
    await settle(fixture);
    expect((get(IdentityApi) as FakeIdentityApi).calls).toContain('enableUser bob');
  });

  it('R-UI-024 a user of another origin keeps its fields, its note on the identity provider and no SCIM note', async () => {
    const { root } = await renderScreen(UserDetail, { inputs: { username: 'bob' } });
    expect(root.querySelector('[data-testid="user-scim-note"]')).toBeNull();
    expect(root.querySelector<HTMLInputElement>('input[name="email"]')!.readOnly).toBe(false);
    expect(text(root)).toContain('replaced at the user\'s next sign-in');
  });
});

describe('The lists of users and groups opened with an origin (R-UI-024, R-UI-025)', () => {
  it('R-UI-024 /admin/users?origin=scim opens filtered by the origin, its chip shown', async () => {
    const { root } = await renderScreen(UserList, {
      inputs: { origin: 'scim' },
      setup: (get) => {
        const api = get(IdentityApi) as FakeIdentityApi;
        api.userList = api.userList.map((u) => (u.username === 'bob' ? { ...u, origin: 'scim' as const } : u));
      },
    });
    expect([...root.querySelectorAll('tbody tr')].map((r) => text(r.querySelector('th, td')!))).toEqual([expect.stringContaining('bob')]);
    expect(chipTexts(root)).toEqual(['Origin: SCIM']);
  });

  it('R-UI-025 /admin/groups?origin=scim opens filtered; an origin the drawer does not offer is ignored', async () => {
    const scim = await renderScreen(GroupList, { inputs: { origin: 'scim' } });
    expect([...scim.root.querySelectorAll('tbody tr')].map((r) => text(r))).toEqual([expect.stringContaining('scim-sales')]);
    const odd = await renderScreen(GroupList, { inputs: { origin: 'nonsense' } });
    expect(chipTexts(odd.root)).toEqual([]);
    expect(odd.root.querySelectorAll('tbody tr').length).toBeGreaterThan(1);
  });
});
