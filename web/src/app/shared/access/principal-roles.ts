import { Disclosure } from '../ui/disclosure';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { TimePipe } from '../time-pipe';
import { RouterLink } from '@angular/router';
import { RoleBinding, RoleName, RolesApi } from '../../api/authz-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../error-notice';
import { Confirm } from '../confirm-dialog';
import { SelectField } from './fields';
import { asApiError } from '../paged-resource';
import { Busy } from '../ui/busy';

/** The five fixed system roles (R-AUTHZ-010). The API refuses any other. */
export const ROLE_NAMES: readonly RoleName[] = [
  'admin',
  'security-admin',
  'auditor',
  'repository-admin',
  'webhook-admin',
];

/**
 * The system roles bound to one principal (R-UI-024, R-AUTHZ-022), with bind and unbind where the
 * caller holds `roles:write`. The last `admin` binding is unbound like any other: an installation
 * may run without an administrator (Q-AUTHZ-360). Every write answers `Quader-Authz-Epoch`; the HTTP layer sends it on the reads
 * that follow, so the list below shows the change at once (R-AUTHZ-032), and the caller's own
 * capabilities are read again because the caller may have changed their own.
 */
@Component({
  selector: 'quader-principal-roles',
  imports: [Busy, TimePipe, RouterLink, ErrorNotice, SelectField, Disclosure],
  template: `
    <quader-disclosure
      i18n-heading="@@principal-roles.heading"
      heading="System roles"
      i18n-hint="@@principal-roles.hint"
      hint="The system roles bound to this principal."
    >
      @if (error(); as e) {
        <quader-error-notice [error]="e" (retry)="load()" />
      }
      @if (loaded()) {
        @if (bindings().length === 0) {
          <p i18n="@@principal-roles.none">No system role is bound to this principal.</p>
        } @else {
          <div class="scroll">
            <table class="data">
              <caption class="visually-hidden" i18n="@@principal-roles.caption">System roles of this principal</caption>
              <thead>
                <tr>
                  <th scope="col" i18n="@@principal-roles.role">Role</th>
                  <th scope="col" i18n="@@principal-roles.granted">Granted</th>
                  @if (canWrite()) {
                    <th scope="col"><span class="visually-hidden" i18n="@@principal-roles.actions">Actions</span></th>
                  }
                </tr>
              </thead>
              <tbody>
                @for (b of bindings(); track b.role) {
                  <tr>
                    <th scope="row" translate="no">{{ b.role }}</th>
                    <td>{{ b.grantedAt | time }}</td>
                    @if (canWrite()) {
                      <td class="actions">
                        <button quaderBusy class="btn btn-tertiary"
                          type="button"
                          (click)="unbind(b)"
                        >
                          <ng-container i18n="@@principal-roles.unbind">Unbind</ng-container>
                          <span class="visually-hidden" translate="no"> {{ b.role }}</span>
                        </button>
                      </td>
                    }
                  </tr>
                }
              </tbody>
            </table>
          </div>
        }
        @if (canWrite() && free().length > 0) {
          <div class="field-action-row">
            <quader-select-field
              i18n-label="@@principal-roles.bind-label"
              label="Role to bind"
              name="role"
              [options]="freeOptions()"
              [(value)]="chosen"
            />
            <button class="btn btn-confirm" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="bind()" i18n="@@principal-roles.bind">
              Bind role
            </button>
          </div>
        }
        <p><a routerLink="/admin/roles" i18n="@@principal-roles.link">All system roles</a></p>
      }
    </quader-disclosure>
  `,
  styleUrl: './access.scss',
})
export class PrincipalRoles {
  /** A principal reference: `user:<name>`, `group:<name>` or `sa:<name>`. */
  readonly principal = input.required<string>();

  private readonly api = inject(RolesApi);
  private readonly session = inject(SessionStore);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);

  protected readonly bindings = signal<readonly RoleBinding[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly chosen = signal('');

  protected readonly canWrite = computed(() => this.session.has('roles:write'));
  protected readonly free = computed(() => {
    const bound = new Set(this.bindings().map((b) => b.role));
    return ROLE_NAMES.filter((r) => !bound.has(r));
  });
  protected readonly freeOptions = computed(() => this.free().map((r) => ({ value: r, label: r })));

  constructor() {
    effect(() => {
      this.principal();
      untracked(() => void this.load());
    });
    effect(() => {
      const options = this.free();
      if (!options.includes(this.chosen() as RoleName)) this.chosen.set(options[0] ?? '');
    });
  }

  protected async load(): Promise<void> {
    try {
      const principal = this.principal();
      this.bindings.set(await collectAll(this.api.bindings({ principal })));
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }

  protected async bind(): Promise<void> {
    const role = this.chosen() as RoleName;
    if (!role) return;
    await this.write(
      () => this.api.bind(role, this.principal()),
      $localize`:@@principal-roles.bound:Role bound.`,
    );
  }

  protected async unbind(b: RoleBinding): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'unbindRole',
      title: $localize`:@@principal-roles.unbind-title:Unbind this role?`,
      lines: [$localize`:@@principal-roles.unbind-text:${b.role}:role: will no longer apply to ${b.principal}:principal:.`],
      confirmLabel: $localize`:@@principal-roles.unbind:Unbind`,
    });
    if (answer === null) return;
    await this.write(
      () => this.api.unbind(b.role, b.principal),
      $localize`:@@principal-roles.unbound:Role unbound.`,
    );
  }

  private async write(run: () => Promise<unknown>, done: string): Promise<void> {
    this.busy.set(true);
    this.error.set(null);
    try {
      await run();
      this.notifier.status(done);
      // The epoch of the write is on its way back in the HTTP layer; these reads carry it.
      await this.load();
      await this.session.refreshCapabilities();
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
