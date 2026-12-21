import { describe, expect, it } from 'vitest';
import { ClientCertificatesApi } from '../../api/client-certificates-api';
import { FakeClientCertificatesApi, clientCertificate } from '../../api/testing/fakes-client-certificates';
import { Confirm, ConfirmData } from '../../shared/confirm-dialog';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { ClientCertificatesEditor, hostsOf } from './client-certificates-editor';
import { ClientCertificatesPage, certificateValidity } from './client-certificates-page';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeClientCertificatesApi => get(ClientCertificatesApi) as FakeClientCertificatesApi;

function input(root: ParentNode, selector: string, value: string): void {
  const el = root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!;
  el.value = value;
  el.dispatchEvent(new Event('input'));
}

const DAY = 86_400_000;
const BUNDLE = '-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----\n';

describe('The client certificates of the admin area (R-REPO-034)', () => {
  it('R-REPO-034 a certificate is expired after its end and expiring within 14 days', () => {
    const now = Date.parse('2027-06-20T12:00:00Z');
    expect(certificateValidity(clientCertificate(), now)).toBe('soon');
    expect(certificateValidity(clientCertificate(), now + 30 * DAY)).toBe('expired');
    expect(certificateValidity(clientCertificate(), now - 60 * DAY)).toBe('ok');
  });

  it('R-REPO-034 lists every certificate by name with the end of its validity, and offers New client certificate to a writer', async () => {
    const { root } = await renderScreen(ClientCertificatesPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) => fake(get).certificates.push(clientCertificate({ name: 'old-partner', notAfter: '2020-01-01T00:00:00Z', repositories: ['web/npm'] })),
    });
    const rows = [...root.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('th, td')].map((c) => text(c)));
    expect(rows.map((r) => r[0])).toEqual(['partner-mtls', 'old-partner']);
    expect(rows[1]![1]).toContain('expired');
    expect(rows[1]![2]).toBe('1');
    expect(text(root)).toContain('New client certificate');
    expect(text(root)).not.toContain('3f3f3f');
    await expectAccessible(root);
    const reader = await renderScreen(ClientCertificatesPage, { capabilities: ['settings:read'] });
    expect(text(reader.root)).not.toContain('New client certificate');
  });

  it('R-REPO-034 the hosts field takes one host or pattern per line, in lower case, each once', () => {
    expect(hostsOf(' Registry.Partner.Example \n\n*.cdn.partner.example\nregistry.partner.example')).toEqual(['registry.partner.example', '*.cdn.partner.example']);
  });

  it('R-REPO-034 stores a certificate after it asked for the hosts and the bundle, and shows the server refusal at the field', async () => {
    const { root, fixture, get } = await renderScreen(ClientCertificatesEditor, { capabilities: ['settings:read', 'settings:write'] });
    input(root, 'input[name="name"]', 'partner');
    await settle(fixture);
    button(root, 'Store client certificate').click();
    await settle(fixture);
    const summary = text(root.querySelector('quader-error-summary')!);
    expect(summary).toContain('Enter at least one host the certificate is for.');
    expect(summary).toContain('Paste the certificate and its private key, or read them from a file.');
    expect(fake(get).calls.filter((c) => c.op === 'create')).toEqual([]);
    input(root, 'textarea[name="hosts"]', 'registry.partner.example:8443');
    await settle(fixture);
    expect(text(root.querySelector('#clientcert-hosts')!)).toContain('registry.partner.example:8443 is no host name');
    input(root, 'textarea[name="hosts"]', 'Registry.Partner.Example\n*.cdn.partner.example');
    input(root, 'textarea[name="pem"]', '-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----');
    await settle(fixture);
    button(root, 'Store client certificate').click();
    await settle(fixture);
    expect(text(root.querySelector('#clientcert-pem')!)).toContain('then its private key without a password, all in PEM form.');
    input(root, 'textarea[name="pem"]', BUNDLE);
    await settle(fixture);
    button(root, 'Store client certificate').click();
    await settle(fixture);
    expect(fake(get).calls.filter((c) => c.op === 'create').at(-1)!.body).toEqual({
      name: 'partner',
      hosts: ['registry.partner.example', '*.cdn.partner.example'],
      pem: { value: BUNDLE.trim() },
    });
    expect(fake(get).certificates.map((c) => c.name)).toEqual(['partner-mtls', 'partner']);
  });

  it('R-REPO-034 R-UI-283 a certificate shows its subject with the fingerprint behind the button and its hosts; one a repository names is refused deletion', async () => {
    const { root, fixture } = await renderScreen(ClientCertificatesEditor, {
      capabilities: ['settings:read', 'settings:write'],
      inputs: { name: 'partner-mtls' },
      providers: [{ provide: Confirm, useValue: { ask: async (d: ConfirmData) => (d.title ? { checked: false } : null) } }],
      setup: (get) => {
        fake(get).certificates = [clientCertificate({ repositories: ['web/npm'] })];
      },
    });
    const facts = root.querySelector('[data-testid="clientcert-facts"]')!;
    expect(text(facts)).toContain('CN=quader,O=Example Corp');
    expect([...root.querySelectorAll('[data-testid="clientcert-hosts"] li')].map((li) => text(li))).toEqual(['registry.partner.example', '*.cdn.partner.example']);
    expect(text(facts)).not.toContain('3f3f3f');
    expect(facts.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe('Fingerprints of partner-mtls');
    expect(text(root.querySelector('[data-testid="clientcert-used-by"]')!)).toBe('web/npm');
    button(root, 'Delete').click();
    await settle(fixture);
    expect(text(root)).toContain('Remote repositories name the certificate: web/npm.');
  });
});
