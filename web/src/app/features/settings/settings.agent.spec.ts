import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { AgentSettingsApi } from '../../api/agent-settings-api';
import { ClientCertificatesApi } from '../../api/client-certificates-api';
import { DownloadLinksApi } from '../../api/download-links-api';
import { MalwareApi } from '../../api/malware-api';
import { OutboundProxiesApi } from '../../api/outbound-proxies-api';
import { SigningApi } from '../../api/signing-api';
import { StorageSettingsApi } from '../../api/storage-settings-api';
import { DeletionsApi } from '../../api/system-api';
import { AuthSettingsApi } from '../../api/auth-settings-api';
import { FakeAuthSettingsApi } from '../../api/testing/access-fakes';
import { FakeDeletionsApi, samplePause } from '../../api/testing/fakes';
import { FakeAgentSettingsApi } from '../../api/testing/fakes-agent-settings';
import { FakeClientCertificatesApi } from '../../api/testing/fakes-client-certificates';
import { FakeDownloadLinksApi } from '../../api/testing/fakes-download-links';
import { FakeMalwareApi } from '../../api/testing/fakes-malware';
import { FakeOutboundProxiesApi } from '../../api/testing/fakes-outbound-proxies';
import { FakeSigningApi } from '../../api/testing/fakes-signing';
import { FakeStorageSettingsApi } from '../../api/testing/fakes-storage';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { AgentSettingsPage } from './agent-settings';
import { AuthSettings } from './auth-settings';
import { ClientCertificatesEditor } from './client-certificates-editor';
import { MalwareSettingsPage } from './malware-settings';
import { OutboundProxyEditor } from './outbound-proxy-editor';
import { SignatureSettingsPage } from './signature-settings';
import { SigningIdentitySection } from './signing-identity';
import { DownloadLinksSection } from './storage/download-links-section';
import { StoragePage } from './storage/storage-page';

const WRITER = ['settings:read', 'settings:write'];
const forms = (): AgentForms => TestBed.inject(AgentForms);
const field = (root: ParentNode, selector: string): HTMLInputElement => root.querySelector<HTMLInputElement>(selector)!;
const marked = (root: ParentNode): number => root.querySelectorAll('quader-agent-mark.on').length;
const members = (refused: readonly { member: string }[]): string[] => refused.map((r) => r.member);

describe("The settings take the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 a token lifetime is filled in seconds and shown in days; a value the days cannot hold is refused', async () => {
    const { fixture, root, get } = await renderScreen(AuthSettings);
    const outcome = forms().target('updateAuthSettings')!.fill({ tokens: { pat: { defaultTTLSeconds: 43_200 }, sat: { maxTTLSeconds: 100 } } });
    await settle(fixture);
    expect(outcome.set).toEqual(['tokens.pat.defaultTTLSeconds']);
    expect(outcome.refused[0]).toEqual({ member: 'tokens.sat.maxTTLSeconds', reason: expect.stringContaining("holds exactly in days with at most 3 decimals") });
    expect(field(root, 'input[name="patDefault"]').value).toBe('0.5');
    expect(marked(root)).toBe(1);
    expect((get(AuthSettingsApi) as FakeAuthSettingsApi).patches).toEqual([]);
  });

  it('R-AGENT-011 the download links take the size in bytes and an address by connection; an unknown connection is refused', async () => {
    const { fixture, root, get } = await renderScreen(DownloadLinksSection, { capabilities: WRITER });
    const outcome = forms().target('updateDownloadLinkSettings')!.fill({
      minSize: 104_857_600,
      publicAddresses: { default: 'https://objects.example.com', nowhere: 'https://x.example.com' },
    });
    await settle(fixture);
    expect(outcome.set).toEqual(['minSize', 'publicAddresses.default']);
    expect(outcome.refused).toEqual([{ member: 'publicAddresses.nowhere', reason: 'The object store has no connection nowhere.' }]);
    expect(field(root, '#links-min-size').value).toBe('100');
    expect(field(root, '#links-address-default').value).toBe('https://objects.example.com');
    expect((get(DownloadLinksApi) as FakeDownloadLinksApi).calls.filter((c) => c.op === 'settings')).toEqual([]);
  });

  it("R-AGENT-011 the storage document's halves go to their sections, each with its own save; what the installation reports is refused", async () => {
    const { fixture, root, get } = await renderScreen(StoragePage);
    const outcome = forms().target('putStorageSettings')!.fill({ capacity: { warnPercent: 70, usedBytes: 1 }, trash: { retentionDays: 14 } });
    await settle(fixture);
    expect(outcome.set).toEqual(['capacity.warnPercent', 'trash.retentionDays']);
    expect(outcome.refused[0]).toEqual({ member: 'capacity.usedBytes', reason: expect.stringContaining('what the installation reports') });
    expect(outcome.note).toContain('each save with their own button');
    expect(field(root, 'input[name="capacity-warn"]').value).toBe('70');
    expect(field(root, 'input[name="trash-days"]').value).toBe('14');
    expect((get(StorageSettingsApi) as FakeStorageSettingsApi).puts).toEqual([]);
  });

  it('R-AGENT-011 the malware switch and a rescan figure in hours fill their two parts; Scan everything again opens its question', async () => {
    const { fixture, root, get } = await renderScreen(MalwareSettingsPage, { capabilities: WRITER });
    const outcome = forms().target('updateMalwareSettings')!.fill({ onlyChecked: true, rescan: { cycleHours: 48, shortestHours: 0 } });
    await settle(fixture);
    expect(outcome.set).toEqual(['onlyChecked', 'rescan.cycleHours']);
    expect(outcome.refused).toEqual([{ member: 'rescan.shortestHours', reason: expect.stringContaining('takes a whole number from 1 to 8760') }]);
    expect(field(root, 'input[name="cycle"]').value).toBe('2');
    expect((get(MalwareApi) as FakeMalwareApi).calls.filter((c) => c.op === 'settings')).toEqual([]);
    expect(forms().open('rescanMalware')).toBe(true);
    await settle(fixture);
    expect(document.querySelector('.cdk-overlay-container')?.textContent).toContain('Scan every artifact again?');
  });

  it('R-AGENT-011 the assistant settings set the endpoint first, the switch before its list, a limit; the key is refused', async () => {
    const { fixture, root, get } = await renderScreen(AgentSettingsPage, { capabilities: WRITER });
    const outcome = forms().target('updateAgentSettings')!.fill({
      access: { allow: ['group:web'], signedIn: false },
      endpointUrl: 'https://models.example.com/v1',
      limits: { turnsPerDay: 50 },
      apiKey: { value: 'typed-by-the-user' },
    });
    await settle(fixture);
    expect(outcome.set).toEqual(['endpointUrl', 'access.signedIn', 'access.allow', 'limits.turnsPerDay']);
    expect(members(outcome.refused)).toEqual(['apiKey']);
    // The service's name follows the endpoint, as it does for typing (Q-AGENT-60).
    expect(field(root, 'input[name="serviceName"]').value).toBe('models.example.com');
    expect(field(root, 'input[name="turnsPerDay"]').value).toBe('50');
    expect((get(AgentSettingsApi) as FakeAgentSettingsApi).calls.filter((c) => c.op === 'update')).toEqual([]);
  });

  it("R-AGENT-011 a new outbound proxy takes its fields, the password is refused; a stored one's name stays", async () => {
    const created = await renderScreen(OutboundProxyEditor, { capabilities: WRITER });
    const outcome = forms().target('createOutboundProxy')!.fill({
      name: 'partner',
      proxyUrl: 'http://partner.example:3128',
      password: { value: 'pw' },
      defaultScopes: ['system'],
      bypassHosts: ['*.internal.example'],
    });
    await settle(created.fixture);
    expect(outcome.set).toEqual(['name', 'proxyUrl', 'bypassHosts', 'defaultScopes']);
    expect(members(outcome.refused)).toEqual(['password']);
    expect(field(created.root, 'input[data-scope="system"]').checked).toBe(true);
    expect(field(created.root, 'textarea[name="bypassHosts"]').value).toBe('*.internal.example');
    expect((created.get(OutboundProxiesApi) as FakeOutboundProxiesApi).calls.filter((c) => c.op === 'create')).toEqual([]);

    await renderScreen(OutboundProxyEditor, { capabilities: WRITER, inputs: { name: 'corp-egress' } });
    expect(forms().target('updateOutboundProxy')!.fill({ name: 'other' }).refused[0]?.reason).toContain("the proxy's key and stays");
    expect(forms().open('deleteOutboundProxy')).toBe(true);
  });

  it('R-AGENT-011 a new client certificate takes its name and hosts; the certificate with its key is the user’s to paste', async () => {
    const { fixture, root, get } = await renderScreen(ClientCertificatesEditor, { capabilities: WRITER });
    const outcome = forms().target('createClientCertificate')!.fill({ name: 'partner', hosts: ['registry.partner.example'], pem: { value: '---' } });
    await settle(fixture);
    expect(outcome.set).toEqual(['name', 'hosts']);
    expect(outcome.refused).toEqual([{ member: 'pem', reason: expect.stringContaining('the user pastes it or reads it from a file') }]);
    expect(field(root, 'textarea[name="hosts"]').value).toBe('registry.partner.example');
    expect(field(root, 'textarea[name="pem"]').value).toBe('');
    expect((get(ClientCertificatesApi) as FakeClientCertificatesApi).calls.filter((c) => c.op === 'create')).toEqual([]);
  });

  it('R-AGENT-011 Create signing key opens for the assistant; the subject fills by its names, a second URI is refused', async () => {
    const { fixture, get } = await renderScreen(SigningIdentitySection, { capabilities: ['settings:read', 'security-settings:write'] });
    expect(forms().open('createSigningKey')).toBe(true);
    await settle(fixture);
    const outcome = forms().target('createSigningKey')!.fill({ subject: { CN: 'Quader signing', OU: 'Platform' }, uris: ['https://a.example', 'https://b.example'], keyType: 'rsa-3072' });
    await settle(fixture);
    expect(outcome.set).toEqual(['subject.CN', 'subject.OU', 'keyType']);
    expect(outcome.refused).toEqual([{ member: 'uris', reason: 'uris takes a list of at most one text: the form holds one.' }]);
    const dialog = document.querySelector('quader-signing-key-dialog')!;
    expect(dialog.querySelector<HTMLInputElement>('input[name="ou"]')!.value).toBe('Platform');
    expect((get(SigningApi) as FakeSigningApi).calls.filter((c) => c.op === 'createKey')).toEqual([]);
    expect(forms().open('uploadSigningCertificate')).toContain('No key waits for its certificate');
  });

  it('R-AGENT-011 Resume deletions opens its confirmation for the assistant, which has nothing to fill', async () => {
    const { fixture, get } = await renderScreen(StoragePage, { setup: (g) => ((g(DeletionsApi) as FakeDeletionsApi).current = samplePause()) });
    expect(forms().open('resumeDeletions')).toBe(true);
    await settle(fixture);
    const outcome = forms().target('resumeDeletions')!.fill({ anything: 1 });
    expect(outcome.set).toEqual([]);
    expect(outcome.note).toContain('nothing to fill');
    expect((get(DeletionsApi) as FakeDeletionsApi).current).toMatchObject({ paused: true });
  });

  it('R-AGENT-011 Add trust anchor and Block signer open their dialogs for the assistant; a reader without the permission gets the reason', async () => {
    const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
    const { fixture } = await renderScreen(SignatureSettingsPage, { capabilities: ['settings:read', 'settings:write', 'security-settings:write'] });
    const forms = TestBed.inject(AgentForms);
    expect(forms.open('createSignatureAnchor')).toBe(true);
    await settle(fixture);
    expect(overlay().querySelector('quader-anchor-dialog')).not.toBeNull();
    expect(forms.open('createSignatureBlock')).toBe(true);
    await settle(fixture);
    expect(overlay().querySelector('quader-block-dialog')).not.toBeNull();
    await renderScreen(SignatureSettingsPage, { capabilities: ['settings:read'] });
    const reader = TestBed.inject(AgentForms);
    expect(reader.open('createSignatureAnchor')).toContain('security-settings:write');
    expect(reader.open('createSignatureBlock')).toContain('security-settings:write');
  });
});
