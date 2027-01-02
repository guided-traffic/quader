import { describe, it } from 'vitest';
import { DeliveryRulesApi, DeliveryRulesSummary } from '../../api/delivery-rules-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeDeliveryRulesApi } from '../../api/testing/fakes-upstream-catalogue';
import { ConfirmData, ConfirmDialog } from '../../shared/confirm-dialog';
import { DeliveryModeData, DeliveryModeDialog } from './delivery-mode-dialog';
import { ShadowingDialog } from './shadowing-dialog';
import { FilesApi } from '../../api/files-api';
import { ApiError } from '../../api/problem';
import { RemoteDownloadsApi } from '../../api/remote-downloads-api';
import { FakeRemoteDownloadsApi, downloadSync } from '../../api/testing/fakes-remote-downloads';
import {
  AppOptions,
  REQUEST_ID,
  app,
  click,
  expectState,
  failAlways,
  failNext,
  fieldRefusal,
  fill,
  openDialog,
  serverFailure,
  submit,
  until,
} from '../../testing/states';
import { holdCalls } from '../../testing/screen';
import { TestBed } from '@angular/core/testing';
import { QuaderDialog } from '../../shared/ui/dialog';
import { FolderDialog } from './content/folder-dialog';
import { DeliveryRulesDialog } from './upstream/delivery-rules-dialog';
import { DownloadPreviewDialog } from './upstream/download-preview-dialog';
import { VersionRangeDialog } from './upstream/version-range-dialog';
import { AllowDialog, AskDialog, DeclineDialog } from './upstream/request-dialogs';

// The dialogs of a repository's content and of a remote repository's tab Upstream, opened as repository-files.ts,
// upstream-actions.ts, delivery-requests-panel.ts and remote-upstream.ts open them.
const SUBJECT = '@platform-engineering/kubernetes-infrastructure-operators 18.6.0-rc.12';
const rules = () =>
  openDialog(DeliveryRulesDialog, {
    width: '52rem',
    maxWidth: '52rem',
    data: { repository: 'platform-engineering/npmjs-remote', canChange: true, example: '@acme/*' },
  });

describe('dialogs of repositories in a browser (R-CUR-005, R-CUR-010, R-CUR-015, R-CUR-018, R-CUR-027, R-UI-011, R-UI-042, R-UI-173, R-UI-175)', () => {
  it('Request a version from the upstream, as it opens', async () => {
    await expectState('upstream-request-ask', () => openDialog(AskDialog, { data: { subject: SUBJECT, version: true } }));
  });

  it('Allow a request, as it opens', async () => {
    await expectState('upstream-request-allow', () =>
      openDialog(AllowDialog, { data: { name: '@platform-engineering/kubernetes-infrastructure-operators', version: '18.6.0-rc.12' } }),
    );
  });

  it('Decline a request, submitted without a reason: the sentence under the field', async () => {
    await expectState('upstream-request-decline-invalid', async () => {
      const { panel } = await openDialog(DeclineDialog, { data: { subject: SUBJECT } });
      await submit(panel);
    });
  });

  it('Delivery rules, a sub-section refused: the sentence under the field', async () => {
    await expectState('delivery-rules-invalid', async () => {
      const { panel, get } = await rules();
      failNext(
        get(DeliveryRulesApi),
        'put',
        fieldRefusal({
          '/pattern': { code: 'invalid_value', reason: 'pattern', detail: 'A sub-section is a name pattern with one * at its end, such as @platform-engineering/*.' },
        }),
      );
      await fill(panel, 'Sub-section', '@platform-engineering/*/kubernetes-infrastructure-*');
      await click(panel, 'Add rule');
    });
  });

  it('Delivery rules, a rule that failed: the error notice with its request ID', async () => {
    await expectState('delivery-rules-failed', async () => {
      const { panel, get } = await rules();
      failNext(get(DeliveryRulesApi), 'put', serverFailure());
      await fill(panel, 'Sub-section', '@platform-engineering/*');
      await click(panel, 'Add rule');
    });
  });

  it('a download ahead, whose preview is read: the spinner before the sentence of what loads (R-UI-217)', async () => {
    // The read is held, so the application never becomes stable: the dialog is opened and ticked, a frame between, until its load
    // stands. Its spinner appears after the delay of every load (Q-UI-1230), an animation `expectState` waits for before it measures.
    await expectState('download-preview-loading', async () => {
      await app({ setup: (get) => void holdCalls(get(RemoteDownloadsApi), 'preview') });
      TestBed.inject(QuaderDialog).open(DownloadPreviewDialog, {
        width: '40rem',
        data: {
          repository: 'platform-engineering/npmjs-remote',
          request: { level: 'package', name: '@platform-engineering/kubernetes-infrastructure-operators' },
          title: 'Every version of @platform-engineering/kubernetes-infrastructure-operators',
        },
      });
      const end = Date.now() + 5_000;
      while (!document.querySelector('.cdk-overlay-container quader-loading')) {
        if (Date.now() > end) throw new Error("the preview's load did not show within 5 s");
        TestBed.tick();
        await new Promise((resolve) => requestAnimationFrame(resolve));
      }
    });
  });

  it('a download ahead, a changed bound previewed: the load in the place of the counts, the fields where they were (R-UI-217)', async () => {
    await expectState('download-preview-reloading', async () => {
      const { panel, get } = await openDialog(DownloadPreviewDialog, {
        width: '40rem',
        data: {
          repository: 'platform-engineering/npmjs-remote',
          request: { level: 'package', name: '@platform-engineering/kubernetes-infrastructure-operators' },
          title: 'Every version of @platform-engineering/kubernetes-infrastructure-operators',
        },
      });
      await until(() => !!panel.querySelector('[data-testid="download-preview"]'), 'the preview');
      const field = panel.querySelector<HTMLInputElement>('#preview-max-versions')!;
      const top = field.getBoundingClientRect().top;
      holdCalls(get(RemoteDownloadsApi), 'preview');
      field.value = '30';
      field.dispatchEvent(new Event('change'));
      const end = Date.now() + 5_000;
      while (!panel.querySelector('quader-loading')) {
        if (Date.now() > end) throw new Error("the changed bound's load did not show within 5 s");
        TestBed.tick();
        await new Promise((resolve) => requestAnimationFrame(resolve));
      }
      if (field.getBoundingClientRect().top !== top) throw new Error('the fields moved when the load came');
    });
  });

  it('a download ahead, whose preview failed: the error notice with its request ID', async () => {
    await expectState('download-preview-failed', () =>
      openDialog(DownloadPreviewDialog, {
        width: '40rem',
        data: {
          repository: 'platform-engineering/npmjs-remote',
          request: { level: 'package', name: '@platform-engineering/kubernetes-infrastructure-operators' },
          title: 'Every version of @platform-engineering/kubernetes-infrastructure-operators',
        },
        setup: (get) => failAlways(get(RemoteDownloadsApi), 'preview', serverFailure()),
      }),
    );
  });

  it('a download ahead, the upper bound of its range refused: the sentence under the field and the whole answer in the notice', async () => {
    await expectState('download-preview-range-refused', async () => {
      const { panel } = await openDialog(DownloadPreviewDialog, {
        width: '40rem',
        data: {
          repository: 'platform-engineering/npmjs-remote',
          request: { level: 'package', name: '@platform-engineering/kubernetes-infrastructure-operators' },
          title: 'Every version of @platform-engineering/kubernetes-infrastructure-operators',
        },
        setup: (get) => {
          const detail = 'toVersion 17.0.0 lies below fromVersion 18.6.0-rc.12: the range holds no version.';
          (get(RemoteDownloadsApi) as FakeRemoteDownloadsApi).previewError = (r) =>
            r.toVersion
              ? new ApiError(422, { code: 'validation_failed', status: 422, detail, requestId: REQUEST_ID, errors: [{ pointer: '/toVersion', code: 'out_of_range', detail }] }, REQUEST_ID)
              : null;
        },
      });
      for (const [id, value] of [['#preview-from-version', '18.6.0-rc.12'], ['#preview-to-version', '17.0.0']] as const) {
        const field = panel.querySelector<HTMLInputElement>(id)!;
        field.value = value;
        field.dispatchEvent(new Event('change'));
      }
      await until(() => !!panel.querySelector('#preview-to-version-error'), 'the refusal of the upper bound');
    });
  });

  // The range of a package's allow (R-CUR-026, Q-CUR-228): the dialog as it opens on a range with a long scoped name and a canary
  // version, an image's (which says that latest lies outside), and the two refusals of the store at their fields with the whole answer.
  const PKG = '@platform-engineering/kubernetes-infrastructure-operators';
  const rangeDialog = (format: string, name: string, setup?: AppOptions['setup']) =>
    openDialog(VersionRangeDialog, {
      width: '40rem',
      data: {
        repository: 'platform-engineering/npmjs-remote',
        name,
        format,
        range: { fromVersion: '2.10.0-canary.bfb9accdc', toVersion: '18.6.0-rc.12', toInclusive: false },
        delivered: true,
        versions: ['18.6.0-rc.12', '18.5.3', '2.10.0-canary.bfb9accdc'],
      },
      setup,
    });
  it('Limit versions of a package, as it opens on a range', async () => {
    await expectState('version-range', () => rangeDialog('npm', PKG));
  });
  it('Limit versions of an image: latest lies outside every range', async () => {
    await expectState('version-range-image', () => rangeDialog('oci', 'library/nginx'));
  });
  for (const [state, ptr, code, reason, detail] of [
    ['version-range-not-a-version', '/range/fromVersion', 'invalid_version', 'version', 'fromVersion "latest" is no version the format npm orders: a range is bounded by versions, not by a tag such as latest or by a range expression.'],
    ['version-range-empty', '/range/toVersion', 'validation_failed', 'no_version_in_range', 'toVersion 2.0.0 lies below fromVersion 2.10.0-canary.bfb9accdc: the range holds no version.'],
  ] as const) {
    it(`Limit versions, refused (${reason}): the sentence under the field and the whole answer in the notice`, async () => {
      await expectState(state, async () => {
        const { panel } = await rangeDialog('npm', PKG, (get) => {
          (get(DeliveryRulesApi) as FakeDeliveryRulesApi).switchError = new ApiError(
            422,
            { code, status: 422, detail, requestId: REQUEST_ID, errors: [{ pointer: ptr, code: 'invalid_value', reason, detail }] },
            REQUEST_ID,
          );
        });
        await submit(panel);
        await until(() => !!panel.querySelector('.field-error'), 'the refusal at its field');
      });
    });
  }

  // A sync chosen (R-CUR-027): the first run's count, the interval in words and that a sync stores only what the rules deliver; and a
  // package the rules do not deliver, said instead of being set up.
  for (const [state, delivered] of [['download-preview-sync', true], ['download-preview-sync-undelivered', false]] as const) {
    it(`a download ahead kept in sync${delivered ? '' : ', of a package the rules do not deliver'}`, async () => {
      await expectState(state, async () => {
        const { panel } = await openDialog(DownloadPreviewDialog, {
          width: '40rem',
          data: {
            repository: 'platform-engineering/npmjs-remote',
            request: { level: 'package', name: '@platform-engineering/kubernetes-infrastructure-operators' },
            title: 'Every version of @platform-engineering/kubernetes-infrastructure-operators',
          },
          setup: (get) => {
            const fake = get(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
            fake.previewAnswer = {
              ...fake.previewAnswer,
              notDelivered: delivered ? 1 : 3,
              sync: { versions: delivered ? 2 : 0, delivered, intervalSeconds: 21_600, paused: false, existing: null, listedAtLookup: false },
            };
          },
        });
        await until(() => !!panel.querySelector('[data-testid="download-preview"]'), 'the preview');
        panel.querySelector<HTMLInputElement>('input[name="download-mode"][value="sync"]')!.click();
        await until(() => !!panel.querySelector(delivered ? '[data-testid="download-sync-note"]' : '[data-testid="download-sync-undelivered"]'), 'the sync');
      });
    });
  }

  // The edit of a sync (Q-CUR-303): its stored bound is above a limit the installation lowered since, which its field says; and a sync
  // somebody else changed while the dialog was open.
  for (const [state, overtaken] of [['download-sync-edit-bound', false], ['download-sync-edit-overtaken', true]] as const) {
    it(`the edit of a sync${overtaken ? ' somebody else changed meanwhile' : ', its stored bound above the limit of today'}`, async () => {
      await expectState(state, async () => {
        const sync = downloadSync({ id: 's-1', level: 'section', subject: '@platform-engineering', bounds: { maxVersions: 2_000, maxBytes: 100 * 1024 ** 3, includePrereleases: false, fromVersion: null, toVersion: null, toInclusive: true } });
        const { panel } = await openDialog(DownloadPreviewDialog, {
          width: '40rem',
          data: {
            repository: 'platform-engineering/npmjs-remote',
            request: { level: 'section', section: '@platform-engineering' },
            title: 'Edit the sync of the sub-section @platform-engineering',
            edit: { sync, limits: { maxVersions: overtaken ? 10_000 : 1_000, maxBytes: 100 * 1024 ** 3 } },
          },
          setup: (get) => void ((get(RemoteDownloadsApi) as FakeRemoteDownloadsApi).syncs = [{ ...sync, revision: 2 }]),
        });
        if (!overtaken) return until(() => !!panel.querySelector('.field-error'), 'the refusal at its field');
        await until(() => !!panel.querySelector('[data-testid="download-preview"]'), 'the preview');
        const versions = panel.querySelector<HTMLInputElement>('#preview-max-versions')!;
        versions.value = '300';
        versions.dispatchEvent(new Event('change'));
        await until(() => !panel.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled, 'the change to be previewed');
        await click(panel, 'Save and run');
        await until(() => !!panel.querySelector('[data-testid="sync-edit-overtaken"]'), 'the sentence');
      });
    });
  }

  it('New folder, failed: the error notice with its request ID', async () => {
    await expectState('folder-new-failed', async () => {
      const { panel, get } = await openDialog(FolderDialog, {
        width: '40rem',
        maxWidth: '95vw',
        data: { repository: 'platform-engineering/release-candidates-generic', parent: 'kubernetes/operators/2026' },
      });
      failNext(get(FilesApi), 'createFolder', serverFailure());
      await fill(panel, 'Folder name', 'bereitstellungsverantwortlichkeitsuebertragung/rc-12');
      await click(panel, 'Create folder');
    });
  });

  // The package's switch where its versions have settings of their own (upstream-actions.ts switchPackage, Q-CUR-203).
  it('A package switched on whose versions have settings of their own: Keep or Reset', async () => {
    await expectState('upstream-switch-package-reset', () =>
      openDialog(ConfirmDialog, {
        maxWidth: '40rem',
        data: {
          agentForm: 'switchDeliveryRule',
          title: 'Allow every version of @platform-engineering/kubernetes-infrastructure-operators?',
          lines: ['3 versions have settings of their own: 1 allowed, 2 blocked. They are kept unless you reset them.'],
          choice: 'Reset them: every version follows the package',
          choiceChecked: false,
          confirmLabel: 'Allow',
        } satisfies ConfirmData,
      }),
    );
  });

  // The change of the delivery mode (repository-delivery.ts submit, R-CUR-025).
  const NAMES = Array.from({ length: 100 }, (_, i) => `@platform-engineering/kubernetes-infrastructure-operator-${String(i).padStart(3, '0')}`);
  const summary = (over: Partial<DeliveryRulesSummary['unruled']>, rules = { allow: 12, block: 3, sections: 1 }, maxRules = 50000): DeliveryRulesSummary => ({
    mode: 'allExceptBlocked',
    rules,
    maxRules,
    unruled: { count: 3412, names: NAMES, counted: true, ...over },
  });
  const mode = (to: DeliveryModeData['to'], answer: DeliveryRulesSummary, manage = true) =>
    openDialog(DeliveryModeDialog, {
      width: '40rem',
      data: { repository: 'platform-engineering/npmjs-remote', to },
      ...(manage ? {} : { capabilities: ['repositories:write-config'] }),
      setup: (get) => {
        (get(DeliveryRulesApi) as FakeDeliveryRulesApi).summaryAnswer = answer;
        if (!manage) (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
      },
    });

  it('The mode changed to Only what is allowed: the stored packages named and the offer ticked', async () => {
    await expectState('delivery-mode-offer', () => mode('onlyAllowed', summary({})));
  });

  it('The mode changed by a writer of the configuration who may not set rules: the list without the offer', async () => {
    await expectState('delivery-mode-no-right', () => mode('onlyAllowed', summary({}), false));
  });

  it('The mode changed where the repository cannot hold a rule for every stored package: no offer, the sentence why', async () => {
    await expectState('delivery-mode-beyond', () => mode('onlyAllowed', summary({ count: 50001, counted: false }, { allow: 40000, block: 3, sections: 1 })));
  });

  it('The mode changed where no stored package is delivered by the mode alone', async () => {
    await expectState('delivery-mode-none', () => mode('onlyAllowed', summary({ count: 0, names: [] })));
  });

  it('The mode changed to Everything except what is blocked: the allow rules stay', async () => {
    await expectState('delivery-mode-all', () => mode('allExceptBlocked', summary({ count: 0, names: [] })));
  });

  it('The mode dialog whose summary could not be read: the error notice with its request ID', async () => {
    await expectState('delivery-mode-failed', () =>
      openDialog(DeliveryModeDialog, {
        width: '40rem',
        data: { repository: 'platform-engineering/npmjs-remote', to: 'onlyAllowed' },
        setup: (get) => failAlways(get(DeliveryRulesApi), 'summary', serverFailure()),
      }),
    );
  });

  it('A configuration change that shadows: every name of both kinds in boxes of their own, long names (R-REPO-048)', async () => {
    const long = (i: number) => `@platform-engineering/kubernetes-infrastructure-operators-${i}`;
    await expectState('shadowing-dialog', () =>
      openDialog(ShadowingDialog, {
        width: '40rem',
        data: {
          shadowed: Array.from({ length: 3412 }, (_, i) => long(i)),
          unchecked: Array.from({ length: 9 }, (_, i) => long(5000 + i)),
          uncheckedLate: 9,
          confirmation: 'a'.repeat(64),
        },
      }),
    );
  });

  it('A configuration change whose names no remote repository answered in time: the unchecked list alone (R-REPO-048)', async () => {
    const charts = ['billing-api', 'billing-worker', 'customer-portal', 'identity-proxy', 'ingress-gateway', 'invoice-renderer', 'mail-relay', 'metrics-collector'];
    await expectState('shadowing-dialog-late', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: { shadowed: [], unchecked: charts, uncheckedLate: charts.length, confirmation: 'd'.repeat(64) },
      }),
    );
  });

  it('A configuration change with one name whose remote repository refused the request (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-failed', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: { shadowed: [], unchecked: ['invoice-renderer'], uncheckedFailed: 1, confirmation: 'e'.repeat(64) },
      }),
    );
  });

  it('A configuration change with 60 names without an answer, for all three reasons, beside replaced ones (R-REPO-048)', async () => {
    const long = (i: number) => `@platform-engineering/kubernetes-infrastructure-operators-${i}`;
    await expectState('shadowing-dialog-reasons', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: {
          shadowed: Array.from({ length: 12 }, (_, i) => long(i)),
          unchecked: Array.from({ length: 60 }, (_, i) => long(100 + i)),
          uncheckedLate: 20,
          uncheckedFailed: 25,
          uncheckedUnsettled: 15,
          confirmation: 'f'.repeat(64),
        },
      }),
    );
  });

  const notAsked = (unchecked: string[]) =>
    openDialog(ShadowingDialog, {
      width: '36rem',
      data: { shadowed: [], unchecked, uncheckedUnsaved: unchecked.length, confirmation: 'b'.repeat(64) },
    });

  it('Another upstream address behind three local packages: the names not asked about and how to have them asked first (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-address', () => notAsked(['billing-api', 'customer-portal', 'invoice-renderer']));
  });

  it('Another upstream address behind 400 local packages with long names (R-REPO-048)', async () => {
    const names = Array.from({ length: 400 }, (_, i) => `@platform-engineering/kubernetes-infrastructure-operators-${i}`);
    await expectState('shadowing-dialog-address-many', () => notAsked(names));
  });

  it('A delete that leaves the names its claims kept to other members: both lists (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-delete', () =>
      openDialog(ShadowingDialog, {
        width: '40rem',
        data: {
          shadowed: Array.from({ length: 12 }, (_, i) => `@platform-engineering/kubernetes-infrastructure-operators-${i}`),
          unchecked: ['@platform-engineering/release-tooling'],
          confirmation: 'c'.repeat(64),
          action: 'delete',
        },
      }),
    );
  });

  it('The delete of a virtual repository whose members had claims: whose claims kept the names (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-delete-virtual', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: { shadowed: ['billing-api', 'customer-portal'], unchecked: [], confirmation: 'e'.repeat(64), action: 'delete', virtual: true },
      }),
    );
  });

  it('A change of names the person is not shown: the names they are shown, and no way to confirm (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-withheld', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: {
          shadowed: ['@platform-engineering/kubernetes-infrastructure-operators', 'billing-api'],
          unchecked: ['customer-portal'],
          confirmation: '',
          action: 'claims',
          withheld: true,
        },
      }),
    );
  });

  it('A change of names of which the person is shown none (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-withheld-none', () =>
      openDialog(ShadowingDialog, { width: '36rem', data: { shadowed: [], unchecked: [], confirmation: '', action: 'claims', withheld: true } }),
    );
  });

  it('Claims saved that let other members answer for the names they kept: both lists (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-claims', () =>
      openDialog(ShadowingDialog, {
        width: '36rem',
        data: {
          shadowed: Array.from({ length: 12 }, (_, i) => `@platform-engineering/kubernetes-infrastructure-operators-${i}`),
          unchecked: ['@platform-engineering/release-tooling'],
          confirmation: 'd'.repeat(64),
          action: 'claims',
        },
      }),
    );
  });

  it('A configuration change that shadows, asked again after its names changed: one list (R-REPO-048)', async () => {
    await expectState('shadowing-dialog-changed', () =>
      openDialog(ShadowingDialog, {
        width: '40rem',
        data: { shadowed: Array.from({ length: 86 }, (_, i) => `@acme/widget-${i}`), unchecked: [], confirmation: 'b'.repeat(64), changed: true },
      }),
    );
  });
});
