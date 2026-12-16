import { personName } from '../../shared/person-name';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, effect, inject, input, signal, untracked } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { AnsibleApi, AnsibleTombstone } from '../../api/ansible-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Busy } from '../../shared/ui/busy';
import { HashDetails, checksumsOf, sha256Fact } from '../../shared/ui/hash-details';

/**
 * The tombstones of a local Ansible Galaxy repository (R-ANS-012, R-ANS-026): the versions that were deleted and whose numbers are
 * not accepted again, so that nobody who has seen a version meets other bytes under it. A person who may manage the repository clears
 * one after a confirmation; the number can then be published again, with other bytes, and the clearing is audited.
 */
@Component({
  selector: 'quader-ansible-tombstones',
  imports: [Busy, TimePipe, DataTable, ErrorNotice, HashDetails],
  template: `
    <section class="tombstones" aria-labelledby="ansible-tombstones-heading">
      <h2 id="ansible-tombstones-heading" class="visually-hidden" i18n="@@ansible.tombstones.heading">Tombstones</h2>
      <p class="hint" i18n="@@ansible.tombstones.intro">
        A deleted version leaves a tombstone, and its number cannot be published again. Clear the tombstone to allow a new publish of that
        version number with other bytes.
      </p>
      <!-- One group with the import tasks stacked beside it: both lead with Collection and Version (R-UI-277). -->
      <quader-data-table
        [caption]="caption"
        [columns]="columns"
        [loaded]="list.loaded()"
        [loading]="list.loading()"
        loadingText="Loading the tombstones."
        i18n-loadingText="@@ansible.tombstones.loading"
        [error]="list.error()"
        [empty]="list.loaded() && list.items().length === 0"
        [emptyText]="emptyText"
        [hasMore]="list.hasMore()"
        (more)="list.more()"
        (retry)="load()"
        group="ansible-versions"
        data-testid="ansible-tombstones-table"
      >
        @for (t of list.items(); track t.name + '/' + t.version) {
          <tr>
            <th scope="row" translate="no">{{ t.name }}</th>
            <!-- The deleted archive's SHA-256 behind the button at the end of the version (R-UI-283, Q-UI-1959). -->
            <td>
              <span class="version"
                ><span translate="no">{{ t.version }}</span
                ><quader-hash-details [hashes]="[sha256(t.sha256)]" [label]="checksums(t)"
              /></span>
            </td>
            <td><time [attr.datetime]="t.deletedAt">{{ t.deletedAt | time }}</time></td>
            <td translate="no" [attr.title]="t.deletedBy">{{ person(t.deletedBy) }}</td>
            <td>
              @if (canManage()) {
                <!-- The row's one action is its quiet word (R-UI-163). -->
                <button class="btn btn-tertiary" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="clear(t)" data-testid="ansible-tombstone-clear">
                  <ng-container i18n="@@ansible.tombstones.clear">Clear</ng-container>
                  <span class="visually-hidden" translate="no"> {{ t.name }} {{ t.version }}</span>
                </button>
              }
            </td>
          </tr>
        }
      </quader-data-table>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </section>
  `,
  styles: `
    .tombstones {
      margin-block-end: var(--quader-space-6);
    }
    /* The button follows the version on its line (R-UI-175). */
    .version quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
  `,
})
export class AnsibleTombstones {
  /** A principal's reference as a page names a person (Q-UI-1006). */
  protected readonly person = personName;
  protected readonly sha256 = sha256Fact;

  /** The button's name: "Checksums of community.general 9.1.0", the deleted archive's. */
  protected checksums(t: AnsibleTombstone): string {
    return checksumsOf(`${t.name} ${t.version}`);
  }

  private readonly api = inject(AnsibleApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** Whether to offer the clearing (the repository's `manage`, which the server enforces). */
  readonly canManage = input(false);

  protected readonly list = new PagedResource<AnsibleTombstone>((t) => t.name + '/' + t.version);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly caption = $localize`:@@ansible.tombstones.caption:Tombstones of this repository`;
  protected readonly emptyText = $localize`:@@ansible.tombstones.empty:No version has been deleted, so no number is blocked.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'collection', label: $localize`:@@ansible.tombstones.col.collection:Collection` },
    { id: 'version', label: $localize`:@@ansible.tombstones.col.version:Version` },
    { id: 'deleted', label: $localize`:@@ansible.tombstones.col.deleted:Deleted` },
    { id: 'by', label: $localize`:@@ansible.tombstones.col.by:Deleted by` },
    { id: 'actions', label: $localize`:@@ansible.tombstones.col.actions:Actions` },
  ];

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The confirmation of a row is asked from that row's own button (R-AGENT-011).
    forms.registerOpener('clearAnsibleTombstone', () => rowConfirmation('removed version'), destroyed);
    effect(() => {
      this.key();
      untracked(() => this.load());
    });
  }

  protected load(): void {
    void this.list.start(this.api.tombstones(this.key()));
  }

  protected async clear(t: AnsibleTombstone): Promise<void> {
    if (this.busy()) return;
    const answer = await this.confirm.ask({
      agentForm: 'clearAnsibleTombstone',
      title: $localize`:@@ansible.tombstones.clear.title:Clear the tombstone of ${t.name}:collection: ${t.version}:version:`,
      lines: [
        $localize`:@@ansible.tombstones.clear.line:The number can then be published again with other bytes. Clients and caches that have seen the deleted version may still hold the old archive.`,
      ],
      confirmLabel: $localize`:@@ansible.tombstones.clear.confirm:Clear tombstone`,
    });
    if (!answer) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      await this.api.clearTombstone(this.key(), t.name, t.version);
      this.notifier.status($localize`:@@ansible.tombstones.cleared:The tombstone was cleared.`);
      await this.list.reload();
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
