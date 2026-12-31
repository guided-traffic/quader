import { TestBed } from '@angular/core/testing';
import { describe, it } from 'vitest';
import { ApiError } from '../../api/problem';
import { FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { UpstreamApi } from '../../api/upstream-api';
import { app, dialogPanel, expectState, fieldRefusal, openDialog, serverFailure, submit } from '../../testing/states';
import { AccountAgainDialog } from './account-again-dialog';
import { RegistryPresetDialog, RegistryPresetDialogData } from './registry-preset-dialog';
import { ShadowingDialog } from '../repositories/shadowing-dialog';
import { UpstreamActions } from './upstream-actions';

/** An entry of the well-known registries with long values, edited at its place in the list (registry-presets.ts). */
function preset(refusal: ApiError): RegistryPresetDialogData {
  return {
    formats: [
      { value: 'oci', label: 'OCI (Docker)' },
      { value: 'npm', label: 'npm' },
    ],
    index: 3,
    preset: {
      format: 'oci',
      displayName: 'Harbor der Bereitstellungsverantwortlichen Frankfurt',
      url: 'https://harbor.platform-engineering.eu-central-1.internal.example.com/v2/',
      extraHosts: [
        { pattern: 'auth.harbor.platform-engineering.eu-central-1.internal.example.com', sendCredentials: true },
        { pattern: '*.blob.core.windows.net', sendCredentials: false },
      ],
    },
    save: () => Promise.resolve(refusal),
  };
}

const openPreset = (refusal: ApiError) => openDialog(RegistryPresetDialog, { maxWidth: '44rem', width: '44rem', data: preset(refusal) });

describe('dialogs of the upstream registries in a browser (R-UI-187, R-UI-188, R-UI-042, R-UI-173, R-UI-175)', () => {
  it('Set the visibility of every registry, as it opens', async () => {
    await expectState('upstream-set-all', async () => {
      await app();
      void TestBed.inject(UpstreamActions).setAllVisibility();
      await dialogPanel();
    });
  });

  it('Switching on a registry that serves names of local packages: every name of both kinds, long names (R-REPO-048)', async () => {
    await expectState('upstream-switch-on-shadowing', async () => {
      const get = await app();
      const api = get(UpstreamApi) as FakeUpstreamApi;
      api.shadowing = {
        shadowed: Array.from({ length: 214 }, (_, i) => `@platform-engineering-frankfurt/release-candidate-artifact-${String(i).padStart(3, '0')}`),
        unchecked: ['@platform-engineering-frankfurt/internal-build-tooling-for-the-deployment-pipeline', 'left-pad'],
        confirmation: 'e'.repeat(64),
      };
      const npmjs = (await api.list()).find((r) => r.key === 'npmjs')!;
      // The call site: the switch of a row of Upstream registries and of a registry's page (UpstreamActions.toggle).
      void TestBed.inject(UpstreamActions).toggle(npmjs, true);
      await dialogPanel();
    });
  });

  it("Another address of a registry that virtual repositories list beside local packages: the names not asked about, long names (R-REPO-048)", async () => {
    // The call site: Save address of the registry's page, through ShadowingConfirm (width 36rem).
    await expectState('upstream-address-shadowing', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: {
          shadowed: [],
          unchecked: ['@platform-engineering-frankfurt/internal-build-tooling-for-the-deployment-pipeline', 'billing-api', 'customer-portal', 'left-pad'],
          uncheckedUnsaved: 4,
          confirmation: 'a'.repeat(64),
          action: 'save',
          registry: 'npm public registry',
        },
      }),
    );
  });

  it('Switch all on beside local packages of the same names: the registries, one name (R-REPO-048)', async () => {
    // The call site: UpstreamActions.switchAllOn, after its own question, through ShadowingConfirm (width 36rem).
    await expectState('upstream-switch-all-on-shadowing', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: { shadowed: ['@platform-engineering-frankfurt/internal-build-tooling'], unchecked: [], confirmation: 'f'.repeat(64), action: 'switch-on' },
      }),
    );
  });

  it('Enter the account again, after a new address moved the hosts', async () => {
    await expectState('upstream-account-again', () =>
      openDialog(AccountAgainDialog, {
        maxWidth: '40rem',
        data: {
          hosts: ['harbor.platform-engineering.eu-central-1.internal.example.com', 'auth.harbor.platform-engineering.eu-central-1.internal.example.com'],
          authMode: 'basic',
          username: 'robot$platform-engineering+release-candidates-pull',
        },
      }),
    );
  });

  it("a well-known registry's entry, its fields refused: each sentence under its field", async () => {
    await expectState('upstream-preset-invalid', async () => {
      const { panel } = await openPreset(
        fieldRefusal({
          '/presets/3/displayName': { code: 'duplicate', detail: 'Another entry of the format OCI has the name Harbor der Bereitstellungsverantwortlichen Frankfurt.' },
          '/presets/3/url': { code: 'invalid_value', reason: 'url', detail: 'The URL must use https and name a host; harbor.platform-engineering.eu-central-1.internal.example.com does not resolve.' },
          '/presets/3/extraHosts/0/pattern': { code: 'invalid_value', reason: 'host', detail: 'A host pattern holds at most one * and only at its start.' },
        }),
      );
      await submit(panel);
    });
  });

  it("a well-known registry's entry, refused as a whole: the error notice with its request ID", async () => {
    await expectState('upstream-preset-failed', async () => {
      const { panel } = await openPreset(serverFailure());
      await submit(panel);
    });
  });
});

