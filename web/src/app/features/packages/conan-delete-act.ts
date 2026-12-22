import { Component, Provider, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { FilesApi } from '../../api/files-api';
import { isApiError } from '../../api/problem';
import { TrashApi, TrashSettings } from '../../api/trash-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { failureSentence } from '../../shared/failure-report';
import { formatTime } from '../../shared/time-format';
import { Busy } from '../../shared/ui/busy';
import { CONAN_DELETE_ACT, ConanDeleteSlot } from '../../views/acts';
import { deleteFate, trashApplies } from '../repositories/trash/trash-model';

/** The question before a Conan part is deleted: its title and lines, the part named by its time or configuration, never by a hash. */
export function conanDeleteQuestion(
  p: { readonly part: 'recipe' | 'binary'; readonly version: string; readonly time: string; readonly configuration: string; readonly with: number; readonly latest: boolean; readonly only: boolean },
  trash: TrashSettings | null,
): { readonly title: string; readonly lines: readonly string[] } {
  const at = formatTime(p.time);
  const lines: string[] = [];
  if (p.part === 'recipe') {
    if (p.only) {
      lines.push($localize`:@@pkg.conan.delete.only:It is the only recipe revision of ${p.version}:version:: the version goes with it.`);
    } else if (p.latest) {
      lines.push($localize`:@@pkg.conan.delete.latest:It is the latest recipe revision of ${p.version}:version:: an install without a lockfile then takes the next older one.`);
    } else {
      lines.push($localize`:@@pkg.conan.delete.older:It is an older recipe revision of ${p.version}:version:.`);
    }
    if (p.with === 1) {
      lines.push($localize`:@@pkg.conan.delete.binary:Its binary goes with it.`);
    } else if (p.with > 1) {
      lines.push($localize`:@@pkg.conan.delete.binaries:Its ${p.with}:count:\u00a0binaries go with it.`);
    }
  } else {
    lines.push($localize`:@@pkg.conan.delete.binary-of:It is a binary of the recipe revision of ${at}:time: of ${p.version}:version:.`);
    if (p.with > 1) {
      lines.push($localize`:@@pkg.conan.delete.package-revisions:Its ${p.with}:count:\u00a0package revisions go with it.`);
    }
  }
  lines.push(deleteFate('item', trash));
  return {
    title:
      p.part === 'recipe'
        ? $localize`:@@pkg.conan.delete.recipe-title:Delete the recipe revision of ${at}:time:?`
        : $localize`:@@pkg.conan.delete.binary-title:Delete the binary ${p.configuration}:configuration:?`,
    lines,
  };
}

/**
 * **Delete** of a Conan recipe revision with its binaries, or of a binary with its package revisions, at the end of its row on a version's
 * tab Revisions (formats/conan.md R-CONAN-015, Q-CONAN-76, `CONAN_DELETE_ACT` of views/acts.ts). The view draws it only for a reader who
 * may delete at the part's folder; the question names the part by its time or its configuration and says what goes with it and where it
 * goes, the trash can while the repository's is on. The folder goes as a file's Delete takes a folder: one entry in the trash can, the
 * revision whole (Q-CONAN-54). A failure is said in the page's alert.
 */
@Component({
  selector: 'quader-conan-delete-act',
  imports: [Busy],
  template: `
    <button
      class="btn btn-tertiary btn-icon on-line"
      type="button"
      data-testid="conan-delete"
      [attr.aria-label]="label()"
      [attr.title]="label()"
      [disabled]="busy()"
      [quaderBusy]="busy()"
      (click)="remove()"
    >
      <span class="material-icons" aria-hidden="true">delete</span>
    </button>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class ConanDeleteAct {
  private readonly files = inject(FilesApi);
  private readonly trash = inject(TrashApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);

  readonly repository = input.required<string>();
  readonly path = input.required<string>();
  readonly part = input.required<'recipe' | 'binary'>();
  readonly version = input.required<string>();
  readonly time = input('');
  readonly configuration = input('');
  readonly with = input(0);
  readonly latest = input(false);
  readonly only = input(false);
  readonly gone = input<readonly string[]>([]);
  readonly changed = input<() => void>(() => undefined);

  protected readonly busy = signal(false);
  protected readonly label = computed(() =>
    this.part() === 'recipe'
      ? $localize`:@@pkg.conan.delete.recipe-label:Delete the recipe revision of ${formatTime(this.time())}:time:`
      : $localize`:@@pkg.conan.delete.binary-label:Delete the binary ${this.configuration()}:configuration:`,
  );

  protected async remove(): Promise<void> {
    this.busy.set(true);
    try {
      // Where the deletion goes (R-UI-014): the trash can while it is on; a Conan part is deleted in a local repository alone.
      const settings = await this.trash.settings();
      const q = conanDeleteQuestion(
        { part: this.part(), version: this.version(), time: this.time(), configuration: this.configuration(), with: this.with(), latest: this.latest(), only: this.only() },
        trashApplies(settings, 'local') ? settings : null,
      );
      // The question waits for the reader, not the server: no spinner while it is open (R-UI-217).
      this.busy.set(false);
      const answer = await this.confirm.ask({ agentForm: 'deleteItem', title: q.title, lines: q.lines, confirmLabel: $localize`:@@files.delete.confirm:Delete` });
      if (answer === null) return;
      this.busy.set(true);
      const outcome = await this.files.deleteItem(this.repository(), this.path(), newIdempotencyKey());
      this.notifier.status(
        !outcome.done
          ? $localize`:@@pkg.conan.delete.running:The deletion runs; the page shows it once it has ended.`
          : this.part() === 'recipe'
            ? $localize`:@@pkg.conan.delete.recipe-done:The recipe revision of ${formatTime(this.time())}:time: was deleted.`
            : $localize`:@@pkg.conan.delete.binary-done:The binary ${this.configuration()}:configuration: was deleted.`,
      );
      if (outcome.done && this.only()) await this.router.navigate([...this.gone()]);
      else this.changed()();
    } catch (e) {
      if (isApiError(e)) this.notifier.alert(failureSentence(e));
      else throw e;
    } finally {
      this.busy.set(false);
    }
  }
}

/** The reader's permission `delete` at a path of a repository: one question to the server, false for a reader not signed in. */
function mayDelete(session: SessionStore): (repository: string, path: string) => Promise<boolean> {
  return async (repository, path) => {
    if (session.state() !== 'authenticated') return false;
    try {
      const [allowed] = await session.check([{ repository, path, action: 'delete' as const }]);
      return !!allowed;
    } catch {
      return false;
    }
  };
}

/** The place of Delete of a Conan recipe revision or binary on a version's tab Revisions (R-CONAN-015). */
export function conanDeleteAct(): Provider {
  return {
    provide: CONAN_DELETE_ACT,
    useFactory: (): ConanDeleteSlot => ({ component: ConanDeleteAct, offered: signal(true), allowed: mayDelete(inject(SessionStore)) }),
  };
}
