import { Component, computed, inject, signal } from '@angular/core';
import { ApiError } from '../../../api/problem';
import { StorageApi, StorageFinding } from '../../../api/storage-api';
import { TextField } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError } from '../../../shared/paged-resource';
import { TimePipe } from '../../../shared/time-pipe';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { formatSize } from '../../packages/format-size';
import { blobName } from '../../../shared/blob-name';
import { HashDetails, checksumsOf, sha256Fact } from '../../../shared/ui/hash-details';
import { reasonWord, sourceWord } from './storage-history';
import { AgentMark } from '../../../shared/agent-fill';
import { agentFill, text } from '../../../shared/agent-fill-map';

/** The longest note the API takes (R-STOR-111). */
export const ACKNOWLEDGE_NOTE_MAX = 500;

/**
 * **Acknowledge** a damaged copy (api-and-ui.md R-UI-265, Q-UI-1607; storage.md R-STOR-111): the dialog names the copy, says in one
 * sentence that acknowledging repairs nothing (Q-STOR-530), and takes an optional note that internal readers of the page see (Q-API-15270). The
 * answer is the finding as acknowledged; a refusal of the API stays in the dialog with everything it carried (R-UI-216).
 */
@Component({
  selector: 'quader-storage-acknowledge-dialog',
  imports: [AgentMark, Busy, DialogClose, DialogTitle, ErrorNotice, HashDetails, TextField, TimePipe],
  template: `
    <h2 quaderDialogTitle data-agent-form="acknowledgeStorageFinding" i18n="@@storage.ack.title">Acknowledge the damaged copy?</h2>
    <form data-agent-form="acknowledgeStorageFinding" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (error(); as e) {
          @if (noteError() === null && !e.refusedFields.has('/note')) {
            <quader-error-notice [error]="e" />
          }
        }
        <dl class="facts">
          <dt i18n="@@storage.ack.copy">Copy</dt>
          <dd>
            <!-- The copy by the file that holds it, its digest behind the button (R-UI-283). -->
            <span translate="no">{{ name }}</span> · <span translate="no">{{ finding.connection }}</span> · {{ size(finding.storedSize) }}
            <quader-hash-details [hashes]="hashes" [label]="hashLabel" />
          </dd>
          <dt i18n="@@storage.ack.found">Found</dt>
          <dd>{{ finding.detectedAt | time }} · {{ source }} · {{ reason }}</dd>
        </dl>
        <p i18n="@@storage.ack.effect">Acknowledging records that you know of it. It repairs nothing: the finding stays open until its copy is written again, found again or deleted.</p>
        <quader-text-field
          width="full"
          i18n-label="@@storage.ack.note"
          label="Note"
          name="note"
          type="textarea"
          [(value)]="note"
          [error]="noteError()"
          [refusal]="error()"
          pointer="/note"
          [hint]="noteHint"
        />
        <quader-agent-mark [on]="marks.has('note')" />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@storage.ack.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@storage.ack.submit">Acknowledge</button>
      </div>
    </form>
  `,
  styles: `
    .facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-1) var(--quader-space-3);
      margin: 0 0 var(--quader-space-3);
    }
    .facts dt {
      color: var(--quader-text-muted);
    }
    .facts dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
  `,
})
export class AcknowledgeDialog {
  protected readonly finding = inject<StorageFinding>(DIALOG_DATA);
  private readonly api = inject(StorageApi);
  private readonly ref = inject<DialogRef<StorageFinding, AcknowledgeDialog>>(DialogRef);

  protected readonly size = formatSize;
  protected readonly name = blobName(this.finding.items[0] ?? null);
  protected readonly hashes = [sha256Fact(this.finding.sha256)];
  protected readonly hashLabel = checksumsOf(this.name);
  protected readonly source = sourceWord(this.finding.source);
  protected readonly reason = reasonWord(this.finding.reason);
  protected readonly note = signal(this.finding.acknowledged?.note ?? '');
  /** The note is the dialog's one field the assistant fills (R-AGENT-011); the user acknowledges. */
  protected readonly marks = agentFill('acknowledgeStorageFinding', { note: text(this.note, { max: ACKNOWLEDGE_NOTE_MAX }) });
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly noteHint = $localize`:@@storage.ack.note-hint:Optional, at most 500\u00a0characters. Internal accounts that read this page see it.`;
  /** The check of the note before the request; the server's refusal stands at the field by its pointer until the note changes. */
  protected readonly noteError = computed(() =>
    this.note().trim().length > ACKNOWLEDGE_NOTE_MAX ? $localize`:@@storage.ack.note-long:The note is longer than 500\u00a0characters.` : null,
  );

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || this.note().trim().length > ACKNOWLEDGE_NOTE_MAX) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      this.ref.close(await this.api.acknowledge(this.finding.id, this.note()));
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
