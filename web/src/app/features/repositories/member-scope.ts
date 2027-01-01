import { Component, computed, input, output } from '@angular/core';
import { Loading } from '../../shared/ui/loading';

/**
 * What stands under the field that names what a virtual repository serves of its remote members (Debian's suites, RPM's paths;
 * Q-UI-128540): while the field is empty, the sentence that nothing of them is served, and the act that puts the members' own names into
 * the field. The names are what Quader stores of the members; what the field does not hold yet is added, nothing is taken out.
 */
@Component({
  selector: 'quader-member-scope',
  imports: [Loading],
  template: `
    @if (names().length === 0) {
      <p class="banner-warning" role="status" data-testid="scope-empty">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <span>{{ emptyText() }}</span>
      </p>
    }
    @if (loading()) {
      <quader-loading i18n="@@repo.scope.reading">Reading what the members have.</quader-loading>
    } @else if (canWrite() && missing().length > 0) {
      <p>
        <button class="btn btn-default" type="button" data-testid="scope-add" (click)="add.emit([...names(), ...missing()])">
          {{ addText() }}
        </button>
      </p>
    }
  `,
})
export class MemberScopeOffer {
  readonly format = input.required<string>();
  /** The names the field holds. */
  readonly names = input.required<readonly string[]>();
  /** The names the members have (`RemoteScope`). */
  readonly offered = input<readonly string[]>([]);
  readonly loading = input(false);
  readonly canWrite = input(true);
  /** The field's new value: what it holds and what the members have. */
  readonly add = output<readonly string[]>();

  protected readonly missing = computed(() => this.offered().filter((n) => !this.names().includes(n)));
  protected readonly emptyText = computed(() =>
    this.format() === 'rpm'
      ? $localize`:@@repo.scope.enter-rpm:Without a path here, nothing from the remote members is served. Enter at least one.`
      : $localize`:@@repo.scope.enter-deb:Without a suite here, nothing from the remote members is served. Enter at least one.`,
  );
  protected readonly addText = computed(() =>
    this.format() === 'rpm'
      ? $localize`:@@repo.scope.add-rpm:Add the paths of the members`
      : $localize`:@@repo.scope.add-deb:Add the suites of the members`,
  );
}
