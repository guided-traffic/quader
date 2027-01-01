import { vi } from 'vitest';
import { CiAccountsApi } from '../../api/ci-accounts-api';
import { FakeCiAccountsApi, renewOffer, sampleAccount } from '../../api/testing/fakes-ci-accounts';
import { BrowserNavigation } from '../../core/browser-navigation';
import { buttonByText, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { seriousViolations } from '../../testing/axe';
import { ConnectedAccounts } from './connected-accounts';
import { UserCiAccounts } from '../users/user-ci-accounts';
import { ProviderList } from '../ci/provider-list';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const fake = (get: <A>(token: abstract new (...args: never[]) => A) => A): FakeCiAccountsApi => get(CiAccountsApi) as FakeCiAccountsApi;

describe('Connected accounts (R-UI-280)', () => {
  it('R-UI-280 a row says the provider, the login, how it was connected, what Quader may do and that this sign-in holds the access', async () => {
    const { root } = await renderScreen(ConnectedAccounts);
    const t = text(root);
    for (const want of ['GitHub', 'octo-alice', 'Authorized app', 'Read repositories, branches and workflows', 'Active', 'until']) {
      expect(t).toContain(want);
    }
    // The public host of a kind says nothing the name does not; a self-hosted instance's address stands under its name.
    expect(t).not.toContain('github.com');
    expect(t).toContain('code.example.com');
    // An app connects through the provider and returns here; a provider without one takes a pasted token.
    expect(root.querySelector('[data-testid="connect-app"]')?.textContent?.replace(/\s+/g, ' ')).toContain('Connect GitHub');
    expect(root.querySelector('[data-testid="connect-token"]')?.textContent?.replace(/\s+/g, ' ')).toContain('Connect Forgejo');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-047 Connect reads the address when it is pressed, so a page open since before a new sign-in starts with the key of this session', async () => {
    const assign = vi.fn();
    const { root, get, fixture } = await renderScreen(ConnectedAccounts, {
      providers: [{ provide: BrowserNavigation, useValue: { assign, current: () => '/ui/en/user-settings/connected-accounts' } }],
    });
    renewOffer(fake(get));
    (root.querySelector('[data-testid="connect-app"]') as HTMLElement).click();
    await settle(fixture);
    expect(assign.mock.calls).toEqual([['/auth/connect/github/start?key=of-the-new-session&return_to=%2Fui%2Fuser-settings%2Fconnected-accounts']]);
  });

  it('R-UI-280 the empty state says so and still offers the providers', async () => {
    const { root } = await renderScreen(ConnectedAccounts, { setup: (get) => (fake(get).accounts = []) });
    expect(text(root)).toContain('No connected accounts.');
    expect(root.querySelector('[data-testid="connect-app"]')).not.toBeNull();
  });

  it('R-UI-280 an account without access in this sign-in connects when the user browses', async () => {
    const { root } = await renderScreen(ConnectedAccounts, { setup: (get) => (fake(get).accounts = [sampleAccount({ activeUntil: null })]) });
    expect(text(root)).toContain('Connects when you browse');
  });

  it('R-AUTH-047 Disconnect says what happens and disconnects; a pasted token links the provider page', async () => {
    const { root, get, fixture } = await renderScreen(ConnectedAccounts, {
      setup: (g) => (fake(g).accounts = [sampleAccount(), sampleAccount({ id: '00000000-0000-7000-8000-0000000000a3', how: 'token', kind: 'forgejo', login: 'alice-fj', revocable: false, revokePage: 'https://code.example.com/user/settings/applications' })]),
    });
    buttonByText(root, 'Disconnect alice-fj').click();
    await settle(fixture);
    expect(text(overlay())).toContain('The token stays valid at the provider');
    expect(overlay().querySelector('a')?.getAttribute('href')).toBe('https://code.example.com/user/settings/applications');
    buttonByText(overlay(), 'Cancel').click();
    await settle(fixture);
    buttonByText(root, 'Disconnect octo-alice').click();
    await settle(fixture);
    expect(text(overlay())).toContain('The access of this sign-in is also revoked at GitHub now.');
    buttonByText(overlay(), 'Disconnect').click();
    await settle(fixture);
    expect(fake(get).calls).toEqual(['disconnect 00000000-0000-7000-8000-0000000000a1']);
    expect(text(root)).not.toContain('octo-alice');
  });

  it('R-AUTH-047 a pasted token is sent once and the field is a password field', async () => {
    const { root, get, fixture } = await renderScreen(ConnectedAccounts);
    (root.querySelector('[data-testid="connect-token"]') as HTMLButtonElement).click();
    await settle(fixture);
    expect(overlay().querySelector<HTMLInputElement>('input[name="token"]')?.type).toBe('password');
    typeInto(overlay(), 'Token', 'forge-token');
    await settle(fixture);
    buttonByText(overlay(), 'Connect').click();
    await settle(fixture);
    expect(fake(get).calls).toEqual(['paste forge 11']);
    expect(text(root)).toContain('alice-fj');
  });

  it('R-UI-280 the administrator sees a user\'s accounts without a token and disconnects them', async () => {
    const { root, get, fixture } = await renderScreen(UserCiAccounts, { inputs: { username: 'alice' } });
    const t = text(root);
    expect(t).toContain('octo-alice');
    expect(t).not.toContain('until');
    buttonByText(root, 'Disconnect octo-alice').click();
    await settle(fixture);
    expect(text(overlay())).toContain('Nothing is revoked at the provider');
    buttonByText(overlay(), 'Disconnect').click();
    await settle(fixture);
    expect(fake(get).calls).toContain('disconnect alice 00000000-0000-7000-8000-0000000000a1');
  });

  it('R-CI-037 the provider connections are read-only with their callback URL', async () => {
    const { root } = await renderScreen(ProviderList);
    const t = text(root);
    expect(t).toContain('https://quader.example.com/auth/connect/github/callback');
    expect(t).toContain('Helm configuration');
    expect(root.querySelector('input, select, textarea')).toBeNull();
  });
});
