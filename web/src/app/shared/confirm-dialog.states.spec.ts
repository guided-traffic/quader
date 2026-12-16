import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { app, dialogPanel, expectState, until } from '../testing/states';
import { Confirm, ConfirmData } from './confirm-dialog';
import { withManagedLine } from './managed-by';

/** Asks through the application's own service, as every call site does. */
async function ask(data: ConfirmData): Promise<void> {
  await app();
  void TestBed.inject(Confirm).ask(data);
  await dialogPanel();
}

describe('confirm dialog shapes in a browser (R-UI-011, R-UI-173, R-UI-175)', () => {
  it('asks for the name before a delete: type to confirm', async () => {
    await expectState('confirm-type-to-confirm', () =>
      ask({
        agentForm: 'deleteRepository',
        title: 'Delete the repository platform-engineering-release-candidates?',
        lines: [
          'The repository platform-engineering-release-candidates and its 1,284 packages are deleted for good, with every version, file and download count. Clients that install from it fail from now on.',
        ],
        confirmLabel: 'Delete repository',
        typeToConfirm: 'platform-engineering-release-candidates',
      }),
    );
  });

  it('offers a choice beside the confirmation', async () => {
    await expectState('confirm-choice', () =>
      ask({
        agentForm: 'deleteRepository',
        title: 'Delete the repository platform-engineering-release-candidates?',
        lines: ['Its 1,284 packages are deleted for good.'],
        confirmLabel: 'Delete repository',
        typeToConfirm: 'platform-engineering-release-candidates',
        choice: 'Also detach it from the virtual repositories that include it (platform-engineering-all, platform-engineering-virtual)',
      }),
    );
  });

  it('R-TFP-013 names the pipeline whose next run gives the access back', async () => {
    await expectState('confirm-managed', () =>
      ask({
        agentForm: 'setProjectVisibility',
        title: 'Lower project platform-engineering-release-candidates to Private?',
        lines: withManagedLine(
          ['These repositories are lowered with the project. Anyone who reads them only through their visibility loses access.'],
          { principal: 'ci:gitlab-com/provisioning:platform-engineering-infrastructure', lastWrite: '2026-12-10T13:50:00Z' },
        ),
        items: ['platform-engineering-release-candidates-npm: Internal → Private'],
        confirmLabel: 'Lower the visibility',
      }),
    );
  });

  it('R-TFP-013 a confirmation whose only line names the pipeline opens on Cancel, its card closed', async () => {
    // The pipeline's name is a button that opens its card on keyboard focus (Q-UI-2063): the dialog's first focus goes past it, to the
    // first control after the text, as before the name was a button. Measured in a browser: jsdom lays nothing out, so no control there
    // is focusable for the dialog.
    await ask({
      agentForm: 'removeProjectMember',
      title: 'Remove bob?',
      lines: withManagedLine([], { principal: 'ci:gitlab-com/provisioning:platform-engineering-infrastructure', lastWrite: '2026-12-10T13:50:00Z' }),
      confirmLabel: 'Remove member',
    });
    await until(() => document.activeElement?.closest('[role="dialog"]') != null && document.activeElement?.tagName === 'BUTTON', 'the first focus');
    // By its place, not its English label: the German pass runs this case too.
    expect(document.activeElement?.matches('button.btn-tertiary[quaderDialogClose]')).toBe(true);
    expect(document.querySelector('quader-detail-popover-panel')).toBeNull();
    TestBed.resetTestingModule();
  });
});
