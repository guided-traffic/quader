import { Router } from '@angular/router';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { BrowserNavigation } from '../../core/browser-navigation';
import {
  FakeCliLoginApi,
  TERRAFORM_REDIRECT,
  cliLoginProblem,
  sampleDeviceLogin,
  sampleNpmLogin,
  sampleTerraformLogin,
} from '../../api/testing/fakes-cli-login';
import { CliLoginApi } from '../../api/cli-login-api';
import { TokensApi } from '../../api/tokens-api';
import { FakeTokensApi } from '../../api/testing/access-fakes';
import { formatTime } from '../../shared/time-format';
import { button, expectAccessible, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { CLI_LOGIN_REFRESH_MS, CliLoginPage, addressFamily, approvalOf, lifetimeOptions, loopbackRedirect } from './cli-login';
import { DeviceCodePage } from './device-code';

type Setup = (fake: FakeCliLoginApi, session: FakeSessionApi) => void;

async function approvalPage(publicId = 'pub-npm-1', setup: Setup = () => undefined) {
  const r = await renderScreen(CliLoginPage, {
    inputs: { publicId },
    setup: (get) => setup(get(CliLoginApi) as FakeCliLoginApi, get(SessionApi) as FakeSessionApi),
  });
  return { ...r, fake: r.get(CliLoginApi) as FakeCliLoginApi };
}

const facts = (root: HTMLElement): string => text(root.querySelector('[data-testid="cli-login-facts"]')!);
const state = (root: HTMLElement): string => text(root.querySelector('[data-testid="cli-login-state"]') ?? document.createElement('p'));

describe('the approval page of a command-line login (R-UI-004, R-AUTH-034, R-AUTH-036)', () => {
  it("R-UI-004 says what asks for a token of npm, and Approve sends the login's own offer", async () => {
    const { root, fixture, fake } = await approvalPage();
    expect(text(root.querySelector('h1')!)).toBe('Approve npm login');
    expect(facts(root)).toContain('https://quader.example.com/api/npm/web/npm-all/');
    expect(facts(root)).toContain('198.51.100.10');
    expect(facts(root)).toContain('npm/10.9.2 node/v22.12.0');
    expect(facts(root)).toContain(formatTime('2026-12-06T20:48:00Z'));
    expect(text(root.querySelector('[data-testid="cli-login-caution"]')!)).toContain('Approve only a login you started yourself just now');
    expect(root.querySelector('[data-testid="cli-login-address"]')).toBeNull();
    expect((root.querySelector('select') as HTMLSelectElement).value).toBe(String(30 * 86_400));
    await expectAccessible(root);

    button(root, 'Approve').click();
    await settle(fixture);
    expect(fake.calls.find((c) => c.op === 'approve')).toEqual({ op: 'approve', publicId: 'pub-npm-1', approval: {} });
    expect(state(root)).toBe('check_circleApproved. npm collects its token with its next request.');
    expect(root.querySelector('button')).toBeNull();
    expect(facts(root)).toContain('All your repository permissions, without administration');
    expect(facts(root)).toContain('30 days');

    fake.logins.set('pub-npm-1', { ...fake.logins.get('pub-npm-1')!, status: 'consumed' });
    await fixture.componentInstance['load']();
    await settle(fixture);
    expect(state(root)).toContain('npm has its token. You can close this tab.');
  });

  it("R-UI-004 narrows npm's token to its registry and to a shorter lifetime", async () => {
    const { root, fixture, fake } = await approvalPage();
    const registry = [...root.querySelectorAll('label.radio')].find((l) => text(l).startsWith('Only this registry'))!;
    expect(text(registry)).toBe('Only this registry: install and publish in web/npm-all');
    (registry.querySelector('input') as HTMLInputElement).click();
    typeInto(root, 'Lifetime', String(7 * 86_400));
    await settle(fixture);
    button(root, 'Approve').click();
    await settle(fixture);
    expect(fake.calls.find((c) => c.op === 'approve')?.approval).toEqual({
      ttlSeconds: 7 * 86_400,
      scope: { repositories: [{ repositories: ['web/npm-all'], actions: ['read', 'deploy'] }] },
    });
    expect(facts(root)).toContain('Repository grants: 1');
    expect(facts(root)).toContain('7 days');
  });

  it('R-UI-004 offers the login’s lifetime and the shorter presets below it, and says when the maximum cut it', async () => {
    expect(lifetimeOptions(30 * 86_400, 'en').map((o) => o.label)).toEqual(['30 days', '7 days', '1 day', '1 hour']);
    expect(lifetimeOptions(2 * 86_400, 'en').map((o) => o.label)).toEqual(['2 days', '1 day', '1 hour']);
    const { root } = await approvalPage('pub-npm-1', (fake) =>
      fake.logins.set('pub-npm-1', sampleNpmLogin({ token: { ...sampleNpmLogin().token, ttlSeconds: 2 * 86_400, ttlCapped: true } })),
    );
    expect(text(root)).toContain("The installation's maximum for personal tokens shortens it.");
  });

  it('R-AUTHZ-045 a device that asks to read a Debian repository by package is approved knowing that APT gets no index', async () => {
    const asked = { repositories: [{ repositories: ['it/deb-internal'], packages: { include: ['acme-*'] }, actions: ['read' as const] }] };
    const { root, fixture, get } = await approvalPage('pub-device-1', (f) =>
      f.logins.set('pub-device-1', sampleDeviceLogin({ token: { ...sampleDeviceLogin().token, scope: asked } })),
    );
    await settle(fixture);
    const tokens = get(TokensApi) as FakeTokensApi;
    expect(tokens.validated).toEqual([asked]);
    expect(text(root)).toContain('The access the tool asks for reads a Debian, RPM or Alpine repository by package: APT, dnf and apk would get no index');
    await expectAccessible(root);
  });

  it('R-UI-004 R-AUTH-036 a device shows its tool and code, and the approver declines the self-rotation it asked for', async () => {
    const { root, fixture, fake } = await approvalPage('pub-device-1', (f) => f.logins.set('pub-device-1', sampleDeviceLogin()));
    expect(text(root.querySelector('h1')!)).toBe('Approve command-line login');
    expect(facts(root)).toContain('release-script');
    expect(facts(root)).toContain('WDJB-MJHT');
    expect(root.querySelector('label.radio')).toBeNull();
    const rotate = [...root.querySelectorAll('quader-checkbox')].find((c) => text(c).includes('renew its token itself'))!;
    expect((rotate.querySelector('input') as HTMLInputElement).checked).toBe(true);
    (rotate.querySelector('input') as HTMLInputElement).click();
    await settle(fixture);
    button(root, 'Approve').click();
    await settle(fixture);
    expect(fake.calls.find((c) => c.op === 'approve')?.approval).toEqual({ selfRotatable: false });
    expect(state(root)).toContain('The tool collects its token with its next request.');
  });

  it('R-UI-004 R-AUTH-036 a Terraform login names its host and what its token reads, and Approve opens the loopback with the code', async () => {
    const { root, fixture, fake, get } = await approvalPage('pub-terraform-1', (f) => f.logins.set('pub-terraform-1', sampleTerraformLogin()));
    const assign = vi.spyOn(get(BrowserNavigation), 'assign').mockImplementation(() => undefined);
    expect(text(root.querySelector('h1')!)).toBe('Approve Terraform login');
    expect(facts(root)).toContain('tf-registry.example.com');
    expect(facts(root)).not.toContain('Firefox');
    expect(text(root)).toContain('Read every Terraform repository you can read');
    await expectAccessible(root);

    button(root, 'Approve').click();
    await settle(fixture);
    expect(fake.calls.find((c) => c.op === 'approve')).toEqual({ op: 'approve', publicId: 'pub-terraform-1', approval: {} });
    expect(assign).toHaveBeenCalledWith(TERRAFORM_REDIRECT);
    expect(text(root.querySelector('h1')!)).toBe('Terraform login');
  });

  it('R-UI-004 R-AUTH-036 a denied Terraform login opens nothing and says how to end the waiting client', async () => {
    const { root, fixture, get } = await approvalPage('pub-terraform-1', (f) => f.logins.set('pub-terraform-1', sampleTerraformLogin()));
    const assign = vi.spyOn(get(BrowserNavigation), 'assign').mockImplementation(() => undefined);
    button(root, 'Deny').click();
    await settle(fixture);
    expect(assign).not.toHaveBeenCalled();
    expect(state(root)).toBe('blockDenied. No token: stop the waiting terraform login or tofu login with Ctrl+C.');
  });

  it('R-AUTH-036 the page opens only a loopback address of a Terraform login', () => {
    expect(loopbackRedirect('http://localhost:10003/login?code=c&state=s')).toBe(true);
    expect(loopbackRedirect('http://127.0.0.1:10010/login?code=c')).toBe(true);
    expect(loopbackRedirect('http://[::1]:10000/login?code=c')).toBe(true);
    for (const bad of [undefined, '', 'https://localhost:10003/login', 'http://evil.example/login', 'http://localhost:10003/other', 'javascript:alert(1)']) {
      expect(loopbackRedirect(bad), String(bad)).toBe(false);
    }
  });

  it('R-UI-004 warns prominently when the browser connects from another address', async () => {
    const { root } = await approvalPage('pub-npm-1', (fake) =>
      fake.logins.set('pub-npm-1', sampleNpmLogin({ requestedAddress: '203.0.113.7', addressDiffers: true })),
    );
    expect(text(root.querySelector('[data-testid="cli-login-address"]')!)).toBe(
      'warning This login was started from 203.0.113.7, and your browser connects from 198.51.100.10. Approve it only if you started it ' +
        'yourself on another machine. If both are addresses of your own network, which goes out through several addresses, ask an ' +
        'administrator to list its address range as one network.',
    );
    expect(root.querySelector('[data-testid="cli-login-family"]')).toBeNull();
  });

  it('R-UI-004 says, without a warning, that a login was started over the other address family', async () => {
    const { root } = await approvalPage('pub-npm-1', (fake) =>
      fake.logins.set('pub-npm-1', sampleNpmLogin({ requestedAddress: '198.51.100.10', viewerAddress: '2001:db8::1', addressFamilyDiffers: true })),
    );
    expect(text(root.querySelector('[data-testid="cli-login-family"]')!)).toBe(
      'info This login was started over IPv4 from 198.51.100.10, and your browser connects over IPv6 from 2001:db8::1. That may be this ' +
        'machine or another one: the addresses do not tell. Approve it only if you started it yourself.',
    );
    expect(root.querySelector('[data-testid="cli-login-address"]')).toBeNull();
    // Once decided, the page says the decision, not where the login came from.
    const decided = await approvalPage('pub-npm-1', (fake) =>
      fake.logins.set('pub-npm-1', sampleNpmLogin({ status: 'approved', viewerAddress: '2001:db8::1', addressFamilyDiffers: true })),
    );
    expect(decided.root.querySelector('[data-testid="cli-login-family"]')).toBeNull();
  });

  it('R-UI-004 the family of an address: a dotted quad is IPv4, a mapped one too, a colon IPv6', () => {
    expect(addressFamily('198.51.100.10')).toBe('IPv4');
    expect(addressFamily('::ffff:198.51.100.10')).toBe('IPv4');
    expect(addressFamily('2001:db8::1')).toBe('IPv6');
    expect(addressFamily(null)).toBe('');
  });

  it('R-UI-004 Deny is final and says that npm gets no token; a login another person decided names them', async () => {
    const { root, fixture, fake } = await approvalPage();
    button(root, 'Deny').click();
    await settle(fixture);
    expect(fake.calls.at(-2)).toEqual({ op: 'deny', publicId: 'pub-npm-1' });
    expect(state(root)).toBe('blockDenied. npm gets no token.');

    const other = await approvalPage('pub-npm-1', (f) => f.logins.set('pub-npm-1', sampleNpmLogin({ status: 'consumed', decidedBy: 'bob' })));
    expect(state(other.root)).toBe('check_circleApproved by bob. npm has its token. You can close this tab.');
  });

  it('R-UI-004 R-AUTH-034 an address without an npm repository the viewer sees offers no approval, only to cancel the login', async () => {
    const { root, fixture, fake } = await approvalPage('pub-npm-1', (f) =>
      f.logins.set('pub-npm-1', sampleNpmLogin({ registryFound: false, addressDiffers: true })),
    );
    expect(text(root.querySelector('h1')!)).toBe('npm login');
    expect(facts(root)).toContain('https://quader.example.com/api/npm/web/npm-all/');
    expect(text(root.querySelector('[data-testid="cli-login-no-registry"]')!)).toBe(
      "warning This address names no npm repository you can see, so npm gets no token for it. Check the registry address in npm's " +
        'configuration and start the login again.',
    );
    expect(root.querySelector('form')).toBeNull();
    expect(root.querySelector('[data-testid="cli-login-address"]')).toBeNull();
    expect([...root.querySelectorAll('button')].map((b) => text(b))).toEqual(['Cancel the login']);
    await expectAccessible(root);

    button(root, 'Cancel the login').click();
    await settle(fixture);
    expect(fake.calls.some((c) => c.op === 'approve')).toBe(false);
    expect(fake.calls.at(-2)).toEqual({ op: 'deny', publicId: 'pub-npm-1' });
    expect(state(root)).toBe('blockDenied. npm gets no token.');
  });

  it('R-UI-004 a login decided in another tab answers 409, and the page shows its state with the answer', async () => {
    const { root, fixture, fake } = await approvalPage();
    fake.logins.set('pub-npm-1', sampleNpmLogin({ status: 'denied', decidedBy: 'alice' }));
    button(root, 'Approve').click();
    await settle(fixture);
    expect(state(root)).toBe('blockDenied. npm gets no token.');
    expect(text(root.querySelector('quader-error-notice')!)).toContain('rid-cli-409');
  });

  it('R-UI-004 R-UI-216 a login that is gone shows the server\'s answer with its request ID and no Retry', async () => {
    const { root } = await approvalPage('pub-unknown');
    const notice = root.querySelector('quader-error-notice')!;
    expect(text(notice)).toContain('rid-cli-404');
    expect(text(notice)).toContain('has expired or was decided and collected');
    expect([...notice.querySelectorAll('button')].some((b) => text(b) === 'Retry')).toBe(false);
    expect(text(root)).toContain('Start the login again in your terminal');
    expect(root.querySelector('form')).toBeNull();
  });

  it('R-UI-004 a decision that needs a recent sign-in shows the answer and leaves the login undecided', async () => {
    const { root, fixture, fake } = await approvalPage();
    fake.failure = cliLoginProblem(401, 'reauthentication_required', 'This action needs a recent sign-in.');
    button(root, 'Approve').click();
    await settle(fixture);
    expect(text(root.querySelector('quader-error-notice')!)).toContain('rid-cli-401');
    expect(button(root, 'Approve').disabled).toBe(false);
    expect(fake.logins.get('pub-npm-1')!.status).toBe('pending');
  });

  it('R-UI-004 R-AUTH-034 the local administrator sees the login and the reason, and no decision', async () => {
    const { root } = await approvalPage('pub-npm-1', (_fake, session) => {
      session.whoamiResult = {
        principal: { kind: 'break_glass', name: 'admin', id: '00000000-0000-0000-0000-000000000002' },
        credential: { type: 'session', tokenId: null, scope: null, expiresAt: null },
      };
    });
    expect(facts(root)).toContain('web/npm-all');
    expect(text(root.querySelector('[data-testid="cli-login-break-glass"]')!)).toContain('The local administrator holds no tokens');
    expect(root.querySelector('form')).toBeNull();
  });

  describe('read again while seen', () => {
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());

    it('R-UI-004 R-UI-213 a poll the address binding refused appears within 4 seconds without a reload, and an expired login becomes gone', async () => {
      const { root, fixture, fake } = await approvalPage();
      expect(root.querySelector('[data-testid="cli-login-refused"]')).toBeNull();
      fake.logins.set('pub-npm-1', sampleNpmLogin({ refusedPolls: { count: 2, lastAddress: '203.0.113.7', lastAt: '2026-12-06T20:40:00Z' } }));
      await vi.advanceTimersByTimeAsync(CLI_LOGIN_REFRESH_MS);
      await settle(fixture);
      const refused = text(root.querySelector('[data-testid="cli-login-refused"]')!);
      expect(refused).toContain(`Refused polls: 2, the last at ${formatTime('2026-12-06T20:40:00Z')}`);
      expect(refused).toContain('Quader refused to hand the token to a poll from 203.0.113.7, outside the network that started this login.');

      fake.logins.delete('pub-npm-1');
      await vi.advanceTimersByTimeAsync(CLI_LOGIN_REFRESH_MS);
      await settle(fixture);
      expect(text(root.querySelector('quader-error-notice')!)).toContain('rid-cli-404');
      const reads = fake.calls.filter((c) => c.op === 'record').length;
      await vi.advanceTimersByTimeAsync(CLI_LOGIN_REFRESH_MS * 5);
      expect(fake.calls.filter((c) => c.op === 'record').length).toBe(reads);
    });
  });

  it('R-UI-004 the body of an approval carries only what the approver narrowed', () => {
    const npm = sampleNpmLogin();
    expect(approvalOf(npm, { lifetime: npm.token.ttlSeconds, onlyRegistry: false, selfRotatable: false })).toEqual({});
    const device = sampleDeviceLogin();
    expect(approvalOf(device, { lifetime: 3_600, onlyRegistry: true, selfRotatable: true })).toEqual({ ttlSeconds: 3_600 });
  });
});

describe('the device page (R-UI-004, R-AUTH-036)', () => {
  async function devicePage(code?: string) {
    const r = await renderScreen(DeviceCodePage, { inputs: code ? { code } : {} });
    return { ...r, fake: r.get(CliLoginApi) as FakeCliLoginApi, router: r.get(Router) };
  }

  it("R-UI-004 fills the code from the address, sends it only on Continue, and opens the login's approval page", async () => {
    const { root, fixture, fake, router } = await devicePage('WDJB-MJHT');
    expect(text(root.querySelector('h1')!)).toBe('Sign in a command-line tool');
    expect((root.querySelector('input') as HTMLInputElement).value).toBe('WDJB-MJHT');
    expect(fake.calls).toEqual([]);
    await expectAccessible(root);
    button(root, 'Continue').click();
    await settle(fixture);
    expect(fake.calls).toEqual([{ op: 'verify', userCode: 'WDJB-MJHT' }]);
    expect(router.url).toBe('/cli-login/pub-device-1');
  });

  it('R-UI-004 R-UI-216 a wrong code is the sentence under the field with the answer; at the limit the 429 says until when', async () => {
    const { root, fixture, fake } = await devicePage();
    button(root, 'Continue').click();
    await settle(fixture);
    expect(text(root)).toContain('Enter the code the tool shows.');
    expect(fake.calls).toEqual([]);

    typeInto(root, 'Code', 'BBBB-CCCC');
    button(root, 'Continue').click();
    await settle(fixture);
    expect(text(root)).toContain('No login waits for this code. Compare it with the terminal, or start the login again if it expired.');
    expect(text(root.querySelector('quader-error-notice')!)).toContain('rid-cli-404');

    fake.failure = cliLoginProblem(429, 'rate_limited', 'Too many wrong user codes: wait until the window of 10m0s has passed, then type the code again.', 540);
    typeInto(root, 'Code', 'DDDD-FFFF');
    button(root, 'Continue').click();
    await settle(fixture);
    expect(text(root)).not.toContain('No login waits for this code');
    const notice = text(root.querySelector('quader-error-notice')!);
    expect(notice).toContain('rid-cli-429');
    expect(notice).toContain('540');
  });

  it('R-UI-004 the local administrator gets the reason instead of the field', async () => {
    const r = await renderScreen(DeviceCodePage, {
      setup: (get) => {
        (get(SessionApi) as FakeSessionApi).whoamiResult = {
          principal: { kind: 'break_glass', name: 'admin', id: '00000000-0000-0000-0000-000000000002' },
          credential: { type: 'session', tokenId: null, scope: null, expiresAt: null },
        };
      },
    });
    expect(r.root.querySelector('form')).toBeNull();
    expect(text(r.root.querySelector('[data-testid="device-break-glass"]')!)).toContain('The local administrator holds no tokens');
  });
});
