import { Component, computed, effect, inject, resource, signal, untracked } from '@angular/core';
import { OciSettingsApi } from '../../../api/oci-settings-api';
import { ApiError, isApiError } from '../../../api/problem';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { TextField } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { failureOf, valueOf } from '../../../shared/paged-resource';
import { Busy } from '../../../shared/ui/busy';
import { Loading } from '../../../shared/ui/loading';
import { AgentMark, lacks } from '../../../shared/agent-fill';
import { agentFill, whole } from '../../../shared/agent-fill-map';

/**
 * The section **Untagged images** of the storage settings (formats/oci.md R-OCI-018, the owner's O1 of W-82: "Das muss konfigurierbar
 * sein, ne? Mach den Default gerne auf 90Tage"): how long an image of a local OCI repository that lost its last tag stays for pulls by
 * its digest. The value stands in its field (90 until an administrator changes it); a value the Helm configuration declares is shown
 * read only with where it is set (the values file rules what it declares). A repository's own value is its advanced setting.
 */
@Component({
  selector: 'quader-storage-untagged-images',
  imports: [AgentMark, TextField, ErrorNotice, Busy, Loading],
  // The sheet of the section Download links above it, so that both sections of settings read alike.
  styleUrl: '../../../shared/access/access.scss',
  template: `
    <div class="settings">
    <section class="open-section" aria-labelledby="untagged-heading">
      <h2 id="untagged-heading" i18n="@@storage.untagged.heading">Untagged images</h2>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="failure.retry()" />
      } @else if (settings(); as s) {
        <form data-agent-form="putOciSettings" (submit)="save($event)" novalidate>
          @if (saveFailure(); as e) {
            @if (!fieldRefused()) {
              <quader-error-notice [error]="e" />
            }
          }
          <quader-text-field
            [label]="label"
            [help]="help"
            width="number"
            type="number"
            name="untagged-days"
            [value]="days()"
            (valueChange)="days.set($event)"
            [readonly]="!canWrite()"
            [unavailable]="s.declared ? declaredReason : ''"
            [error]="localError()"
            [refusal]="saveFailure()"
            pointer="/untaggedManifestRetentionDays"
          />
          <quader-agent-mark [on]="marks.has('untaggedManifestRetentionDays')" />
          @if (canWrite() && !s.declared) {
            <div class="row-actions">
              <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                <ng-container i18n="@@storage.untagged.save">Save changes</ng-container>
                <span class="visually-hidden" i18n="@@storage.untagged.save-for"> (untagged images)</span>
              </button>
            </div>
          }
        </form>
      } @else {
        <quader-loading i18n="@@storage.untagged.loading">Loading the retention of untagged images.</quader-loading>
      }
    </section>
    </div>
  `,
})
export class UntaggedImagesSection {
  private readonly api = inject(OciSettingsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  protected readonly label = $localize`:@@storage.untagged.label:Keep untagged images (days)`;
  protected readonly help = $localize`:@@storage.untagged.help:An image that lost its last tag stays this long for pulls by its digest, counted from its last such pull; then it is removed. A repository can set its own value.`;
  protected readonly declaredReason = $localize`:@@storage.untagged.declared:Set in the Helm configuration (config.oci.untagged_manifest_retention).`;

  protected readonly read = resource({ loader: () => this.api.get() });
  protected readonly settings = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly canWrite = computed(() => this.session.has('settings:write'));

  protected readonly days = signal('');
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly dirty = computed(() => this.days().trim() !== String(this.settings()?.untaggedManifestRetentionDays ?? ''));
  /** The save refused the field: its problem stands there (by its pointer, until the value changes), so no notice beside it. */
  protected readonly fieldRefused = computed(() => this.saveFailure()?.refusedFields.has('/untaggedManifestRetentionDays') ?? false);
  protected readonly localError = computed(() => {
    const n = Number(this.days().trim());
    return Number.isInteger(n) && n >= 1 && n <= 3650 ? null : $localize`:@@storage.untagged.range:Enter a whole number of days from 1 to 3,650.`;
  });

  /** The retention is the form's one field the assistant fills (R-AGENT-011), unless the Helm configuration sets it. */
  protected readonly marks = agentFill(
    'putOciSettings',
    { untaggedManifestRetentionDays: whole(this.days, 1, 3650) },
    {
      closed: () => {
        if (!this.canWrite()) return lacks('settings:write');
        if (!this.settings()) return 'The section has not read the retention yet.';
        return this.settings()?.declared ? 'The Helm configuration sets the retention (config.oci.untagged_manifest_retention), so the page does not offer it.' : null;
      },
      missing: (member) => (member === 'declared' ? 'declared is what the installation reports, which the page shows and no field sets.' : `The form has no field for ${member}.`),
    },
  );

  constructor() {
    effect(() => {
      const s = this.settings();
      if (s) untracked(() => this.days.set(String(s.untaggedManifestRetentionDays)));
    });
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (this.localError()) return;
    this.busy.set(true);
    try {
      const s = await this.api.put(Number(this.days().trim()));
      this.read.set(s);
      this.saveFailure.set(null);
      this.marks.clear();
      this.notifier.status($localize`:@@storage.untagged.saved:The retention of untagged images is saved.`);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
