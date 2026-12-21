import { ChangeDetectionStrategy, Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { DeliveryRulesApi } from '../../api/delivery-rules-api';
import { Notifier } from '../../core/notifier';
import { repositoryCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { FailureToasts } from '../../shared/failure-dialog';
import { valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';

/**
 * **Block this extension** and **Block this publisher** in a VS Code extension's details (formats/vsx.md R-VSX-025, Q-VSX-77,
 * `VSX_BLOCK_ACT` of views/acts.ts): a package rule of the extension's ID or a section rule `<namespace>.*` of the remote repository that
 * holds the version, the rules the tab Upstream writes (R-VSX-021). Drawn only for a reader who may manage the repository; absent, never
 * disabled, for anyone else. A rule written calls `changed`, and the page reads the version and its decisions again.
 */
@Component({
  selector: 'quader-vsx-block-act',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, Busy],
  template: `
    @if (manager()) {
      <div class="vsx-block" data-testid="vsx-block">
        <button type="button" class="btn btn-default" [quaderBusy]="busy()" [disabled]="busy()" (click)="block('package')">
          <span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@vsx.block.extension">Block this extension</ng-container>
        </button>
        <button type="button" class="btn btn-default" [quaderBusy]="busy()" [disabled]="busy()" (click)="block('section')">
          <span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@vsx.block.publisher">Block this publisher</ng-container>
        </button>
        <a class="vsx-rules" [routerLink]="upstream()" i18n="@@vsx.block.rules">Delivery in the tab Upstream</a>
      </div>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .vsx-block {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class VsxBlockAct {
  private readonly rules = inject(DeliveryRulesApi);
  private readonly session = inject(SessionStore);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly failures = inject(FailureToasts);

  /** `<project>/<key>` of the remote repository whose rules decide. */
  readonly repository = input.required<string>();
  /** The extension's ID, `<namespace>.<name>`. */
  readonly id = input.required<string>();
  readonly namespace = input.required<string>();
  readonly changed = input<() => void>(() => undefined);

  private readonly rights = resource({
    params: () => (this.session.state() === 'authenticated' ? { repository: this.repository() } : undefined),
    loader: async ({ params }): Promise<boolean> => {
      try {
        const [manage] = await this.session.check([{ repository: params.repository, action: 'manage' }]);
        return manage === true || this.session.hasRole('admin');
      } catch {
        return false;
      }
    },
  });
  protected readonly manager = computed(() => valueOf(this.rights) ?? false);
  protected readonly busy = signal(false);
  protected readonly upstream = computed(() => [...repositoryCommands(this.repository()), 'upstream']);

  /** Blocks the extension (a package rule of its ID) or its publisher (a section rule of its namespace), after a confirmation. */
  protected async block(kind: 'package' | 'section'): Promise<void> {
    if (this.busy()) return;
    const repository = this.repository();
    const id = this.id();
    const namespace = this.namespace();
    const answer = await this.confirm.ask({
      agentForm: ['putDeliveryRule'],
      title:
        kind === 'package'
          ? $localize`:@@vsx.block.extension.title:Block ${id}:id: in ${repository}:repository:?`
          : $localize`:@@vsx.block.publisher.title:Block every extension of ${namespace}:namespace: in ${repository}:repository:?`,
      lines: [
        kind === 'package'
          ? $localize`:@@vsx.block.extension.lines:No version of the extension is delivered through this repository. VSCodium and code-server remove it where it is installed.`
          : $localize`:@@vsx.block.publisher.lines:No extension of the publisher is delivered through this repository, also one published later. VSCodium and code-server remove them where they are installed.`,
      ],
      confirmLabel: $localize`:@@vsx.block.confirm:Block`,
    });
    if (answer === null) return;
    this.busy.set(true);
    try {
      await this.rules.put(
        repository,
        kind === 'package' ? { kind, name: id, effect: 'block' } : { kind, pattern: `${namespace}.*`, effect: 'block' },
        newIdempotencyKey(),
      );
      this.notifier.status(
        kind === 'package'
          ? $localize`:@@vsx.block.extension.done:${id}:id: is blocked in ${repository}:repository:.`
          : $localize`:@@vsx.block.publisher.done:Every extension of ${namespace}:namespace: is blocked in ${repository}:repository:.`,
      );
      this.changed()();
    } catch (e) {
      this.failures.alert(e);
    } finally {
      this.busy.set(false);
    }
  }
}
