import { Component, Injectable, computed, inject, input, output, resource } from '@angular/core';
import { OciSettingsApi } from '../../api/oci-settings-api';
import { SessionStore } from '../../core/session-store';
import { valueOf } from '../../shared/paged-resource';

/**
 * The format settings whose empty value follows a value of the installation (R-UI-084, the owner's rule "a default is a value in the
 * field"): their field is a choice between the installation's value, named with its figure, and a value of the repository's own. Read
 * once per page; a reader who may not read the installation's settings (`settings:read`) gets the choice without the figure.
 */
@Injectable({ providedIn: 'root' })
export class InstallationValues {
  private readonly oci = inject(OciSettingsApi);
  private readonly session = inject(SessionStore);

  /** The pointers of the settings that follow the installation: the untagged images' retention (formats/oci.md R-OCI-018). */
  inherits(pointer: string): boolean {
    return pointer === '/oci/untaggedManifestRetentionDays';
  }

  /** The installation's value of a setting; null where it cannot be read. */
  async value(pointer: string): Promise<number | null> {
    // Only a reader of the installation's settings is asked: anyone else's read would be refused.
    if (pointer !== '/oci/untaggedManifestRetentionDays' || !this.session.has('settings:read')) return null;
    try {
      return (await this.oci.get()).untaggedManifestRetentionDays;
    } catch {
      return null;
    }
  }
}

/**
 * The field of a setting that follows the installation: **The installation's value (90 days)** or **A value of its own**, the second
 * with its number field, which starts at the installation's figure. Choosing the installation's value leaves the setting unwritten.
 */
@Component({
  selector: 'quader-inherited-setting',
  template: `
    <div class="inline-fields">
      <select class="select-input inherited-choice" [id]="controlId()" [attr.aria-describedby]="describedBy()" (change)="choose($any($event.target).value)">
        <option value="installation" [selected]="value() === undefined">{{ installationText() }}</option>
        <option value="own" [selected]="value() !== undefined" i18n="@@repo.inherited.own">A value of its own</option>
      </select>
      @if (value() !== undefined) {
        <input
          class="text-input field-w-number"
          type="number"
          inputmode="numeric"
          [attr.aria-label]="ownLabel()"
          [attr.aria-invalid]="invalid() ? 'true' : null"
          [value]="value()"
          (input)="valueChange.emit(asNumber($any($event.target).value))"
        />
      }
    </div>
  `,
  styles: `
    .inline-fields {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
    }
    .inherited-choice {
      inline-size: auto;
      max-inline-size: 100%;
    }
  `,
})
export class InheritedSetting {
  private readonly values = inject(InstallationValues);

  /** The setting's pointer in the repository document (`/oci/untaggedManifestRetentionDays`). */
  readonly pointer = input.required<string>();
  readonly controlId = input.required<string>();
  /** The setting's label, which names its own value's field. */
  readonly label = input.required<string>();
  /** The repository's own value; undefined follows the installation. */
  readonly value = input<unknown>(undefined);
  readonly describedBy = input<string | null>(null);
  readonly invalid = input(false);
  readonly valueChange = output<unknown>();

  private readonly installation = resource({ params: () => this.pointer(), loader: ({ params }) => this.values.value(params) });
  protected readonly installationText = computed(() => {
    const n = valueOf(this.installation);
    if (n === null || n === undefined) return $localize`:@@repo.inherited.installation:The installation's value`;
    const days = n.toLocaleString($localize.locale || 'en-US');
    return n === 1
      ? $localize`:@@repo.inherited.installation-day:The installation's value (1\u00a0day)`
      : $localize`:@@repo.inherited.installation-days:The installation's value (${days}:days:\u00a0days)`;
  });
  protected readonly ownLabel = computed(() => this.label());

  protected choose(which: string): void {
    this.valueChange.emit(which === 'own' ? (valueOf(this.installation) ?? 90) : undefined);
  }

  protected asNumber(text: string): unknown {
    const t = text.trim();
    // An emptied field stays the repository's own value until the choice says otherwise; the server names an empty one.
    if (t === '') return '';
    const n = Number(t);
    return Number.isFinite(n) ? n : t;
  }
}
