import { Component, computed, inject, signal } from '@angular/core';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, text } from '../../shared/agent-fill-map';
import { PackageYank, PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';

/** The longest reason the server keeps, in characters (R-API-085, `formats.MaxYankReason`). */
export const MAX_YANK_REASON = 512;

export interface YankDialogData {
  /** The package's name, as the format spells it. */
  readonly name: string;
  readonly version: string;
  /** The local repositories that hold the version and in which the reader may deploy; the first is chosen (R-API-085). */
  readonly repositories: readonly string[];
  /** The yank the version holds now, whose reason the dialog changes; null to yank it. */
  readonly current: PackageYank | null;
}

/**
 * **Yank** a version, or change the reason of its yank (R-API-085, Q-UI-2016): a small dialog opened from the menu of the version's head.
 * A yanked version stays found and downloadable; installers take it only when a project asks for exactly it, and print the reason. A
 * refusal of the server is shown in the dialog whole (R-UI-216). The dialog closes with the yank the version holds then.
 */
@Component({
  selector: 'quader-yank-dialog',
  imports: [AgentMark, Busy, DialogTitle, DialogClose, ErrorNotice, TextField],
  template: `
    <!-- The package's name is the publisher's word: a token that breaks where it must, never translated (R-UI-171). -->
    <h2 quaderDialogTitle data-agent-form="setPackageYank">
      @if (data.current) {
        <ng-container i18n="@@pkg.yank.title-change">Change the reason of the yank of <span translate="no">{{ data.name }} {{ data.version }}</span></ng-container>
      } @else {
        <ng-container i18n="@@pkg.yank.title">Yank <span translate="no">{{ data.name }} {{ data.version }}</span></ng-container>
      }
    </h2>
    <div class="dialog-body">
      <p class="lead" i18n="@@pkg.yank.effect">
        The version stays listed and downloadable. Installers take it only when a project asks for exactly this version, and show the reason.
      </p>
      @if (data.repositories.length > 1) {
        <div class="field">
          <label class="field-label" for="yank-repository" i18n="@@pkg.yank.repository">Repository</label>
          <select id="yank-repository" class="select-input field-w-name" translate="no" (change)="repository.set($any($event.target).value)">
            @for (r of data.repositories; track r) {
              <option [value]="r" [selected]="r === repository()">{{ r }}</option>
            }
          </select>
        </div>
      }
      <quader-text-field
        type="textarea"
        width="full"
        name="reason"
        [grow]="true"
        i18n-label="@@pkg.yank.reason"
        label="Reason (optional)"
        i18n-hint="@@pkg.yank.reason-hint"
        hint="Plain text, at most 512&#160;characters."
        [error]="tooLong() ? tooLongText : null"
        [(value)]="reason"
      />
      <quader-agent-mark [on]="marks.has('reason')" />
      @if (failure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@pkg.yank.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" [disabled]="busy() || !complete()" [quaderBusy]="busy()" (click)="save()">
        {{ confirmText }}
      </button>
    </div>
  `,
  styles: `
    /* A package's name is one long word: it breaks rather than widen the dialog. */
    h2 {
      overflow-wrap: anywhere;
    }
    .lead {
      margin-block: 0 var(--quader-space-3);
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class YankDialog {
  protected readonly data = inject<YankDialogData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<PackageYank, YankDialog>>(DialogRef);
  private readonly api = inject(PackagesApi);

  protected readonly repository = signal(this.data.repositories[0] ?? '');
  protected readonly reason = signal(this.data.current?.reason ?? '');
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  /** The assistant's fill of the reason (R-AGENT-011); the version is the one the dialog opened for. */
  protected readonly marks = agentFill(
    'setPackageYank',
    { reason: text(this.reason, { max: MAX_YANK_REASON }) },
    {
      values: () => ({ version: this.data.version, reason: this.reason().trim() }),
      missing: (m) => (m === 'version' ? `The dialog yanks the version it opened for, ${this.data.version}.` : `The dialog has no field for ${m}.`),
    },
  );

  /** The reason counted as the server counts it, in characters, not UTF-16 units. */
  protected readonly tooLong = computed(() => [...this.reason().trim()].length > MAX_YANK_REASON);
  protected readonly complete = computed(() => !this.tooLong() && this.repository() !== '');
  protected readonly tooLongText = $localize`:@@pkg.yank.reason-too-long:The reason is longer than 512\u00a0characters.`;
  protected readonly confirmText = this.data.current
    ? $localize`:@@pkg.yank.save:Save the reason`
    : $localize`:@@pkg.yank.confirm:Yank`;

  protected async save(): Promise<void> {
    if (this.busy() || !this.complete()) return;
    const reason = this.reason().trim();
    this.busy.set(true);
    this.failure.set(null);
    try {
      this.ref.close(await this.api.setYank(this.repository(), this.data.name, { version: this.data.version, ...(reason ? { reason } : {}) }));
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
