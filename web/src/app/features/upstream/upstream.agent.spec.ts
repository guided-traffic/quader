import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, OCI_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { UpstreamApi } from '../../api/upstream-api';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { UpstreamRegistries } from './upstream-registries';
import { UpstreamRegistry } from './upstream-registry';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

describe("The upstream registries take the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 Add registry opens for the assistant; its dialog takes one entry of the list, never two, and saves nothing', async () => {
    const { fixture, get } = await renderScreen(UpstreamRegistries, {
      setup: (g) => {
        (g(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT, OCI_FORMAT];
      },
    });
    const forms = TestBed.inject(AgentForms);
    expect(forms.open('setRegistryPresets')).toBe(true);
    await settle(fixture);
    const target = forms.target('setRegistryPresets')!;
    const outcome = target.fill({
      presets: [{ format: 'oci', displayName: 'Harbor', url: 'https://harbor.example.com/', extraHosts: [{ pattern: 'cdn.example.com', sendCredentials: false }] }],
    });
    await settle(fixture);
    expect(outcome.set).toEqual(['presets.0.format', 'presets.0.displayName', 'presets.0.url', 'presets.0.extraHosts']);
    expect(outcome.refused).toEqual([]);
    const dialog = overlay().querySelector('quader-registry-preset-dialog') as HTMLElement;
    expect(dialog.querySelectorAll('quader-agent-mark.on').length).toBe(4);
    const two = target.fill({ presets: [{ displayName: 'a' }, { displayName: 'b' }] });
    expect(two.refused[0]!.reason).toContain('one entry');
    expect((get(UpstreamApi) as FakeUpstreamApi).calls.filter((c) => c.op === 'registry-presets')).toEqual([]);
  });

  it('R-AGENT-011 the address takes its further hosts as a list; the account is not a member of the address', async () => {
    const { fixture } = await renderScreen(UpstreamRegistry, { inputs: { key: 'docker-hub' } });
    const outcome = TestBed.inject(AgentForms).target('setUpstreamRepositoryAddress')!.fill({
      url: 'https://mirror.example.com/',
      extraHosts: [{ pattern: 'blobs.example.com', sendCredentials: false }],
      account: { username: 'ci' },
    });
    await settle(fixture);
    expect(outcome.set).toEqual(['url', 'extraHosts']);
    expect(outcome.refused).toEqual([{ member: 'account', reason: expect.stringContaining('the save asks the user for it in a dialog of its own') }]);
    expect(TestBed.inject(AgentForms).target('setUpstreamRepositoryAddress')!.values()).toMatchObject({
      url: 'https://mirror.example.com/',
      extraHosts: [{ pattern: 'blobs.example.com', sendCredentials: false }],
    });
  });
});
