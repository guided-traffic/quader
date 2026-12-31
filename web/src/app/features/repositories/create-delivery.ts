import { Component, computed, input, model } from '@angular/core';
import { FieldProblem } from '../../api/problem';
import { fieldMessage, problemsAt } from '../../shared/field-errors';
import { GrowArea } from '../../shared/ui/grow-area';
import { DeliveryModes } from './delivery-modes';
import { CreateDelivery, RepositoryForm, shownDelivery } from './repository-model';
import { UpstreamDefaults, effectiveUrl } from './upstream-model';

const POINTER = '/remote/delivery';
const FOLDERS_ID = 'f-remote-delivery-allowSections';
const GROUP_ID = 'f-remote-delivery';

/** The control a field error of the group belongs to, or null for a pointer that is not the group's. */
export function deliveryTarget(pointer: string): string | null {
  if (pointer === `${POINTER}/allowSections` || pointer.startsWith(`${POINTER}/allowSections/`)) return FOLDERS_ID;
  return pointer === POINTER || pointer.startsWith(`${POINTER}/`) ? GROUP_ID : null;
}

/** The label a summary shows for a field error of the group, or null. */
export function deliveryPointerLabel(pointer: string): string | null {
  switch (deliveryTarget(pointer)) {
    case FOLDERS_ID:
      return foldersLabel();
    case GROUP_ID:
      return $localize`:@@delivery.mode:Delivery mode`;
    default:
      return null;
  }
}

function foldersLabel(): string {
  return $localize`:@@repo.create.delivery.folders:Allowed folders`;
}

/**
 * The group **Delivery** of the creation form's **Advanced settings** for a remote of a format without package names (R-UI-021,
 * repositories-and-proxy.md R-REPO-062): the mode and, under **Only what is allowed**, the folders the repository delivers, which become
 * its first delivery rules. Until one of them is edited both follow the URL: the preset's on the preset's address, else everything.
 */
@Component({
  selector: 'quader-create-delivery',
  imports: [DeliveryModes, GrowArea],
  template: `
    <div [id]="groupId" tabindex="-1">
      <quader-delivery-modes [byPath]="true" [mode]="shown().mode" (modeChange)="set({ mode: $event })" />
      @if (shown().mode === 'onlyAllowed') {
        <div class="field">
          <label class="field-label" [for]="foldersId">{{ label }}</label>
          <textarea
            [id]="foldersId"
            class="area-input field-w-full"
            quaderGrow
            rows="3"
            spellcheck="false"
            [value]="shown().folders"
            [attr.aria-invalid]="errors().length > 0 ? 'true' : null"
            aria-describedby="d-remote-delivery-allowSections"
            (input)="set({ folders: $any($event.target).value })"
          ></textarea>
          @for (e of errors(); track $index) {
            <p class="field-error">{{ message(e) }}</p>
          }
          <p id="d-remote-delivery-allowSections" class="hint" i18n="@@repo.create.delivery.folders-hint">
            One pattern per line, such as <code>releases/**</code> for everything below a folder. Each becomes a rule, which is changed on the
            tab Upstream afterwards. Without one, nothing is delivered.
          </p>
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .hint,
    .field-error {
      margin: 0;
    }
  `,
})
export class CreateDeliverySettings {
  readonly form = model.required<RepositoryForm>();
  readonly defaults = input.required<UpstreamDefaults>();
  readonly fieldErrors = input<ReadonlyMap<string, FieldProblem>>(new Map());

  protected readonly groupId = GROUP_ID;
  protected readonly foldersId = FOLDERS_ID;
  protected readonly label = foldersLabel();
  protected readonly message = fieldMessage;
  protected readonly shown = computed(() => shownDelivery(this.form().delivery, this.defaults(), effectiveUrl(this.form().upstream, this.defaults())));
  protected readonly errors = computed(() => problemsAt(this.fieldErrors(), `${POINTER}/allowSections`));

  protected set(change: Partial<CreateDelivery>): void {
    this.form.update((f) => ({ ...f, delivery: { ...this.shown(), ...change } }));
  }
}
