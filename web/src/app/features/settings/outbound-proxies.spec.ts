import { describe, expect, it } from 'vitest';
import { OutboundProxiesApi } from '../../api/outbound-proxies-api';
import { FakeOutboundProxiesApi, outboundProxy } from '../../api/testing/fakes-outbound-proxies';
import { Confirm, ConfirmData } from '../../shared/confirm-dialog';
import { ApiError } from '../../api/problem';
import { browserStorage, button, renderScreen, settle, text } from '../../testing/screen';
import { OutboundProxiesPage } from './outbound-proxies-page';
import { OutboundProxyEditor } from './outbound-proxy-editor';
import { draftOf, draftProblems, emptyDraft, inputOf, passwordAskedAgain, patchOf } from './outbound-proxy-model';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeOutboundProxiesApi => get(OutboundProxiesApi) as FakeOutboundProxiesApi;

function input(root: ParentNode, selector: string, value: string): void {
  const el = root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!;
  el.value = value;
  el.dispatchEvent(new Event('input'));
}

describe('The outbound proxies of the admin area (R-REPO-037)', () => {
  it('R-REPO-037 the draft writes a create, a patch of what changed, and asks for a sealed password again at another address', () => {
    const d = { ...emptyDraft(), name: 'corp', url: ' http://egress.corp.example:3128 ', password: 'pw', defaults: ['system' as const], bypass: 'A.example\n\na.example\n*.internal' };
    expect(inputOf(d)).toEqual({
      name: 'corp',
      proxyUrl: 'http://egress.corp.example:3128',
      password: { value: 'pw' },
      bypassHosts: ['a.example', '*.internal'],
      defaultScopes: ['system'],
    });
    const base = draftOf(outboundProxy());
    expect(patchOf(base, base)).toEqual({});
    expect(patchOf(base, { ...base, bypass: 'x.example' })).toEqual({ bypassHosts: ['x.example'] });
    expect(patchOf(base, { ...base, clearPassword: true })).toEqual({ password: null });
    expect(passwordAskedAgain(base, { ...base, url: ' http://Egress.corp.example:3128 ' })).toBe(false);
    for (const url of ['http://egress.corp.example:8080', 'https://egress.corp.example:3128', 'http://other.example:3128']) {
      expect(passwordAskedAgain(base, { ...base, url })).toBe(true);
    }
    expect(passwordAskedAgain(base, { ...base, url: 'http://other.example:3128', password: 'new' })).toBe(false);
    expect(draftProblems({ ...d, url: 'http://egress.corp.example' }, true).map((p) => p.kind)).toEqual(['url-port']);
    expect(draftProblems({ ...d, name: 'Corp', url: 'socks5://x:1' }, true).map((p) => p.kind)).toEqual(['name', 'url']);
  });

  it('R-REPO-037 lists every proxy with its address and what it is the default for, and offers New outbound proxy to a writer', async () => {
    const { root } = await renderScreen(OutboundProxiesPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) => fake(get).proxies.push(outboundProxy({ name: 'partner', proxyUrl: 'https://partner.example:8443', defaultScopes: [], repositories: ['web/npm'] })),
    });
    const rows = [...root.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('th, td')].map((c) => text(c)));
    expect(rows).toEqual([
      ['corp-egress', 'http://egress.corp.example:3128', 'Remote repositories', '0'],
      ['partner', 'https://partner.example:8443', 'None', '1'],
    ]);
    expect(text(root)).toContain('New outbound proxy');
    const reader = await renderScreen(OutboundProxiesPage, { capabilities: ['settings:read'] });
    expect(text(reader.root)).not.toContain('New outbound proxy');
  });

  it('R-REPO-037 creates a proxy after it refused an address without a port, and shows a second default of a scope refused whole', async () => {
    const { root, fixture, get } = await renderScreen(OutboundProxyEditor, { capabilities: ['settings:read', 'settings:write'] });
    input(root, 'input[name="name"]', 'partner');
    input(root, 'input[name="proxyUrl"]', 'http://partner.example');
    await settle(fixture);
    button(root, 'Create outbound proxy').click();
    await settle(fixture);
    expect(text(root.querySelector('quader-error-summary')!)).toContain("Enter the proxy's port, such as :3128.");
    expect(fake(get).calls.filter((c) => c.op === 'create')).toEqual([]);
    input(root, 'input[name="proxyUrl"]', 'http://partner.example:3128');
    input(root, 'input[name="password"]', 'pw');
    root.querySelector<HTMLInputElement>('input[data-scope="repositories"]')!.click();
    await settle(fixture);
    button(root, 'Create outbound proxy').click();
    await settle(fixture);
    expect(text(root)).toContain('The proxy corp-egress is the default already.');
    root.querySelector<HTMLInputElement>('input[data-scope="repositories"]')!.click();
    root.querySelector<HTMLInputElement>('input[data-scope="system"]')!.click();
    await settle(fixture);
    button(root, 'Create outbound proxy').click();
    await settle(fixture);
    expect(fake(get).calls.filter((c) => c.op === 'create').at(-1)!.body).toEqual({
      name: 'partner',
      proxyUrl: 'http://partner.example:3128',
      password: { value: 'pw' },
      bypassHosts: [],
      defaultScopes: ['system'],
    });
  });

  it('R-UI-042 R-UI-043 a save that needs a recent sign-in keeps the entries without a password, and the form is filled again after it', async () => {
    browserStorage.clear('session');
    const writer = { capabilities: ['settings:read', 'settings:write'] };
    const reauth = (): ApiError => new ApiError(401, { code: 'reauthentication_required' }, 'r');
    const kept = (): string => browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:')).map(([, v]) => v).join('\n');
    const { root, fixture, get } = await renderScreen(OutboundProxyEditor, writer);
    input(root, 'input[name="name"]', 'partner');
    input(root, 'input[name="proxyUrl"]', 'http://egress:hunter2@partner.example:3128');
    input(root, 'input[name="username"]', 'egress');
    input(root, 'input[name="password"]', 'correct horse');
    input(root, 'textarea[name="bypassHosts"]', '*.corp.example');
    root.querySelector<HTMLInputElement>('input[data-scope="system"]')!.click();
    await settle(fixture);
    fake(get).failure = reauth();
    button(root, 'Create outbound proxy').click();
    await settle(fixture);
    expect(kept()).toContain('partner');
    expect(kept()).not.toMatch(/correct horse|hunter2/);

    const again = await renderScreen(OutboundProxyEditor, writer);
    const value = (selector: string): string => again.root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!.value;
    expect(['input[name="name"]', 'input[name="proxyUrl"]', 'input[name="username"]', 'input[name="password"]', 'textarea[name="bypassHosts"]'].map(value)).toEqual([
      'partner',
      'http://partner.example:3128',
      'egress',
      '',
      '*.corp.example',
    ]);
    expect(again.root.querySelector<HTMLInputElement>('input[data-scope="system"]')!.checked).toBe(true);
    expect(again.root.querySelector('[data-testid="proxy-password-lost"]')).not.toBeNull();
    expect(kept()).toBe('');

    // A stored proxy: only what was changed is sent once the form is back.
    const edit = await renderScreen(OutboundProxyEditor, { ...writer, inputs: { name: 'corp-egress' } });
    input(edit.root, 'input[name="username"]', 'egress');
    await settle(edit.fixture);
    fake(edit.get).failure = reauth();
    button(edit.root, 'Save changes').click();
    await settle(edit.fixture);
    const back = await renderScreen(OutboundProxyEditor, { ...writer, inputs: { name: 'corp-egress' } });
    expect(back.root.querySelector('[data-testid="proxy-password-lost"]')).toBeNull();
    button(back.root, 'Save changes').click();
    await settle(back.fixture);
    expect(fake(back.get).calls.find((c) => c.op === 'update')!.body).toEqual({ username: 'egress' });
  });

  it('R-REPO-037 an edit sends what changed and keeps the stored password; a proxy a repository names is refused deletion with the repository', async () => {
    const { root, fixture, get } = await renderScreen(OutboundProxyEditor, {
      capabilities: ['settings:read', 'settings:write'],
      inputs: { name: 'corp-egress' },
      providers: [{ provide: Confirm, useValue: { ask: async (d: ConfirmData) => (d.title ? { checked: false } : null) } }],
      setup: (get) => {
        fake(get).proxies = [outboundProxy({ repositories: ['web/npm'] })];
      },
    });
    expect(text(root.querySelector('[data-testid="proxy-used-by"]')!)).toBe('web/npm');
    expect(text(root)).toContain('A password is stored. Type a new one to replace it.');
    input(root, 'input[name="username"]', 'egress');
    await settle(fixture);
    button(root, 'Save changes').click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'update')!.body).toEqual({ username: 'egress' });

    const del = await renderScreen(OutboundProxyEditor, {
      capabilities: ['settings:read', 'settings:write'],
      inputs: { name: 'corp-egress' },
      providers: [{ provide: Confirm, useValue: { ask: async (d: ConfirmData) => (d.title ? { checked: false } : null) } }],
      setup: (get) => {
        fake(get).proxies = [outboundProxy({ repositories: ['web/npm'] })];
      },
    });
    button(del.root, 'Delete').click();
    await settle(del.fixture);
    expect(text(del.root)).toContain('Remote repositories name the proxy: web/npm.');
  });
});
