import { personName } from '../../shared/person-name';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Role, RoleBinding, RoleName, RolesApi } from '../../api/authz-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { PrincipalField } from '../../shared/ui/principal-field';
import { fieldErrorAt } from '../../shared/field-errors';
import { Needs } from '../../shared/access/needs';
import { asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { PageHeader } from '../../shared/ui/page-header';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { Unavailable } from '../../shared/ui/unavailable';
import { NoValue } from '../../shared/ui/no-value';
import { AgentForms, lacks, rowConfirmation } from '../../shared/agent-fill';

/**
 * System roles and their bindings (R-UI-024, R-AUTHZ-022). The five roles are fixed (R-AUTHZ-010);
 * each shows its capabilities and who holds it, and offers bind and unbind with `roles:write`.
 * The last administrator binding is unbound like any other: an installation may run without an
 * administrator (Q-AUTHZ-360). **Unbind** is unavailable for a binding declared in the Helm
 * configuration (`source: configuration`, R-AUTHZ-010, Q-AUTHZ-170), its tooltip naming the key, before the API would answer 409 `role_binding_managed_by_configuration`. A write
 * answers `Quader-Authz-Epoch`; the HTTP layer sends it as `Quader-Authz-Min-Epoch` on the reads
 * that follow (R-AUTHZ-032), and the caller's own capabilities are read again because a binding
 * may have changed them.
 */
@Component({
  selector: 'quader-role-bindings',
  imports: [Busy, Loading, DataTable, PageHeader, TimePipe, ErrorNotice, Needs, PrincipalField, Unavailable, NoValue],
  templateUrl: './role-bindings.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    /* A role's capabilities as a list in columns, one capability a line (UI-A-47). */
    .caps-heading {
      margin: var(--quader-space-2) 0 var(--quader-space-1);
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
    .caps {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr));
      gap: var(--quader-space-1) var(--quader-space-4);
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      list-style: none;
    }
  `,
})
export class RoleBindings {
  /** A principal's reference as a page names a person (Q-UI-1006). */
  protected readonly person = personName;

  private readonly api = inject(RolesApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  protected readonly session = inject(SessionStore);

  protected readonly roles = signal<readonly Role[]>([]);
  protected readonly bindings = signal<readonly RoleBinding[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly writeError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  /** The principal chosen per role, from the shared field (R-UI-150): nobody types a reference. */
  protected readonly drafts = signal<Readonly<Record<string, readonly string[]>>>({});
  /** The role whose bind the server refused last: its field shows the error. */
  protected readonly draftRole = signal<RoleName | null>(null);
  /** A role is bound to users, groups and instance-wide service accounts (R-AUTHZ-022, Q-AUTHZ-175). */
  protected readonly bindKinds = ['user', 'group', 'service_account'] as const;

  protected readonly canWrite = computed(() => this.session.has('roles:write'));
  /** The holders of a role in the shared data table, which stacks where its columns do not fit (no sideways scroll at 390 px). */
  protected readonly bindingColumns = computed<readonly TableColumn[]>(() => [
    { id: 'principal', label: $localize`:@@roles.principal:Principal`, width: '10rem' },
    { id: 'granted', label: $localize`:@@roles.granted-at:Granted`, width: '10rem' },
    { id: 'grantedBy', label: $localize`:@@roles.granted-by:Granted by`, width: '8rem' },
    { id: 'source', label: $localize`:@@roles.source:Source`, width: '6rem' },
    ...(this.canWrite() ? [{ id: 'actions', label: $localize`:@@roles.actions:Actions`, hideLabel: true }] : []),
  ]);
  protected holdersCaption(role: string): string {
    return $localize`:@@roles.holders-caption:Principals that hold the role ${role}:role:`;
  }

  constructor() {
    // The assistant's fill of **Bind to** (R-AGENT-011): the role and the principal are the request's path, so the form takes no member; the
    // note says what the user chooses. Each binding's **Unbind** stands in its row.
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.register(
      {
        form: 'bindRole',
        values: () => ({}),
        fill: (values) => ({
          set: [],
          refused: Object.keys(values).map((member) => ({ member, reason: `The form has no field for ${member}.` })),
          note: this.canWrite()
            ? 'Each role has its own field Bind to: tell the user which principal to type into the field of which role, and to press its Bind.'
            : lacks('roles:write'),
        }),
      },
      destroyed,
    );
    forms.registerOpener('unbindRole', () => (this.canWrite() ? rowConfirmation('binding of a role') : lacks('roles:write')), destroyed);
    void this.load();
  }

  protected async load(): Promise<void> {
    try {
      this.roles.set(await this.api.roles());
      this.bindings.set(await collectAll(this.api.bindings({})));
      this.loadError.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  protected holders(role: RoleName): readonly RoleBinding[] {
    return this.bindings().filter((b) => b.role === role);
  }

  /** A binding `authz.role_bindings` declares: the API refuses to remove it (R-AUTHZ-010, Q-AUTHZ-170). */
  protected fromConfiguration(b: RoleBinding): boolean {
    return b.source === 'configuration';
  }

  /** Why **Unbind** cannot act on the binding, its tooltip (R-UI-270); empty where it can. */
  protected unbindReason(b: RoleBinding): string {
    return this.fromConfiguration(b)
      ? $localize`:@@roles.unbind.helm:Declared in config.authz.role_bindings of the Helm configuration: remove it there.`
      : '';
  }

  protected draft(role: RoleName): readonly string[] {
    return this.drafts()[role] ?? [];
  }

  protected setDraft(role: RoleName, value: readonly string[]): void {
    this.drafts.update((d) => ({ ...d, [role]: value }));
  }

  /** The holders of a role are not offered again. */
  protected holderRefs(role: RoleName): readonly string[] {
    return this.holders(role).map((b) => b.principal);
  }

  protected fieldError(): string | null {
    return fieldErrorAt(this.writeError(), '/principal');
  }

  protected async bind(event: Event, role: RoleName): Promise<void> {
    event.preventDefault();
    const principal = this.draft(role)[0];
    if (!principal) return;
    this.draftRole.set(role);
    await this.write(async () => {
      await this.api.bind(role, principal);
      this.setDraft(role, []);
    }, $localize`:@@roles.bound:Role bound.`);
  }

  protected async unbind(b: RoleBinding): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'unbindRole',
      title: $localize`:@@roles.unbind-title:Unbind this role?`,
      lines: [$localize`:@@roles.unbind-text:${b.role}:role: will no longer apply to ${b.principal}:principal:.`],
      confirmLabel: $localize`:@@roles.unbind:Unbind`,
    });
    if (answer !== null) {
      await this.write(() => this.api.unbind(b.role, b.principal), $localize`:@@roles.unbound:Role unbound.`);
    }
  }

  private async write(run: () => Promise<void>, done: string): Promise<void> {
    this.busy.set(true);
    this.writeError.set(null);
    try {
      await run();
      this.notifier.status(done);
      await this.load();
      await this.session.refreshCapabilities();
    } catch (e) {
      this.writeError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
